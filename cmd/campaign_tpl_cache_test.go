package main

import (
	"io"
	"log"
	"testing"

	"github.com/compdani/list_pocket/internal/manager"
	"github.com/compdani/list_pocket/models"
)

func TestCompileCampaignCachedReusesAndInvalidates(t *testing.T) {
	a := &App{manager: manager.New(manager.Config{}, nil, nil, log.New(io.Discard, "", 0))}
	base := models.Campaign{Base: models.Base{RecordID: "camprid01234501"}, Messenger: "email", ContentType: models.CampaignContentTypeHTML, Subject: "Hi {{ .Subscriber.Name }}", Body: "<p>one</p>"}

	c1, c2 := base, base
	if err := a.compileCampaignCached(&c1, false); err != nil {
		t.Fatal(err)
	}
	if err := a.compileCampaignCached(&c2, false); err != nil {
		t.Fatal(err)
	}
	if c1.Tpl == nil || c1.Tpl != c2.Tpl || c1.SubjectTpl != c2.SubjectTpl {
		t.Fatal("identical campaign was recompiled")
	}

	edited := base
	edited.Body = "<p>two</p>"
	if err := a.compileCampaignCached(&edited, false); err != nil {
		t.Fatal(err)
	}
	if edited.Tpl == c1.Tpl {
		t.Fatal("edited body served a stale template")
	}

	subj := base
	if err := a.compileCampaignCached(&subj, true); err != nil {
		t.Fatal(err)
	}
	if subj.Tpl != nil || subj.SubjectTpl == nil || subj.SubjectTpl == c1.SubjectTpl {
		t.Fatal("subject-only compile must be cached separately from full compiles")
	}
}
