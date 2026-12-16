package main

import (
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"

	pbcore "ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/filesystem"
	"github.com/compdani/list_pocket/internal/manager"
	legacy "github.com/compdani/list_pocket/internal/media/providers/filesystem"
	"github.com/compdani/list_pocket/internal/pbdb"
	"github.com/compdani/list_pocket/models"
)

func TestInlineMediaOwnership(t *testing.T) {
	a, _, _ := boardsTestApp(t)
	dir := t.TempDir()
	fs, err := legacy.New(legacy.Opts{RootURL: "https://site.test", UploadURI: "/uploads", UploadPath: dir})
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

func TestInlinePocketBasePicture(t *testing.T) {
	a, _, _ := boardsTestApp(t)
	s := store{db: pbdb.MustNewFromPocketBase(a.pb), rootURL: "https://site.test/mail"}
	col, err := a.pb.FindCollectionByNameOrId("pictures")
	if err != nil {
		t.Fatal(err)
	}
	rec := pbcore.NewRecord(col)
	raw := []byte("GIF89a test")
	file, err := filesystem.NewFileFromBytes(raw, "sample.gif")
	if err != nil {
		t.Fatal(err)
	}
	rec.Set("file", file)
	rec.Set("original_name", "sample.gif")
	if err := a.pb.Save(rec); err != nil {
		t.Fatal(err)
	}
	name := rec.GetString("file")
	tail := rec.Id + "/" + name
	src := s.rootURL + "/api/files/" + col.Id + "/" + tail
	for _, url := range []string{src, "/api/files/pictures/" + tail, "/mail/api/files/" + col.Id + "/" + tail + "?v=1"} {
		part, err := s.GetInlineImage(url, len(raw))
		if err != nil || string(part.Content) != string(raw) || part.Name != name {
			t.Fatalf("%s: %v", url, err)
		}
	}
	for _, url := range []string{"https://other.test/mail/api/files/pictures/" + tail, "/api/files/users/" + tail, src + "x", "/api/files/pictures/other/" + name, "/api/files/pictures/../" + tail, "/api/files/pictures/" + rec.Id + "%2f" + name} {
		if _, err := s.GetInlineImage(url, 100); err == nil {
			t.Fatal(url)
		}
	}
	if _, err := s.GetInlineImage(src, len(raw)-1); err == nil {
		t.Fatal("size limit ignored")
	}
	// Run the actual campaign renderer and delivery conversion with the PB file.
	mgr := manager.New(manager.Config{}, &s, nil, log.Default())
	body := `<img src="` + src + `?v=1"><img src="https://other.test/image.png">`
	campaign := &models.Campaign{Body: body, ContentType: models.CampaignContentTypeRichtext, Messenger: "email", Attribs: models.JSON{"embed_images": true}}
	if err := campaign.CompileTemplate(mgr.TemplateFuncs(campaign)); err != nil {
		t.Fatal(err)
	}
	msg, err := mgr.NewCampaignMessage(campaign, models.Subscriber{})
	if err != nil {
		t.Fatal(err)
	}
	mgr.EmbedImages(&msg, &manager.InlineImages{})
	got := string(msg.Body())
	if !strings.Contains(got, `src="cid:`) || !strings.Contains(got, "https://other.test/image.png") || campaign.Body != body {
		t.Fatal(got)
	}
	if err := a.pb.Delete(rec); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetInlineImage(src, 100); err == nil {
		t.Fatal("deleted picture")
	}
}
