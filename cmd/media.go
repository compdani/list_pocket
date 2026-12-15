package main

import (
	"bufio"
	"bytes"
	"fmt"
	pbcore "ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/compdani/list_pocket/internal/apperr"
	"image"
	"io"
	"mime/multipart"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/compdani/list_pocket/internal/media"
	"github.com/compdani/list_pocket/models"
	"github.com/disintegration/imaging"
)

const (
	thumbPrefix   = "thumb_"
	thumbnailSize = 250
)

var (
	vectorExts = []string{"svg"}
	imageExts  = []string{"gif", "png", "jpg", "jpeg"}
)

// UploadMedia handles media file uploads.
func (a *App) UploadMedia(re *pbcore.RequestEvent) error {
	if err := re.Request.ParseMultipartForm(32 << 20); err != nil {
		return apperr.BadRequest(a.i18n.Ts("media.invalidFile", "error", err.Error()))
	}
	// Remove spooled temp parts as soon as this handler is done with them.
	defer re.Request.MultipartForm.RemoveAll()
	_, file, err := re.Request.FormFile("file")
	if err != nil {
		return apperr.BadRequest(a.i18n.Ts("media.invalidFile", "error", err.Error()))
	}

	// Read the file from the HTTP form.
	src, err := file.Open()
	if err != nil {
		return apperr.Internal(a.i18n.Ts("media.errorReadingFile", "error", err.Error()))
	}
	defer src.Close()

	var (
		// Naive check for content type and extension.
		ext         = strings.TrimPrefix(strings.ToLower(filepath.Ext(file.Filename)), ".")
		contentType = file.Header.Get("Content-Type")
	)

	// Validate file extension.
	if !inArray("*", a.cfg.MediaUpload.Extensions) {
		if ok := inArray(ext, a.cfg.MediaUpload.Extensions); !ok {
			return apperr.BadRequest(a.i18n.Ts("media.unsupportedFileType", "type", ext))
		}
	}

	// Sanitize the filename.
	fName := makeFilename(file.Filename)

	// If the filename already exists in the DB, make it unique by adding a random suffix.
	if _, err := a.core.GetMedia("", "", fName, a.media); err == nil {
		suffix, err := generateRandomString(6)
		if err != nil {
			a.log.Printf("error generating random string: %v", err)
			return apperr.Internal(a.i18n.T("globals.messages.internalError"))
		}

		fName = appendSuffixToFilename(fName, suffix)
	}

	// Upload the file to the media store.
	fName, err = a.media.Put(fName, contentType, src)
	if err != nil {
		a.log.Printf("error uploading file: %v", err)
		return apperr.Internal(a.i18n.Ts("media.errorUploading", "error", err.Error()))
	}

	// This keeps track of whether the file has to be deleted from the DB and the store
	// if any of the subsequent steps fail.
	var (
		cleanUp    = false
		thumbfName = ""
	)
	defer func() {
		if cleanUp {
			a.media.Delete(fName)

			if thumbfName != "" {
				a.media.Delete(thumbfName)
			}
		}
	}()

	// Thumbnail width and height.
	var width, height int

	// Create thumbnail from file for non-vector formats.
	isImage := inArray(ext, imageExts)
	if isImage {
		thumbFile, wi, he, err := processImage(file)
		if err != nil {
			cleanUp = true
			a.log.Printf("error resizing image: %v", err)
			return apperr.Internal(a.i18n.Ts("media.errorResizing", "error", err.Error()))
		}
		width = wi
		height = he

		// Upload thumbnail.
		tf, err := a.media.Put(thumbPrefix+fName, contentType, thumbFile)
		if err != nil {
			cleanUp = true
			a.log.Printf("error saving thumbnail: %v", err)
			return apperr.Internal(a.i18n.Ts("media.errorSavingThumbnail", "error", err.Error()))
		}
		thumbfName = tf
	}
	if inArray(ext, vectorExts) {
		thumbfName = fName
	}

	// Images have metadata.
	meta := models.JSON{}
	if isImage {
		meta = models.JSON{
			"width":  width,
			"height": height,
		}
	}

	// Insert the media into the DB.
	m, err := a.core.InsertMedia(fName, thumbfName, contentType, meta, a.cfg.MediaUpload.Provider, a.media)
	if err != nil {
		cleanUp = true
		return err
	}

	return okJSON(re, m)
}

// GetAllMedia handles retrieval of uploaded media.
func (a *App) GetAllMedia(re *pbcore.RequestEvent) error {
	var (
		query = re.Request.FormValue("query")

		pg = a.pg.NewFromURL(re.Request.URL.Query())
	)
	// Fetch the media items from the DB.
	res, total, err := a.core.QueryMedia(a.cfg.MediaUpload.Provider, a.media, query, pg.Offset, pg.Limit)
	if err != nil {
		return err
	}

	out := models.PageResults{
		Results: res,
		Total:   total,
		Page:    pg.Page,
		PerPage: pg.PerPage,
	}

	return okJSON(re, out)
}

// GetMedia handles retrieval of a media item by PocketBase record id.
func (a *App) GetMedia(re *pbcore.RequestEvent) error {
	recordID := strings.TrimSpace(pathParam(re, "id"))
	if recordID == "" {
		return apperr.BadRequest("invalid ID")
	}

	out, err := a.core.GetMedia(recordID, "", "", a.media)
	if err != nil {
		return err
	}

	return okJSON(re, out)
}

// DeleteMedia handles deletion of uploaded media.
func (a *App) DeleteMedia(re *pbcore.RequestEvent) error {
	recordID := strings.TrimSpace(pathParam(re, "id"))
	if recordID == "" {
		return apperr.BadRequest("invalid ID")
	}

	// Delete the media from the DB. The query returns the filename.
	fname, err := a.core.DeleteMedia(recordID)
	if err != nil {
		return err
	}

	// Delete the files from the media store.
	a.media.Delete(fname)
	a.media.Delete(thumbPrefix + fname)

	return okJSON(re, true)
}

// ServeS3Media serves media files stored in S3 when the public URL is a relative path.
func (a *App) ServeS3Media(re *pbcore.RequestEvent) error {
	key := pathParam(re, "filepath")
	if key == "" {
		return apperr.BadRequest("missing media file path")
	}

	setMediaSecurityHeaders(re.Response.Header())
	re.Response.Header().Set("Cache-Control", mediaCacheControl)

	// Stream when the store supports it instead of buffering the whole object.
	if st, ok := a.media.(media.Streamer); ok {
		rc, err := st.GetReader(key)
		if err != nil {
			a.log.Printf("error fetching media from s3 %s: %v", key, err)
			return apperr.Internal("error fetching media")
		}
		defer rc.Close()
		br := bufio.NewReaderSize(rc, 512)
		head, _ := br.Peek(512)
		return writeStream(re, http.StatusOK, http.DetectContentType(head), br)
	}

	b, err := a.media.GetBlob(key)
	if err != nil {
		a.log.Printf("error fetching media from s3 %s: %v", key, err)
		return apperr.Internal("error fetching media")
	}

	return writeStream(re, http.StatusOK, http.DetectContentType(b), bytes.NewReader(b))
}

// maxImagePixels caps thumbnail decoding at 50 megapixels.
const maxImagePixels = 50_000_000

// processImage reads the image file and returns thumbnail bytes and
// the original image's width, and height.
func processImage(file *multipart.FileHeader) (*bytes.Reader, int, int, error) {
	src, err := file.Open()
	if err != nil {
		return nil, 0, 0, err
	}
	defer src.Close()

	// Check the dimensions from the header before decoding, so a small file
	// claiming a huge canvas can't make the decoder allocate gigabytes.
	cfg, _, err := image.DecodeConfig(src)
	if err != nil {
		return nil, 0, 0, err
	}
	if int64(cfg.Width)*int64(cfg.Height) > maxImagePixels {
		return nil, 0, 0, fmt.Errorf("image is too large (%dx%d)", cfg.Width, cfg.Height)
	}
	if _, err := src.Seek(0, io.SeekStart); err != nil {
		return nil, 0, 0, err
	}

	img, err := imaging.Decode(src)
	if err != nil {
		return nil, 0, 0, err
	}

	// Encode the image into a byte slice as PNG.
	var (
		thumb = imaging.Resize(img, thumbnailSize, 0, imaging.Lanczos)
		out   bytes.Buffer
	)
	if err := imaging.Encode(&out, thumb, imaging.PNG); err != nil {
		return nil, 0, 0, err
	}

	b := img.Bounds().Max
	return bytes.NewReader(out.Bytes()), b.X, b.Y, nil
}
