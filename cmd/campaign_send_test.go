package main

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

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
