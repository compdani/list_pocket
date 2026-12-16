package manager

import (
	"log"
	"strings"
	"testing"

	"github.com/compdani/list_pocket/models"
)

type imageStore struct {
	testStore
	reads int
}

func (s *imageStore) GetInlineImage(src string, remaining int) (models.Attachment, error) {
	s.reads++
	if src == "https://site.test/uploads/a.png" {
		return models.Attachment{Name: "a.png", Header: MakeAttachmentHeader("a.png", "base64", "image/png"), Content: make([]byte, inlineBudget-1)}, nil
	}
	return models.Attachment{Content: []byte("too large")}, nil
}

func TestInlineCampaignDelivery(t *testing.T) {
	s := &imageStore{}
	m := New(Config{}, s, nil, log.Default())
	body := `<a href="https://site.test/uploads/a.png">link</a><IMG alt="a &amp; b" SRC='https://site.test/uploads/a.png?v=2'><img src="https://site.test/uploads/a.png"/><img src="https://site.test/uploads/b.png"><img src="cid:existing">`
	c := &models.Campaign{Body: body, Messenger: "email-team", ContentType: models.CampaignContentTypeVisual, Attribs: models.JSON{"embed_images": true}}
	if err := c.CompileTemplate(m.TemplateFuncs(c)); err != nil {
		t.Fatal(err)
	}
	p := pipe{camp: c, m: m, settled: make(chan struct{}, 1)}
	for range 2 {
		msg, err := p.newMessage(models.Subscriber{})
		if err != nil {
			t.Fatal(err)
		}
		p.msgDone()
		if len(msg.inline) != 1 || !msg.inline[0].Inline {
			t.Fatalf("attachments %d", len(msg.inline))
		}
		id := models.ContentID(msg.inline[0].Header.Get("Content-ID"))
		got := string(msg.Body())
		if strings.Count(got, "cid:"+id) != 2 || !strings.Contains(got, `<a href="https://site.test/uploads/a.png">`) || !strings.Contains(got, `<img src="https://site.test/uploads/b.png"><img src="cid:existing">`) {
			t.Fatal(got)
		}
	}
	if s.reads != 2 {
		t.Fatalf("read count %d", s.reads)
	}
	web, err := m.NewCampaignMessage(c, models.Subscriber{})
	if err != nil || string(web.Body()) != body || c.Body != body {
		t.Fatal("web body changed", string(web.Body()), err)
	}
	c.Attribs = nil
	m.EmbedImages(&web, &p.images)
	if string(web.Body()) != body {
		t.Fatal("disabled embedding rewrote URLs")
	}
}
