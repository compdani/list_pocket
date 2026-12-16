package main

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"

	"github.com/compdani/list_pocket/internal/manager"
	"github.com/compdani/list_pocket/internal/media"
	"github.com/compdani/list_pocket/models"
)

var errNotInlineImage = errors.New("not an embeddable media image")

func (s *store) GetInlineImage(src string, remaining int) (models.Attachment, error) {
	var empty models.Attachment
	if remaining <= 0 {
		return empty, errNotInlineImage
	}
	u, err := url.Parse(src)
	if err != nil || u.User != nil || u.RawPath != "" {
		return empty, errNotInlineImage
	}
	name := path.Base(u.Path)
	if name == "." || name == ".." || name == "/" || strings.ContainsAny(name, "\\\r\n\"") {
		return empty, errNotInlineImage
	}
	// PocketBase URLs carry the collection ID (or name), record ID and stored filename.
	// Resolve from owned storage only. Do not issue requests to the supplied URL.
	if strings.Contains(u.Path, "/api/files/") {
		root, err := url.Parse(s.rootURL)
		if err != nil || (u.Host != "" || u.Scheme != "") && (u.Scheme != root.Scheme || !strings.EqualFold(u.Host, root.Host) || root.Host == "") {
			return empty, errNotInlineImage
		}
		prefix := strings.TrimSuffix(root.Path, "/") + "/api/files/"
		suffix, ok := strings.CutPrefix(u.Path, prefix)
		if !ok && u.Host == "" {
			suffix, ok = strings.CutPrefix(u.Path, "/api/files/")
		}
		parts := strings.Split(suffix, "/")
		pb := s.db.PocketBase()
		if !ok || len(parts) != 3 || parts[1] == "" || parts[2] != name || pb == nil {
			return empty, errNotInlineImage
		}
		rec, err := pb.FindRecordById("pictures", parts[1])
		if err != nil || (parts[0] != "pictures" && parts[0] != rec.Collection().Id) || rec.GetString("file") != name {
			return empty, errNotInlineImage
		}
		fs, err := pb.NewFilesystem()
		if err != nil {
			return empty, err
		}
		defer fs.Close()
		r, err := fs.GetReader(rec.BaseFilesPath() + "/" + name)
		if err != nil {
			return empty, err
		}
		defer r.Close()
		return readInlineImage(name, r, remaining)
	}
	// Retain registered media URLs from campaigns created before Pictures.
	stream, ok := s.media.(media.Streamer)
	if !ok {
		return empty, errNotInlineImage
	}
	expected, err := url.Parse(s.media.GetURL(name))
	if err != nil || u.Path != expected.Path || !strings.EqualFold(u.Host, expected.Host) || u.Scheme != expected.Scheme {
		return empty, errNotInlineImage
	}
	item, err := s.core.GetMedia("", "", name, s.media)
	if err != nil {
		return empty, err
	}
	r, err := stream.GetReader(item.URL)
	if err != nil {
		return empty, err
	}
	defer r.Close()
	return readInlineImage(name, r, remaining)
}

func readInlineImage(name string, r io.Reader, remaining int) (models.Attachment, error) {
	var empty models.Attachment
	data, err := io.ReadAll(io.LimitReader(r, int64(remaining)+1))
	if err != nil || len(data) > remaining {
		return empty, errNotInlineImage
	}
	ct := http.DetectContentType(data)
	switch ct {
	case "image/jpeg", "image/png", "image/gif", "image/webp":
		return models.Attachment{Name: name, Content: data, Header: manager.MakeAttachmentHeader(name, "base64", ct)}, nil
	default:
		return empty, errNotInlineImage
	}
}
