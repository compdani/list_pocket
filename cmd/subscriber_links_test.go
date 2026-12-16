package main

import (
	"html"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	pbcore "ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/compdani/list_pocket/internal/auth"
	"github.com/compdani/list_pocket/internal/manager"
	"github.com/compdani/list_pocket/internal/subscriberlinks"
	"github.com/compdani/list_pocket/models"
)

func TestSubscriberLinkRoutes(t *testing.T) {
	a, id, _ := boardsTestApp(t)
	setup := newSetupTestApp(t)
	a.renderer, a.i18n, a.log = setup.renderer, setup.i18n, setup.log
	a.cfg = &Config{}
	a.cfg.Privacy.AllowExport = true
	a.cfg.Privacy.AllowWipe = true
	a.cfg.Privacy.AllowPreferences = true
	a.auth = &auth.Auth{}
	mail := &resetMailCapture{}
	a.emailMsgr = mail
	signer, err := subscriberlinks.Load(a.pb, "", true)
	if err != nil {
		t.Fatal(err)
	}
	a.urlCfg = &UrlConfig{Links: signer}
	routes, err := apis.NewRouter(a.pb)
	if err != nil {
		t.Fatal(err)
	}
	routes.BindFunc(func(e *pbcore.RequestEvent) error { e.Set(appContextKey, a); return e.Next() })
	registerHandlers(routes, a)
	mux, err := routes.BuildMux()
	if err != nil {
		t.Fatal(err)
	}
	req := func(method, path, body string, status int) string {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		out := httptest.NewRecorder()
		mux.ServeHTTP(out, r)
		if out.Code != status {
			t.Fatalf("%s %s: got %d want %d: %.220s", method, path, out.Code, status, out.Body.String())
		}
		return html.UnescapeString(out.Body.String())
	}
	first, err := a.core.CreateList(models.List{Name: "First", Optin: models.ListOptinDouble})
	if err != nil {
		t.Fatal(err)
	}
	second, err := a.core.CreateList(models.List{Name: "Second", Optin: models.ListOptinDouble})
	if err != nil {
		t.Fatal(err)
	}
	sub, _, err := a.core.InsertSubscriber(models.Subscriber{Email: "pending@example.com"}, []int{first.ID, second.ID}, nil, false, false)
	if err != nil {
		t.Fatal(err)
	}
	optin := signer.Sign("/o/" + sub.RecordID + "?l=" + first.UUID)
	req("GET", optin, "", 200)
	req("POST", optin+"&l="+second.UUID, "confirm=true", 403)
	req("POST", optin, "confirm=true&l="+second.UUID, 200)
	pending, err := a.core.GetSubscriberLists(0, sub.RecordID, nil, nil, models.SubscriptionStatusUnconfirmed, "")
	if err != nil || len(pending) != 1 || pending[0].UUID != second.UUID {
		t.Fatalf("expected only second list pending, got %+v (%v)", pending, err)
	}
	base := "/s/_______________/" + id
	req("GET", base, "", 403)
	page := req("GET", signer.Sign(base), "", 200)
	manage := signer.Sign(base + "?manage=true")
	if !strings.Contains(page, manage) {
		t.Fatal("missing signed manage link")
	}
	req("GET", manage, "", 200)
	req("POST", signer.Sign(base), "List-Unsubscribe=One-Click", 200)
	req("POST", signer.Sign(base), "manage=true", 403)
	req("GET", "/subscription/optin/00000000-0000-4000-a000-000000000000", "", 403)
	req("GET", "/m/_______________/"+id, "", 403)
	req("GET", "/v/_______________/"+id+"/px.png", "", 403)
	req("GET", "/l/_______________/_______________/"+id, "", 403)
	wipe := "/subscription/wipe/" + id
	req("POST", wipe, "", 403)
	req("POST", signer.Sign(wipe), "", 200)
	if len(mail.messages) != 1 || mail.messages[0].To[0] != "a@example.com" {
		t.Fatal("missing mailbox verification")
	}
	m := regexp.MustCompile(`<strong>([^<]+)</strong>`).FindSubmatch(mail.messages[0].Body)
	if len(m) != 2 {
		t.Fatal("missing code")
	}
	body := "verify=true&code=" + string(m[1])
	req("POST", signer.Sign("/subscription/export/"+id), body, 400)
	req("POST", signer.Sign(wipe), body, 200)
	if _, err := a.pb.FindRecordById("subscribers", id); err == nil {
		t.Fatal("subscriber still exists")
	}
}

func TestSignedCampaignRendering(t *testing.T) {
	a, id, _ := boardsTestApp(t)
	signer, err := subscriberlinks.Load(a.pb, "", true)
	if err != nil {
		t.Fatal(err)
	}
	m := manager.New(manager.Config{Links: signer, UnsubURL: "/s/%s/%s", OptinURL: "/o/%s?%s", MessageURL: "/m/%s/%s", ViewTrackURL: "/v/%s/%s/px.png"}, nil, nil, newSetupTestApp(t).log)
	c := models.Campaign{Base: models.Base{RecordID: "campaign"}, ContentType: models.CampaignContentTypeVisual, Body: `<a href="{{ OptinURL }}l=first&amp;l=second">confirm</a><a href="{{ UnsubscribeURL }}">leave</a><a href="{{ ManageURL }}">edit</a><a href="{{ MessageURL }}">read</a>{{ TrackView }}`}
	if err := c.CompileTemplate(m.TemplateFuncs(&c)); err != nil {
		t.Fatal(err)
	}
	msg, err := m.NewCampaignMessage(&c, models.Subscriber{Base: models.Base{RecordID: id}})
	if err != nil {
		t.Fatal(err)
	}
	body := html.UnescapeString(string(msg.Body()))
	links := regexp.MustCompile(`(?:href|src)="([^"]+)"`).FindAllStringSubmatch(body, -1)
	if len(links) != 5 || !strings.Contains(body, "l=first&l=second") {
		t.Fatal(body)
	}
	for _, link := range links {
		u, err := url.Parse(link[1])
		if err != nil || !signer.Valid(u, false, time.Now()) {
			t.Fatal(link[1])
		}
	}
}
