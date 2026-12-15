package txemail

import (
	"bytes"
	"html/template"
	"testing"

	"github.com/compdani/list_pocket/models"
)

// Cached templates must render with each send's own function closures.
func TestCompileTplRebindsFuncsPerSend(t *testing.T) {
	render := func(who string) (string, string) {
		tpl := models.Template{Body: `{{ define "base" }}<p>{{ Who }}</p>{{ end }}`, Subject: `Hi {{ Who }}`}
		f := template.FuncMap{"Who": func() string { return who }}
		if err := compileTpl(&tpl, f); err != nil {
			t.Fatal(err)
		}
		var b, s bytes.Buffer
		if err := tpl.Tpl.ExecuteTemplate(&b, models.BaseTpl, nil); err != nil {
			t.Fatal(err)
		}
		if err := tpl.SubjectTpl.ExecuteTemplate(&s, models.BaseTpl, nil); err != nil {
			t.Fatal(err)
		}
		return b.String(), s.String()
	}
	b1, s1 := render("alice")
	b2, s2 := render("bob")
	if b1 != "<p>alice</p>" || s1 != "Hi alice" || b2 != "<p>bob</p>" || s2 != "Hi bob" {
		t.Fatalf("got %q %q / %q %q", b1, s1, b2, s2)
	}
	if tplCache.Len() == 0 {
		t.Fatal("template was not cached")
	}
}
