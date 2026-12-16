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
	stream, ok := s.media.(media.Streamer)
	if !ok || remaining <= 0 {
		return empty, errNotInlineImage
	}
	u, err := url.Parse(src)
	if err != nil {
		return empty, errNotInlineImage
	}
	name := path.Base(u.Path)
	if name == "." || name == ".." || name == "/" || strings.ContainsAny(name, "\\\r\n\"") {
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
