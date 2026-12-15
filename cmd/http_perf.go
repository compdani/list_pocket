package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	stdfs "io/fs"
	"net/http"
	"path"
	"path/filepath"
	"strings"
	"sync"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	pbcore "ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/hook"
)

// gzipMinLength skips compressing tiny responses, where gzip's overhead
// outweighs the savings.
const gzipMinLength = 1024

// precompressedExts are formats that don't shrink further under gzip.
var precompressedExts = map[string]bool{
	".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".webp": true, ".avif": true,
	".ico": true, ".woff": true, ".woff2": true, ".zip": true, ".gz": true, ".br": true,
	".mp4": true, ".webm": true, ".mp3": true, ".pdf": true,
}

// compressMiddleware gzips responses except event streams, range requests and
// already-compressed files. The skip test runs before the handler, so it goes
// by path and request headers rather than the response content type.
func compressMiddleware() *hook.Handler[*pbcore.RequestEvent] {
	gz := apis.GzipWithConfig(apis.GzipConfig{MinLength: gzipMinLength})
	return &hook.Handler[*pbcore.RequestEvent]{
		Id: "listpocketGzip",
		Func: func(e *pbcore.RequestEvent) error {
			if skipCompression(e.Request) {
				return e.Next()
			}
			return gz.Func(e)
		},
	}
}

func skipCompression(r *http.Request) bool {
	if r.Header.Get("Range") != "" {
		return true
	}
	if strings.Contains(r.Header.Get("Accept"), "text/event-stream") {
		return true
	}
	p := r.URL.Path
	switch {
	case p == "/mailapi/events",
		strings.HasSuffix(p, "/stream"),
		strings.HasPrefix(p, "/api/mcp/"):
		return true
	}
	return precompressedExts[strings.ToLower(path.Ext(p))]
}

// contentETag is a strong ETag for a byte slice.
func contentETag(b []byte) string {
	sum := sha256.Sum256(b)
	return `"` + hex.EncodeToString(sum[:12]) + `"`
}

// etagMatches reports whether the request's If-None-Match covers etag.
func etagMatches(r *http.Request, etag string) bool {
	inm := r.Header.Get("If-None-Match")
	if inm == "" {
		return false
	}
	for _, part := range strings.Split(inm, ",") {
		part = strings.TrimSpace(part)
		if part == "*" || strings.TrimPrefix(part, "W/") == etag {
			return true
		}
	}
	return false
}

// cachedStatic serves an asset directory with Cache-Control and a content
// ETag (embedded files have no modtime, so there's no Last-Modified to
// revalidate against). Hashed bundle names can be cached forever; other
// assets are immutable only when the URL carries a ?v= version.
func cachedStatic(fsys stdfs.FS, hashedNames bool) func(*pbcore.RequestEvent) error {
	serve := apis.Static(fsys, false)
	var etags sync.Map // cleaned path -> etag ("" if unreadable)
	return func(e *pbcore.RequestEvent) error {
		name := filepath.ToSlash(filepath.Clean(strings.TrimPrefix(e.Request.PathValue(apis.StaticWildcardParam), "/")))
		h := e.Response.Header()
		switch {
		case hashedNames, e.Request.URL.Query().Get("v") != "":
			h.Set("Cache-Control", "public, max-age=31536000, immutable")
		default:
			h.Set("Cache-Control", "public, max-age=3600")
		}
		tag, ok := etags.Load(name)
		if !ok {
			etag := ""
			if b, err := stdfs.ReadFile(fsys, name); err == nil {
				etag = contentETag(b)
			}
			tag, _ = etags.LoadOrStore(name, etag)
		}
		if etag := tag.(string); etag != "" {
			h.Set("ETag", etag)
		}
		return serve(e)
	}
}

// writeCachedBlob writes b with an ETag, answering 304 when the client
// already has it. Cache-Control "no-cache" makes browsers revalidate every
// time, which is cheap with the ETag.
func writeCachedBlob(re *pbcore.RequestEvent, contentType, etag string, b []byte) error {
	h := re.Response.Header()
	h.Set("Cache-Control", "no-cache")
	h.Set("ETag", etag)
	if etagMatches(re.Request, etag) {
		re.Response.WriteHeader(http.StatusNotModified)
		return nil
	}
	return writeBlob(re, http.StatusOK, contentType, b)
}

// langPack is a pre-serialized /mailapi/lang response.
type langPack struct {
	body []byte
	etag string
}

// langCache holds the language list and serialized language packs. The asset
// filesystem doesn't change while the process runs.
type langCache struct {
	listOnce sync.Once
	list     []i18nLang
	listErr  error

	packs sync.Map // code -> *langPack
}

func (c *langCache) langs(fsys stdfs.FS) ([]i18nLang, error) {
	c.listOnce.Do(func() {
		c.list, c.listErr = getI18nLangList(fsys)
	})
	return c.list, c.listErr
}

func (c *langCache) pack(code string, fsys stdfs.FS) (*langPack, bool) {
	if p, ok := c.packs.Load(code); ok {
		return p.(*langPack), true
	}
	i, ok, err := getI18nLang(code, fsys)
	if err != nil && !ok {
		return nil, false
	}
	fallback := err != nil // unknown language: served as the default pack
	body, err := json.Marshal(okResp{Data: json.RawMessage(i.JSON())})
	if err != nil {
		return nil, false
	}
	p := &langPack{body: body, etag: contentETag(body)}
	if fallback {
		// Don't let arbitrary codes grow the cache.
		return p, true
	}
	stored, _ := c.packs.LoadOrStore(code, p)
	return stored.(*langPack), true
}
