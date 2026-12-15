package media

import (
	"io"

	"github.com/compdani/list_pocket/models"
	"gopkg.in/volatiletech/null.v6"
)

// Media represents an uploaded object.
type Media struct {
	// ID is the PocketBase record id (API edge).
	ID string `db:"id" json:"id"`
	// RowID is the SQLite rowid used by hot-path send loops.
	RowID       int         `db:"row_id" json:"-"`
	UUID        string      `db:"uuid" json:"uuid"`
	Filename    string      `db:"filename" json:"filename"`
	ContentType string      `db:"content_type" json:"content_type"`
	Thumb       string      `db:"thumb" json:"-"`
	CreatedAt   null.Time   `db:"created_at" json:"created_at"`
	ThumbURL    null.String `json:"thumb_url"`
	Provider    string      `json:"provider"`
	Meta        models.JSON `db:"meta" json:"meta"`
	URL         string      `json:"url"`

	Total int `db:"total" json:"-"`
}

// Store represents functions to store and retrieve media (files).
type Store interface {
	Put(string, string, io.ReadSeeker) (string, error)
	Delete(string) error
	GetURL(string) string
	GetBlob(string) ([]byte, error)
}

// Streamer is implemented by stores that can hand out a file without reading
// it fully into memory. The caller must close the reader.
type Streamer interface {
	GetReader(string) (io.ReadCloser, error)
}
