package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/compdani/list_pocket/internal/media/providers/filesystem"
	"github.com/compdani/list_pocket/models"
)

func TestInlineMediaOwnership(t *testing.T) {
	a, _, _ := boardsTestApp(t)
	dir := t.TempDir()
	fs, err := filesystem.New(filesystem.Opts{RootURL: "https://site.test", UploadURI: "/uploads", UploadPath: dir})
	if err != nil {
		t.Fatal(err)
	}
	s := store{core: a.core, media: fs}
	data := []byte("GIF89a...")
	if err := os.WriteFile(filepath.Join(dir, "owned.gif"), data, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetInlineImage(fs.GetURL("owned.gif"), 100); err == nil {
		t.Fatal("unregistered file")
	}
	item, err := a.core.InsertMedia("owned.gif", "", "image/gif", models.JSON{}, "filesystem", fs)
	if err != nil {
		t.Fatal(err)
	}
	part, err := s.GetInlineImage(item.URL, len(data))
	if err != nil || string(part.Content) != string(data) {
		t.Fatal(err)
	}
	for _, src := range []string{item.URL, "https://third.test/uploads/owned.gif", "https://site.test/other/owned.gif", "https://site.test/uploads/../owned.gif"} {
		limit := 100
		if src == item.URL {
			limit = len(data) - 1
		}
		if _, err := s.GetInlineImage(src, limit); err == nil {
			t.Fatal(src)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "owned.gif"), []byte("<html>"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetInlineImage(item.URL, 100); err == nil {
		t.Fatal("non-image accepted")
	}
}
