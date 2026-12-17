package main

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"slices"
	"testing"

	pbcore "ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/compdani/list_pocket/internal/auth"
	"github.com/compdani/list_pocket/internal/manager"
	"github.com/compdani/list_pocket/models"
	pbmcp "github.com/compdani/pocketbase-mcp"
	"gopkg.in/volatiletech/null.v6"
)

func TestTagOnlyCampaignDraft(t *testing.T) {
	a, _, _ := boardsTestApp(t)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	first, err := a.core.CreateList(models.List{Name: "First"})
	check(err)
	second, err := a.core.CreateList(models.List{Name: "Second"})
	check(err)
	_, err = a.core.CreateList(models.List{Name: "Inactive", Status: "inactive"})
	check(err)
	for email, tags := range map[string][]string{"one@example.org": {"VIP Member"}, "two@example.org": {"vip member", "skip"}, "three@example.org": {"other"}} {
		_, _, err := a.core.InsertSubscriber(models.Subscriber{Email: email, Attribs: models.JSON{"tags": tags}}, []int{first.ID, second.ID}, nil, true, false)
		check(err)
	}
	admin := auth.User{UserRoleID: auth.SuperAdminRoleID}
	req := campReq{Campaign: models.Campaign{Type: "regular", Messenger: "email", IncludeTags: []string{" vip member "}, ExcludeTags: []string{"skip"}}}
	lists, err := a.campaignAudienceLists(admin, &req)
	check(err)
	if len(lists) != 2 || !slices.Contains(lists, first.RecordID) || !slices.Contains(lists, second.RecordID) {
		t.Fatalf("scope %v", lists)
	}
	count, err := a.core.EstimateCampaignAudience(t.Context(), req.Campaign, lists)
	check(err)
	if count != 1 {
		t.Fatalf("count %d", count)
	}
	scoped := auth.User{UserRoleID: 42, GetListIDs: []string{first.RecordID}}
	lists, err = a.campaignAudienceLists(scoped, &req)
	check(err)
	if !slices.Equal(lists, scoped.GetListIDs) {
		t.Fatalf("scoped %v", lists)
	}
	for _, bad := range []campReq{
		{Campaign: models.Campaign{IncludeTags: []string{" "}, ExcludeTags: []string{"vip"}}},
		{Campaign: models.Campaign{Type: "optin", IncludeTags: []string{"vip"}}},
		{Campaign: req.Campaign, ListRecordIDs: []string{second.RecordID}},
		{Campaign: req.Campaign, ListIDs: []int{123}},
	} {
		lists, err = a.campaignAudienceLists(scoped, &bad)
		check(err)
		if len(lists) != 0 {
			t.Fatalf("expanded invalid audience %v", lists)
		}
	}
}

func TestAssistantVisualWrapper(t *testing.T) {
	a, _, _ := boardsTestApp(t)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	_, err := a.core.CreateList(models.List{Name: "News"})
	check(err)
	tpl, err := a.core.CreateTemplate("Base DREIA", "campaign_visual", "", []byte(`Logo {{ template "content" . }} Footer`), null.String{}, "")
	check(err)
	draft := map[string]any{"name": "Draft", "subject": "News", "body": "Message", "include_tags": []string{"VIP"}}
	args := map[string]any{"draft": draft}
	_, err = a.prepareCampaignProposal(t.Context(), pbmcp.Principal{}, args)
	check(err)
	if draft["template_id"] != tpl.RecordID || draft["template_name"] != "Base DREIA" {
		t.Fatalf("proposal %v", draft)
	}
	setup := newSetupTestApp(t)
	a.log, a.i18n, a.cfg = setup.log, setup.i18n, &Config{FromEmail: "team@example.com"}
	a.auth = &auth.Auth{}
	a.manager = manager.New(manager.Config{}, nil, a.i18n, a.log)
	check(a.manager.AddMessenger(&resetMailCapture{}))
	re := &pbcore.RequestEvent{App: a.pb}
	re.Request = httptest.NewRequest("POST", "/", nil)
	re.Set(auth.UserHTTPCtxKey, auth.User{UserRoleID: auth.SuperAdminRoleID})
	previewBody, err := json.Marshal(draft)
	check(err)
	event := &pbcore.RequestEvent{App: a.pb}
	event.Request = httptest.NewRequest("POST", "/", bytes.NewReader(previewBody))
	event.Request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	event.Response = response
	check(a.PreviewCampaignDraft(event))
	if !bytes.Contains(response.Body.Bytes(), []byte("Logo Message Footer")) {
		t.Fatalf("unsaved preview %s", response.Body.String())
	}
	raw, err := json.Marshal(args)
	check(err)
	_, err = a.executeAssistantTool(re, "create_campaign_draft", raw, true)
	check(err)
	c, err := a.pb.FindFirstRecordByData("campaigns", "name", "Draft")
	check(err)
	preview, err := a.core.GetCampaignForPreview(c.Id, "")
	check(err)
	if preview.TemplateID.String != tpl.RecordID || preview.ContentType != "richtext" || !slices.Equal(preview.IncludeTags, []string{"VIP"}) || preview.Status != "draft" {
		t.Fatal("lost visual wrapper")
	}
	check(preview.CompileTemplate(nil))
	var b bytes.Buffer
	check(preview.Tpl.ExecuteTemplate(&b, models.BaseTpl, nil))
	if b.String() != "Logo Message Footer" {
		t.Fatal(b.String())
	}
	other, err := a.core.CreateTemplate("Another", "campaign", "", []byte(tplTag), null.String{}, "")
	check(err)
	delete(draft, "template_id")
	if _, err = a.prepareCampaignProposal(t.Context(), pbmcp.Principal{}, args); err == nil {
		t.Fatal("ambiguous choice accepted")
	}
	check(a.core.SetDefaultTemplate(other.RecordID))
	_, err = a.prepareCampaignProposal(t.Context(), pbmcp.Principal{}, args)
	check(err)
	if draft["template_id"] != other.RecordID {
		t.Fatal("default template ignored")
	}
	draft["template_id"] = tpl.RecordID
	_, err = a.prepareCampaignProposal(t.Context(), pbmcp.Principal{}, args)
	check(err)
	if draft["template_id"] != tpl.RecordID || draft["template_name"] != tpl.Name {
		t.Fatal("explicit choice overwritten")
	}
	delete(draft, "include_tags")
	draft["tags"] = []string{"VIP"}
	if _, err = a.prepareCampaignProposal(t.Context(), pbmcp.Principal{}, args); err == nil {
		t.Fatal("campaign labels accepted as audience")
	}
}
