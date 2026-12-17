package main

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	pbcore "ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/compdani/list_pocket/internal/auth"
	"github.com/compdani/list_pocket/models"
	null "gopkg.in/volatiletech/null.v6"
)

func TestCampaignApprovals(t *testing.T) {
	a, _, _ := boardsTestApp(t)
	a.i18n = newSetupTestApp(t).i18n
	col, err := a.pb.FindCollectionByNameOrId("users")
	if err != nil {
		t.Fatal(err)
	}
	owner := pbcore.NewRecord(col)
	owner.SetEmail("library@example.com")
	owner.SetPassword("test-password")
	if err := a.pb.Save(owner); err != nil {
		t.Fatal(err)
	}
	list, err := a.core.CreateList(models.List{Name: "News"})
	if err != nil {
		t.Fatal(err)
	}
	user := auth.User{Base: auth.Base{RecordID: owner.Id}, UserRoleID: 12, PermissionsMap: map[string]struct{}{auth.PermCampaignsManageAll: {}, auth.PermCampaignsSend: {}}}
	request := func(handler func(*pbcore.RequestEvent) error, method, id, body string) (string, error) {
		e := &pbcore.RequestEvent{App: a.pb}
		e.Request = httptest.NewRequest(method, "/", strings.NewReader(body))
		e.Request.SetPathValue("id", id)
		e.Request.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		e.Response = rec
		e.Set(auth.UserHTTPCtxKey, user)
		err := handler(e)
		return rec.Body.String(), err
	}
	ids := []int{list.ID}
	c, err := a.core.CreateCampaign(models.Campaign{Name: "Newsletter", Subject: "First", Body: "Original", Messenger: "email", Type: "regular", ContentType: "html", Status: "draft"}, ids, nil)
	if err != nil {
		t.Fatal(err)
	}
	id := c.RecordID
	action := func(kind string, revision int, status int) {
		t.Helper()
		payload := fmt.Sprintf(`{"action":"%s","updated":"%s","revision":%d,"comment":"Review this","required":true}`, kind, c.UpdatedAt.Time.Format(time.RFC3339Nano), revision)
		b, err := request(a.CampaignReview, "POST", id, payload)
		if status == 200 {
			if err != nil || !strings.Contains(b, "Review this") {
				t.Fatalf("%s %v %s", kind, err, b)
			}
		} else if !isHTTPStatus(err, status) {
			t.Fatalf("%s expected %d got %v", kind, status, err)
		}
	}
	action("request", 0, 200)
	action("approve", 1, 403)
	if _, err = a.core.UpdateCampaignStatus(id, "running"); err == nil {
		t.Fatal("sent without review")
	}
	user.RecordID = "reviewer"
	action("approve", 0, 400)
	action("changes", 1, 200)
	user.RecordID = owner.Id
	action("request", 2, 200)
	user.RecordID = "reviewer"
	action("approve", 3, 200)
	action("comment", 4, 200)
	c, err = a.core.GetCampaign(id, "", "")
	if err != nil || c.ReviewState != "approved" || !c.ApprovalRequired {
		t.Fatalf("approval %s %v", c.ReviewState, err)
	}
	c.SendAt = null.TimeFrom(time.Now().UTC().Add(48 * time.Hour))
	c.Subject = "Edited"
	c, err = a.core.UpdateCampaign(id, c, ids, nil)
	if err != nil || c.ReviewState != "revised" {
		t.Fatalf("edit %s %v", c.ReviewState, err)
	}
	if _, err = a.core.UpdateCampaignStatus(id, "running"); err == nil {
		t.Fatal("sent revised draft")
	}
	user.RecordID = owner.Id
	if _, err = a.core.UpdateCampaignStatus(id, "scheduled"); err == nil {
		t.Fatal("scheduled revised draft")
	}
	action("request", 5, 200)
	user.RecordID = "reviewer"
	delete(user.PermissionsMap, auth.PermCampaignsSend)
	action("approve", 6, 403)
	user.PermissionsMap[auth.PermCampaignsSend] = struct{}{}
	action("approve", 6, 200)
	if _, err = a.core.UpdateCampaignStatus(id, "scheduled"); err != nil {
		t.Fatal(err)
	}
	c, err = a.core.GetCampaign(id, "", "")
	if err != nil {
		t.Fatal(err)
	}
	c.Subject = "After approval"
	if _, err = a.core.UpdateCampaign(id, c, ids, nil); !isHTTPStatus(err, 400) {
		t.Fatalf("scheduled edit: %v", err)
	}
	var revision string
	if err := a.pb.DB().NewQuery("SELECT updated || '|' || send_at FROM campaigns WHERE id={:id}").Bind(dbx.Params{"id": id}).Row(&revision); err != nil {
		t.Fatal(err)
	}
	if err := a.core.MoveCampaign(id, revision, time.Now().Add(72*time.Hour)); !isHTTPStatus(err, 400) {
		t.Fatalf("calendar move: %v", err)
	}
	if _, err = a.core.UpdateCampaignStatus(id, "draft"); err != nil {
		t.Fatal(err)
	}
	if _, err = a.core.UpdateCampaignStatus(id, "running"); err != nil {
		t.Fatal(err)
	}
}
