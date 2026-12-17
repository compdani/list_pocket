package main

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	pbcore "ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/compdani/list_pocket/internal/auth"
	"github.com/compdani/list_pocket/models"
)

func TestPrivateAudienceSegments(t *testing.T) {
	a, _, _ := boardsTestApp(t)
	col, err := a.pb.FindCollectionByNameOrId("users")
	if err != nil {
		t.Fatal(err)
	}
	owner := pbcore.NewRecord(col)
	owner.SetEmail("segments@example.com")
	owner.SetPassword("test-password")
	if err := a.pb.Save(owner); err != nil {
		t.Fatal(err)
	}
	list, err := a.core.CreateList(models.List{Name: "News"})
	if err != nil {
		t.Fatal(err)
	}
	user := auth.User{Base: auth.Base{RecordID: owner.Id}, UserRoleID: 12, PermissionsMap: map[string]struct{}{auth.PermListGetAll: {}}}
	request := func(method, id, body string) (string, error) {
		e := &pbcore.RequestEvent{App: a.pb}
		e.Request = httptest.NewRequest(method, "/", strings.NewReader(body))
		e.Request.SetPathValue("id", id)
		e.Request.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		e.Response = rec
		e.Set(auth.UserHTTPCtxKey, user)
		err := a.AudienceSegments(e)
		return rec.Body.String(), err
	}
	if body, err := request("POST", "", `{"name":"Tag only","rules":{"include_tags":["VIP"]}}`); err != nil || !strings.Contains(body, list.RecordID) {
		t.Fatalf("tag-only segment %s %v", body, err)
	}
	payload := fmt.Sprintf(`{"name":"Fans","rules":{"list_record_ids":["%s"],"include_tags":["vip"]}}`, list.RecordID)
	if _, err := request("POST", "", payload); err != nil {
		t.Fatal(err)
	}
	if _, err := request("POST", "", payload); !isHTTPStatus(err, 400) {
		t.Fatalf("duplicate: %v", err)
	}
	item, err := a.pb.FindFirstRecordByData("audience_segments", "name", "Fans")
	if err != nil {
		t.Fatal(err)
	}
	if body, err := request("GET", "", ""); err != nil || !strings.Contains(body, "vip") || !strings.Contains(body, list.RecordID) {
		t.Fatalf("saved rules %s %v", body, err)
	}
	if _, err := request("PUT", item.Id, strings.Replace(payload, "Fans", "Readers", 1)); err != nil {
		t.Fatal(err)
	}
	if body, err := request("GET", "", ""); err != nil || !strings.Contains(body, "Readers") {
		t.Fatalf("update %s %v", body, err)
	}
	user.RecordID = "different"
	if _, err := request("PUT", item.Id, payload); !isHTTPStatus(err, 404) {
		t.Fatalf("other account edit: %v", err)
	}
	if body, err := request("GET", "", ""); err != nil || strings.Contains(body, "Readers") {
		t.Fatalf("private rules %s %v", body, err)
	}
	if _, err := request("DELETE", item.Id, ""); !isHTTPStatus(err, 404) {
		t.Fatalf("other user deleted segment: %v", err)
	}
	user.RecordID = owner.Id
	if _, err := request("DELETE", item.Id, ""); err != nil {
		t.Fatal(err)
	}
	user.PermissionsMap = nil
	if _, err := request("POST", "", payload); !isHTTPStatus(err, 400) {
		t.Fatalf("restricted list: %v", err)
	}
}
