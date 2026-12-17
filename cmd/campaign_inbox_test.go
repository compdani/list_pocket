package main

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	pbcore "ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/compdani/list_pocket/internal/auth"
	"github.com/compdani/list_pocket/internal/pbdb"
	"github.com/compdani/list_pocket/models"
	null "gopkg.in/volatiletech/null.v6"
)

func TestCampaignInbox(t *testing.T) {
	a, _, _ := boardsTestApp(t)
	a.i18n = newSetupTestApp(t).i18n
	col, err := a.pb.FindCollectionByNameOrId("users")
	if err != nil {
		t.Fatal(err)
	}
	owner := pbcore.NewRecord(col)
	owner.SetEmail("inbox@example.com")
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
		if method == "GET" && id == "count" {
			e.Request.URL.RawQuery = "count=true"
		}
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
	check := func(want string, visible bool) {
		t.Helper()
		b, err := request(a.CampaignInbox, "GET", "", "")
		if err != nil || strings.Contains(b, want) != visible {
			t.Fatalf("want %s visible %v got %s %v", want, visible, b, err)
		}
	}
	post := func(action string, revision int) {
		t.Helper()
		_, err := request(a.CampaignReview, "POST", id, fmt.Sprintf(`{"updated":"%s","action":"%s","revision":%d}`, c.UpdatedAt.Time.Format(time.RFC3339Nano), action, revision))
		if err != nil {
			t.Fatal(err)
		}
	}
	post("request", 0)
	check("pending", false)
	user.RecordID = "teammate"
	check("pending", true)
	delete(user.PermissionsMap, auth.PermCampaignsSend)
	check("pending", false)
	user.PermissionsMap[auth.PermCampaignsSend] = struct{}{}
	post("approve", 1)
	check("approved", false)
	user.RecordID = owner.Id
	check("approved", true)
	mark := func(seen bool) error {
		_, err := request(a.CampaignInbox, "PUT", "", fmt.Sprintf(`{"id":"%s","token":"review:2","seen":%t}`, id, seen))
		return err
	}
	if err := mark(true); err != nil {
		t.Fatal(err)
	}
	check(`"seen":true`, true)
	if b, err := request(a.CampaignInbox, "GET", "count", ""); err != nil || !strings.Contains(b, `"unread":0`) {
		t.Fatalf("read count %s %v", b, err)
	}
	if err := mark(false); err != nil {
		t.Fatal(err)
	}
	check(`"seen":false`, true)
	if err := mark(true); err != nil {
		t.Fatal(err)
	}
	c.Subject = "Revised"
	if _, err := a.core.UpdateCampaign(id, c, ids, nil); err != nil {
		t.Fatal(err)
	}
	check("revised", true)
	check(`"seen":false`, true)
	if err := mark(true); !isHTTPStatus(err, 404) {
		t.Fatal(err)
	}
	for _, h := range []int{2, 48} {
		_, err = a.core.CreateCampaign(models.Campaign{Name: fmt.Sprintf("Due in %dh", h), Subject: "Soon", Body: "Hi", Messenger: "email", Type: "regular", ContentType: "html", Status: "scheduled", SendAt: null.TimeFrom(time.Now().In(time.FixedZone("CST", -6*3600)).Add(time.Duration(h) * time.Hour))}, ids, nil)
		if err != nil {
			t.Fatal(err)
		}
	}
	check("Due in 2h", true)
	check("Due in 48h", false)
	other, err := a.core.CreateList(models.List{Name: "Restricted"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.core.CreateCampaign(models.Campaign{Name: "Mixed audience", Subject: "Soon", Body: "Hi", Messenger: "email", Type: "regular", ContentType: "html", Status: "scheduled", SendAt: null.TimeFrom(time.Now().UTC().Add(time.Hour))}, []int{list.ID, other.ID}, nil); err != nil {
		t.Fatal(err)
	}
	check("Mixed audience", true)
	delete(user.PermissionsMap, auth.PermCampaignsManageAll)
	user.PermissionsMap[auth.PermCampaignsManage] = struct{}{}
	check("Due in 2h", false)
	user.GetListIDs = []string{list.RecordID}
	check("Due in 2h", true)
	check("Mixed audience", false)
	s := store{db: pbdb.MustNewFromPocketBase(a.pb), core: a.core}
	status := func(value string) {
		t.Helper()
		if _, err := a.core.UpdateCampaignStatus(id, value); err != nil {
			t.Fatal(err)
		}
	}
	status("running")
	status("paused")
	check("failure", false)
	status("running")
	if err := s.UpdateCampaignStatus(c.ID, "paused"); err != nil {
		t.Fatal(err)
	}
	check("failure", true)
	if _, err := request(a.CampaignInbox, "PUT", "", fmt.Sprintf(`{"id":"%s","token":"failure:1","seen":true}`, id)); err != nil {
		t.Fatal(err)
	}
	check(`"seen":true`, true)
	user.RecordID = "teammate"
	check("failure", true)
	check(`"seen":true`, false)
	if b, err := request(a.CampaignInbox, "GET", "count", ""); err != nil || !strings.Contains(b, `"unread":2`) {
		t.Fatalf("unread count %s %v", b, err)
	}
	status("running")
	status("paused")
	check("failure", false)
}
