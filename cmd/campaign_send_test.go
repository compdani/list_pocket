package main

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	pbcore "ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/compdani/list_pocket/internal/auth"
	"github.com/compdani/list_pocket/internal/manager"
	"github.com/compdani/list_pocket/internal/subimporter"
	"github.com/compdani/list_pocket/models"
)

func TestCampaignDeliveryPermissions(t *testing.T) {
	a, _, _ := boardsTestApp(t)
	setup := newSetupTestApp(t)
	a.log, a.i18n, a.cfg = setup.log, setup.i18n, &Config{FromEmail: "team@example.com"}
	a.importer = subimporter.New(subimporter.Options{}, nil, a.i18n)
	a.manager = manager.New(manager.Config{}, nil, a.i18n, a.log)
	if err := a.manager.AddMessenger(&resetMailCapture{}); err != nil {
		t.Fatal(err)
	}
	list, err := a.core.CreateList(models.List{Name: "Allowed"})
	if err != nil {
		t.Fatal(err)
	}
	outside, err := a.core.CreateList(models.List{Name: "Outside"})
	if err != nil {
		t.Fatal(err)
	}
	managerOnly := auth.User{UserRoleID: 12, PermissionsMap: map[string]struct{}{auth.PermCampaignsManageAll: {}, auth.PermListGetAll: {}}}
	sender := auth.User{UserRoleID: 13, PermissionsMap: map[string]struct{}{auth.PermCampaignsManage: {}, auth.PermCampaignsSend: {}}, GetListIDs: []string{list.RecordID}, ListPermissionsMap: map[string]map[string]struct{}{list.RecordID: {auth.PermListGet: {}}}}
	request := func(user auth.User, id, body string) *pbcore.RequestEvent {
		e := &pbcore.RequestEvent{App: a.pb}
		e.Request = httptest.NewRequest("PUT", "/", strings.NewReader(body))
		e.Request.Header.Set("Content-Type", "application/json")
		e.Request.SetPathValue("id", id)
		e.Response = httptest.NewRecorder()
		e.Set(auth.UserHTTPCtxKey, user)
		return e
	}
	tagDraft := `{"name":"Tag draft","subject":"Hello","body":"Message","include_tags":["VIP Member"]}`
	if err := a.CreateCampaign(request(sender, "", tagDraft)); err != nil {
		t.Fatal(err)
	}
	tagged, err := a.pb.FindFirstRecordByData("campaigns", "name", "Tag draft")
	if err != nil {
		t.Fatal(err)
	}
	if err := a.checkCampaignSend(sender, tagged.Id); err != nil {
		t.Fatal(err)
	}
	if err := a.UpdateCampaign(request(managerOnly, tagged.Id, tagDraft)); err != nil {
		t.Fatal(err)
	}
	if !isHTTPStatus(a.checkCampaignSend(sender, tagged.Id), 403) {
		t.Fatal("updated audience omitted additional list")
	}
	for _, extra := range []string{`"include_tags":[" "]`, `"exclude_tags":["vip"]`, `"include_tags":["vip"],"list_record_ids":["missing"]`} {
		if err := a.CreateCampaign(request(sender, "", `{"name":"Bad","subject":"Hello",`+extra+`}`)); err == nil {
			t.Fatalf("accepted %s", extra)
		}
	}
	data := fmt.Sprintf(`{"name":"Test","subject":"Hello","body":"Body","status":"running","messenger":"email","list_record_ids":["%s"]}`, list.RecordID)
	if err := a.CreateCampaign(request(managerOnly, "", data)); err != nil {
		t.Fatal(err)
	}
	rec, err := a.pb.FindFirstRecordByData("campaigns", "name", "Test")
	if err != nil || rec.GetString("status") != "draft" {
		t.Fatalf("create should force draft: %v", err)
	}
	if err := a.UpdateCampaign(request(managerOnly, rec.Id, data)); err != nil {
		t.Fatal(err)
	}
	for _, handler := range []func(*pbcore.RequestEvent) error{a.TestCampaign, a.RecoverCampaign, a.UpdateCampaignStatus} {
		for _, status := range []string{"running", "scheduled"} {
			err := handler(request(managerOnly, rec.Id, `{"status":"`+status+`"}`))
			if !isHTTPStatus(err, 403) {
				t.Fatalf("expected denial for %s, got %v", status, err)
			}
		}
	}
	mixed, err := a.core.CreateCampaign(models.Campaign{Name: "Mixed", Subject: "Hello"}, []int{list.ID, outside.ID}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !isHTTPStatus(a.checkCampaignSend(sender, mixed.RecordID), 403) {
		t.Fatal("partial audience accepted")
	}
	if err := a.UpdateCampaignStatus(request(sender, rec.Id, `{"status":"running"}`)); err != nil {
		t.Fatal(err)
	}
	reloaded, err := a.pb.FindRecordById("campaigns", rec.Id)
	if err != nil || reloaded.GetString("status") != "running" {
		t.Fatal("authorized start failed")
	}
	reloaded.Set("status", "scheduled")
	if err := a.pb.Save(reloaded); err != nil {
		t.Fatal(err)
	}
	if !isHTTPStatus(a.UpdateCampaign(request(managerOnly, rec.Id, data)), 403) {
		t.Fatal("scheduled content edited without send")
	}
	col, err := a.pb.FindCollectionByNameOrId("flow_approvals")
	if err != nil {
		t.Fatal(err)
	}
	approval := pbcore.NewRecord(col)
	approval.Set("kind", "tool")
	approval.Set("status", "pending")
	approval.Set("node_run", "testnode")
	approval.Set("payload", map[string]any{"tool": "campaigns.start", "input": map[string]any{"campaign": rec.Id}})
	if err := a.pb.SaveNoValidate(approval); err != nil {
		t.Fatal(err)
	}
	if !isHTTPStatus(a.checkSendApproval(request(managerOnly, "", ""), approval.Id, true, nil), 403) {
		t.Fatal("approval bypassed send permission")
	}
	if err := a.checkSendApproval(request(sender, "", ""), approval.Id, true, nil); err != nil {
		t.Fatal(err)
	}
	if err := a.checkSendApproval(request(sender, "", ""), approval.Id, true, map[string]any{"input": map[string]any{"campaign": mixed.RecordID}}); err == nil {
		t.Fatal("edited approval bypassed scope")
	}
}

func TestWorkflowSender(t *testing.T) {
	f := newMCPFixture(t)
	a := f.app
	col, err := a.pb.FindCollectionByNameOrId("flow_approvals")
	if err != nil {
		t.Fatal(err)
	}
	r := pbcore.NewRecord(col)
	r.Set("kind", "tool")
	r.Set("status", "approved")
	r.Set("node_run", "approvednode")
	r.Set("decided_by", f.admin.Id)
	r.Set("payload", map[string]any{"tool": "campaigns.start", "input": map[string]any{"campaign": f.campaign.RecordID}})
	save := func() {
		t.Helper()
		if err := a.pb.SaveNoValidate(r); err != nil {
			t.Fatal(err)
		}
	}
	save()
	check := func(id string, allowed bool) {
		t.Helper()
		if err := a.checkWorkflowSender("approvednode", id); (err == nil) != allowed {
			t.Fatalf("campaign %s, expected allowed=%t, got %v", id, allowed, err)
		}
	}
	check(f.campaign.RecordID, true)
	check("another", false)
	r.Set("edited_payload", map[string]any{"input": map[string]any{"campaign": "another"}})
	save()
	check(f.campaign.RecordID, false)
	check("another", true)
	r.Set("decided_by", f.noperm.Id)
	save()
	check("another", false)
}

func TestNonOpenerDraft(t *testing.T) {
	a, _, _ := boardsTestApp(t)
	setup := newSetupTestApp(t)
	a.log, a.i18n, a.cfg = setup.log, setup.i18n, &Config{FromEmail: "team@example.com"}
	a.importer = subimporter.New(subimporter.Options{}, nil, a.i18n)
	a.manager = manager.New(manager.Config{}, nil, a.i18n, a.log)
	if err := a.manager.AddMessenger(&resetMailCapture{}); err != nil {
		t.Fatal(err)
	}
	list, err := a.core.CreateList(models.List{Name: "Newsletter"})
	if err != nil {
		t.Fatal(err)
	}
	sub, _, err := a.core.InsertSubscriber(models.Subscriber{Email: "reader@example.com"}, []int{list.ID}, nil, true, false)
	if err != nil {
		t.Fatal(err)
	}
	source, err := a.core.CreateCampaign(models.Campaign{Name: "Original", Subject: "Original", Messenger: "email", Type: "regular"}, []int{list.ID}, nil)
	if err != nil {
		t.Fatal(err)
	}
	rec, err := a.pb.FindRecordById("campaigns", source.RecordID)
	if err != nil {
		t.Fatal(err)
	}
	rec.Set("status", "finished")
	if err := a.pb.Save(rec); err != nil {
		t.Fatal(err)
	}
	create := func() error {
		body := fmt.Sprintf(`{"name":"Follow","subject":"Hello","body":"Body","messenger":"email","non_opener_source":"%s","list_record_ids":["%s"]}`, source.RecordID, list.RecordID)
		e := &pbcore.RequestEvent{App: a.pb}
		e.Request = httptest.NewRequest("POST", "/", strings.NewReader(body))
		e.Request.Header.Set("Content-Type", "application/json")
		e.Response = httptest.NewRecorder()
		e.Set(auth.UserHTTPCtxKey, auth.User{PermissionsMap: map[string]struct{}{auth.PermCampaignsGetAll: {}, auth.PermListGetAll: {}, auth.PermCampaignsManageAll: {}}})
		return a.CreateCampaign(e)
	}
	if err := create(); !isHTTPStatus(err, 400) {
		t.Fatalf("tracking off: %v", err)
	}
	a.cfg.Privacy.IndividualTracking = true
	if err := create(); !isHTTPStatus(err, 400) {
		t.Fatalf("no history: %v", err)
	}
	col, err := a.pb.FindCollectionByNameOrId("campaign_send_ledger")
	if err != nil {
		t.Fatal(err)
	}
	sent := pbcore.NewRecord(col)
	sent.Set("campaign_id", source.RecordID)
	sent.Set("subscriber_id", sub.RecordID)
	sent.Set("status", "sent")
	if err := a.pb.Save(sent); err != nil {
		t.Fatal(err)
	}
	if err := create(); err != nil {
		t.Fatal(err)
	}
	draft, err := a.pb.FindFirstRecordByData("campaigns", "name", "Follow")
	if err != nil {
		t.Fatal(err)
	}
	got, err := a.core.GetCampaign(draft.Id, "", "")
	if err != nil || got.NonOpenerSource != source.RecordID || got.Status != "draft" || got.ToSend != 1 {
		t.Fatalf("source=%s status=%s estimate=%d err=%v", got.NonOpenerSource, got.Status, got.ToSend, err)
	}
	got.ActivityRules = models.ActivityRules{Days: 7, Extra: []models.ActivityCondition{{Source: source.RecordID, Activity: "clicked", Days: 3}}}
	updated, err := a.core.UpdateCampaign(got.RecordID, got, []int{list.ID}, nil)
	if err != nil || updated.ToSend != 0 || updated.ActivityRules.Days != 7 || len(updated.ActivityRules.Extra) != 1 {
		t.Fatalf("AND estimate=%d rules=%+v err=%v", updated.ToSend, updated.ActivityRules, err)
	}
	updated.ActivityRules.Any = true
	updated, err = a.core.UpdateCampaign(got.RecordID, updated, []int{list.ID}, nil)
	if err != nil || updated.ToSend != 1 || !updated.ActivityRules.Any {
		t.Fatalf("OR estimate=%d rules=%+v err=%v", updated.ToSend, updated.ActivityRules, err)
	}

}

func TestAutomaticFollowUpLifecycle(t *testing.T) {
	a, _, _ := boardsTestApp(t)
	list, err := a.core.CreateList(models.List{Name: "News"})
	if err != nil {
		t.Fatal(err)
	}
	sub, _, err := a.core.InsertSubscriber(models.Subscriber{Email: "news@example.org"}, []int{list.ID}, nil, true, false)
	if err != nil {
		t.Fatal(err)
	}
	original, err := a.core.CreateCampaign(models.Campaign{Name: "Announcement", Subject: "News", Body: "Hello", Type: "regular", Messenger: "email", ResendDays: 3, ResendSubject: "Reminder", Status: "running"}, []int{list.ID}, nil)
	if err != nil {
		t.Fatal(err)
	}
	col, err := a.pb.FindCollectionByNameOrId("campaign_send_ledger")
	if err != nil {
		t.Fatal(err)
	}
	sent := pbcore.NewRecord(col)
	sent.Set("campaign_id", original.RecordID)
	sent.Set("subscriber_id", sub.RecordID)
	sent.Set("status", "sent")
	if err := a.pb.Save(sent); err != nil {
		t.Fatal(err)
	}
	if err := a.core.FinishCampaign(original.ID); err != nil {
		t.Fatal(err)
	}
	if err := a.core.FinishCampaign(original.ID); err == nil {
		t.Fatal("double finish accepted")
	}
	ids, err := a.core.FollowUpIDs(original.RecordID)
	if err != nil || len(ids) != 2 || ids[0] != original.RecordID {
		t.Fatalf("linked ids %v: %v", ids, err)
	}
	child, err := a.core.GetCampaign(ids[1], "", "")
	if err != nil {
		t.Fatal(err)
	}
	if child.ResendDays != 0 || child.Subject != "Reminder" || child.Body != "Hello" || child.Status != "scheduled" || child.NonOpenerSource != original.RecordID || !child.SendAt.Valid || time.Until(child.SendAt.Time) < 71*time.Hour || time.Until(child.SendAt.Time) > 73*time.Hour {
		t.Fatalf("unexpected child: %s %s %v", child.Subject, child.Status, child.SendAt)
	}
	estimate := func(want int) {
		t.Helper()
		n, err := a.core.EstimateCampaignAudience(t.Context(), child, []string{list.RecordID, list.RecordID})
		if err != nil || n != want {
			t.Fatalf("count %d want %d, %v", n, want, err)
		}
	}
	estimate(1)
	for _, id := range ids {
		views, err := a.pb.FindCollectionByNameOrId("campaign_views")
		if err != nil {
			t.Fatal(err)
		}
		view := pbcore.NewRecord(views)
		view.Set("subscriber_id", sub.RecordID)
		view.Set("campaign_id", id)
		if err := a.pb.Save(view); err != nil {
			t.Fatal(err)
		}
	}
	estimate(0)
	report, err := a.core.FollowUpReport(ids)
	if err != nil || len(report.Rows) != 2 || report.Readers != 1 || report.Rows[1].Opens != 1 {
		t.Fatalf("report %+v err %v", report, err)
	}
}

func TestResendConfiguration(t *testing.T) {
	a := &App{cfg: &Config{}, manager: manager.New(manager.Config{}, nil, nil, nil)}
	a.cfg.Privacy.IndividualTracking = true
	original := models.Campaign{Type: "regular", Messenger: "email", ResendSubject: "Another look", ResendDays: 3}
	if err := a.validateNonOpenerSource(nil, "original", original); err != nil {
		t.Fatal(err)
	}
	for _, change := range []func(*models.Campaign){
		func(c *models.Campaign) { c.DeliveryRules.Gap = 169 },
		func(c *models.Campaign) { c.DeliveryRules.Gap = 96 },
		func(c *models.Campaign) { c.DeliveryRules.Mode = "unknown" },
		func(c *models.Campaign) { c.DeliveryRules.Steps = []models.FollowUpStep{{Days: 2, Subject: ""}} },
		func(c *models.Campaign) {
			c.DeliveryRules.Steps = []models.FollowUpStep{{Days: 2, Subject: "Two"}, {Days: 2, Subject: "Three"}, {Days: 2, Subject: "Four"}}
		},
		func(c *models.Campaign) { c.ResendDays = -1 },
		func(c *models.Campaign) { c.ResendDays = 31 },
		func(c *models.Campaign) { c.ResendSubject = " " },
		func(c *models.Campaign) { c.ResendSubject = "bad\r\nheader" },
		func(c *models.Campaign) { c.NonOpenerSource = "previous" },
		func(c *models.Campaign) { c.Messenger = "quo" },
		func(c *models.Campaign) { c.Type = "optin" },
	} {
		invalid := original
		change(&invalid)
		if err := a.validateNonOpenerSource(nil, "original", invalid); !isHTTPStatus(err, 400) {
			t.Fatalf("invalid config accepted: %v", err)
		}
	}
	a.cfg.Privacy.DisableTracking = true
	if err := a.validateNonOpenerSource(nil, "original", original); !isHTTPStatus(err, 400) {
		t.Fatalf("tracking disabled: %v", err)
	}
}

func TestCampaignAudiencePreviewPermissions(t *testing.T) {
	a, _, _ := boardsTestApp(t)
	list, err := a.core.CreateList(models.List{Name: "Members"})
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = a.core.InsertSubscriber(models.Subscriber{Name: "Dana", Email: "dana@example.org"}, []int{list.ID}, nil, true, false)
	if err != nil {
		t.Fatal(err)
	}
	user := auth.User{UserRoleID: 12, PermissionsMap: map[string]struct{}{auth.PermCampaignsManage: {}}, ListPermissionsMap: map[string]map[string]struct{}{list.RecordID: {auth.PermListGet: {}}}}
	request := func(extra string) (string, error) {
		body := fmt.Sprintf(`{"messenger":"email","type":"regular","list_record_ids":["%s"]%s}`, list.RecordID, extra)
		e := &pbcore.RequestEvent{App: a.pb}
		e.Request = httptest.NewRequest("POST", "/", strings.NewReader(body))
		e.Request.Header.Set("Content-Type", "application/json")
		recorder := httptest.NewRecorder()
		e.Response = recorder
		e.Set(auth.UserHTTPCtxKey, user)
		err := a.EstimateCampaignAudience(e)
		return recorder.Body.String(), err
	}
	if body, err := request(""); err != nil || !strings.Contains(body, `"count":1`) || strings.Contains(body, "dana") {
		t.Fatalf("count %s: %v", body, err)
	}
	const preview = `,"preview":{"page":1,"search":"DANA"}`
	if _, err := request(preview); !isHTTPStatus(err, 403) {
		t.Fatalf("missing permission: %v", err)
	}
	user.PermissionsMap[auth.PermSubscribersGet] = struct{}{}
	if body, err := request(preview); err != nil || !strings.Contains(body, "dana@example.org") || strings.Contains(body, "attribs") {
		t.Fatalf("preview %s: %v", body, err)
	}
	user.ListPermissionsMap = nil
	if body, err := request(preview); err != nil || strings.Contains(body, "dana@example.org") {
		t.Fatalf("restricted list %s: %v", body, err)
	}
}
