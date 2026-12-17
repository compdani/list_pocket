package main

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	pbcore "ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/compdani/list_pocket/internal/auth"
	"github.com/compdani/list_pocket/internal/core"
	"github.com/compdani/list_pocket/models"
)

func TestCampaignLibrary(t *testing.T) {
	a, _, _ := boardsTestApp(t)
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
	user := auth.User{Base: auth.Base{RecordID: owner.Id}, UserRoleID: 12, PermissionsMap: map[string]struct{}{auth.PermCampaignsManageAll: {}}}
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
	must := func(h func(*pbcore.RequestEvent) error, m, key, payload, want string) {
		t.Helper()
		b, err := request(h, m, key, payload)
		if err != nil || !strings.Contains(b, want) {
			t.Fatalf("%s %s: %s %v", m, key, b, err)
		}
	}
	must(a.CampaignOrganization, "PUT", id, `{"folder":"News","note":"Team only"}`, "true")
	must(a.CampaignOrganization, "PUT", id, `{"favorite":true}`, "true")
	must(a.CampaignLibrary, "GET", "", "", "News")
	must(a.CampaignOrganization, "GET", id, "", "Team only")
	if _, err := request(a.CampaignOrganization, "PUT", id, `{"note":"stale"}`); !isHTTPStatus(err, 400) {
		t.Fatal(err)
	}
	filter := core.CampaignLibraryFilter{Owner: owner.Id, Folder: "News", Favorites: true}
	_, total, err := a.core.QueryCampaigns("", nil, nil, "name", "asc", true, nil, 0, 10, filter)
	if err != nil || total != 1 {
		t.Fatalf("filtered %d %v", total, err)
	}
	must(a.CampaignPresets, "POST", "", fmt.Sprintf(`{"name":"Intro","campaign_id":"%s"}`, id), "true")
	must(a.CampaignPresets, "GET", "1", "", "Original")
	user.RecordID = "another"
	if _, err := request(a.CampaignPresets, "GET", "1", ""); !isHTTPStatus(err, 404) {
		t.Fatal(err)
	}
	if b, err := request(a.CampaignLibrary, "GET", "", ""); err != nil || strings.Contains(b, "News") || strings.Contains(b, "Intro") {
		t.Fatalf("private %s %v", b, err)
	}
	user.RecordID = owner.Id
	for i := 0; i < 22; i++ {
		c.Subject = fmt.Sprintf("Change %d", i)
		c, err = a.core.UpdateCampaign(id, c, ids, nil)
		if err != nil {
			t.Fatal(err)
		}
	}
	c.Name = "Renamed"
	if _, err = a.core.UpdateCampaign(id, c, ids, nil); err != nil {
		t.Fatal(err)
	}
	b, err := request(a.CampaignOrganization, "GET", id, "")
	if err != nil || strings.Count(b, "captured") != 20 || strings.Contains(b, "Change 21") || !strings.Contains(b, "Change 20") {
		t.Fatalf("history %s %v", b, err)
	}
	if err := a.core.DeleteCampaign(id); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"campaign_organizers", "campaign_versions", "campaign_notes"} {
		var n int
		if err := a.pb.DB().NewQuery("SELECT count(*) FROM " + table).Row(&n); err != nil || n != 0 {
			t.Fatalf("%s leftovers %d %v", table, n, err)
		}
	}
	must(a.CampaignPresets, "GET", "1", "", "Original")
	must(a.CampaignPresets, "DELETE", "1", "", "true")
}
