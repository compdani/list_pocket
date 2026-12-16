package main

import (
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase"
	pbcore "ganigeorgiev.com/pocketbase/pocketbase/core"
)

func TestAIBuilderTemplateRule(t *testing.T) {
	pbApp := pocketbase.NewWithConfig(pocketbase.Config{DefaultDataDir: t.TempDir()})
	if err := pbApp.Bootstrap(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pbApp.ResetBootstrapState() })
	if err := pbApp.RunAppMigrations(); err != nil {
		t.Fatal(err)
	}
	col, err := pbApp.FindCollectionByNameOrId("templates")
	if err != nil {
		t.Fatal(err)
	}
	newTpl := func(name, body string) string {
		rec := pbcore.NewRecord(col)
		rec.Set("name", name)
		rec.Set("type", "campaign")
		rec.Set("body", body)
		if err := pbApp.Save(rec); err != nil {
			t.Fatal(err)
		}
		return rec.Id
	}
	blank := newTpl("Blank", `{{ template "content" . }}`)
	footer := newTpl("With footer", `{{ template "content" . }}<a href="{{ UnsubscribeURL }}">Unsubscribe</a>`)
	a := &App{pb: pbApp}

	cases := []struct {
		name string
		req  aiBuilderGenerateReq
		role string
		want string
	}{
		{"blank template", aiBuilderGenerateReq{Context: aiBuilderContext{Origin: "campaign_editor", EditorMode: "richtext"}, Current: aiBuilderCurrent{TemplateID: blank}},
			"campaign", "has no unsubscribe link"},
		{"template with footer", aiBuilderGenerateReq{Context: aiBuilderContext{Origin: "campaign_editor", EditorMode: "html"}, Current: aiBuilderCurrent{TemplateID: footer}},
			"campaign", "already has a footer"},
		{"visual campaign", aiBuilderGenerateReq{Context: aiBuilderContext{Origin: "campaign_editor", EditorMode: "visual"}, Current: aiBuilderCurrent{TemplateID: footer}},
			"standalone", "No template wraps this body"},
		{"template editor", aiBuilderGenerateReq{Context: aiBuilderContext{Origin: "template_editor", EditorMode: "html", TemplateType: "campaign"}, Current: aiBuilderCurrent{TemplateID: footer}},
			"template", `{{ template "content" . }}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			info := a.aiBuilderTemplateFor(tc.req)
			if info == nil || info.Role != tc.role {
				t.Fatalf("got %+v, want role %s", info, tc.role)
			}
			tc.req.Template = info
			rules := aiBuilderUserPayload(tc.req)["rules"].([]string)
			if last := rules[len(rules)-1]; !strings.Contains(last, tc.want) {
				t.Fatalf("rule %q does not contain %q", last, tc.want)
			}
		})
	}
}
