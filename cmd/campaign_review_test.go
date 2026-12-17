package main

import (
	"net/http/httptest"
	"testing"

	pbcore "ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/compdani/list_pocket/internal/manager"
	"github.com/compdani/list_pocket/models"
	"gopkg.in/volatiletech/null.v6"
)

func TestReviewCampaign(t *testing.T) {
	a, _, _ := boardsTestApp(t)
	a.manager = manager.New(manager.Config{}, nil, nil, nil)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	list, err := a.core.CreateList(models.List{Name: "News"})
	check(err)
	sub, _, err := a.core.InsertSubscriber(models.Subscriber{Email: "reader@example.org", Name: "Reader"}, []int{list.ID}, nil, true, false)
	check(err)
	draft := campaignReviewRequest{Subject: "News", Body: `Hello {{ .Subscriber.Attribs.town }} <a href="https://example.org@TrackLink">Read</a><a href="#">Fix</a><img src="https://example.org/img"><img src="" alt="">`, ContentType: "html"}
	tpl, err := a.core.CreateTemplate("Wrapped", "campaign", "", []byte(`{{ template "content" . }} <a href="{{ UnsubscribeURL }}">Unsubscribe</a>`), null.String{}, "")
	check(err)
	draft.TemplateID = tpl.RecordID
	old, err := a.core.CreateCampaign(models.Campaign{Subject: draft.Subject, Name: "Prior", Body: draft.Body, Type: "regular", Messenger: "email", Status: "finished"}, []int{list.ID}, nil)
	check(err)
	col, err := a.pb.FindCollectionByNameOrId("campaign_send_ledger")
	check(err)
	row := pbcore.NewRecord(col)
	row.Set("subscriber_id", sub.RecordID)
	row.Set("campaign_id", old.RecordID)
	row.Set("status", "sent")
	check(a.pb.Save(row))
	re := &pbcore.RequestEvent{App: a.pb}
	re.Request = httptest.NewRequest("POST", "/", nil)
	c := models.Campaign{Messenger: "email", Type: "regular"}
	lists := []string{list.RecordID, list.RecordID}
	checks, err := a.reviewCampaign(re, c, lists, draft, true)
	check(err)
	if !checks.TrackedLink || checks.Count != 1 || checks.RenderFailed || checks.InvalidLinks != 1 || checks.InvalidImages != 1 || checks.MissingAlt != 1 || !checks.Unsubscribe || checks.Missing != 1 || checks.Duplicate != 1 || checks.Recent != 1 {
		t.Fatalf("unexpected checks %+v", checks)
	}
	_, err = a.pb.DB().NewQuery("UPDATE campaign_send_ledger SET updated=datetime('now','-2 days')").Execute()
	check(err)
	checks, err = a.reviewCampaign(re, c, lists, draft, true)
	check(err)
	if checks.Recent != 0 || checks.Duplicate != 1 {
		t.Fatalf("incorrect time windows %+v", checks)
	}
	_, err = a.pb.DB().NewQuery("UPDATE campaign_send_ledger SET updated=datetime('now','-8 days')").Execute()
	check(err)
	checks, err = a.reviewCampaign(re, c, lists, draft, true)
	check(err)
	if checks.Duplicate != 0 {
		t.Fatalf("expired delivery included %+v", checks)
	}
	_, err = a.pb.DB().NewQuery("UPDATE campaign_send_ledger SET updated=datetime('now')").Execute()
	check(err)
	c.RecordID = old.RecordID
	draft.ContentType = "visual"
	checks, err = a.reviewCampaign(re, c, lists, draft, false)
	check(err)
	if checks.Unsubscribe || checks.Recent != 0 || checks.Duplicate != 0 || checks.Missing != 0 || checks.FieldsChecked {
		t.Fatalf("self, hidden fields or unused template included %+v", checks)
	}
	draft.Body = "{{ badTemplate }}"
	checks, err = a.reviewCampaign(re, c, lists, draft, true)
	check(err)
	if !checks.RenderFailed {
		t.Fatal("failed template reported as checked")
	}
}

func TestReviewEmailTargets(t *testing.T) {
	for _, raw := range []string{"", "/page", "https://", "#", "javascript:alert(1)", "#ZgotmplZ", "https://bad host"} {
		if validEmailTarget(raw, false) {
			t.Errorf("accepted %q", raw)
		}
	}
	for _, raw := range []string{"https://example.org", "mailto:a@example.org", "tel:+10000000000", "#section"} {
		if !validEmailTarget(raw, false) {
			t.Errorf("rejected %q", raw)
		}
	}
}
