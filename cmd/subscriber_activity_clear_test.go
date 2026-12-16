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

func TestClearSubscriberActivity(t *testing.T) {
	a, _, _ := boardsTestApp(t)
	l, err := a.core.CreateList(models.List{Name: "Activity"})
	if err != nil {
		t.Fatal(err)
	}
	sub, _, err := a.core.InsertSubscriber(models.Subscriber{Email: "activity-a@example.com"}, []int{l.ID}, nil, true, false)
	if err != nil {
		t.Fatal(err)
	}
	other, _, err := a.core.InsertSubscriber(models.Subscriber{Email: "activity-b@example.com"}, nil, nil, true, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.core.CreateCampaign(models.Campaign{Name: "Activity", Subject: "Hello"}, []int{l.ID}, nil); err != nil {
		t.Fatal(err)
	}
	db := a.pb.DB()
	for _, q := range []string{
		`INSERT INTO links (id,url) VALUES ('activitylink','https://example.com')`,
		`INSERT INTO campaign_views (campaign_id,subscriber_id) SELECT c.id,s.id FROM campaigns c,subscribers s WHERE c.name='Activity' AND s.email LIKE 'activity-%'`,
		`INSERT INTO link_clicks (campaign_id,subscriber_id,link_id) SELECT c.id,s.id,'activitylink' FROM campaigns c,subscribers s WHERE c.name='Activity' AND s.email LIKE 'activity-%'`,
	} {
		if _, err := db.NewQuery(q).Execute(); err != nil {
			t.Fatal(err)
		}
	}
	user := auth.User{UserRoleID: 8, PermissionsMap: map[string]struct{}{auth.PermSubscribersManage: {}}, GetListIDs: []string{l.RecordID}, ListPermissionsMap: map[string]map[string]struct{}{l.RecordID: {auth.PermListGet: {}}}}
	clear := func(kind, id, body string) error {
		re := &pbcore.RequestEvent{App: a.pb}
		method := "POST"
		if id != "" {
			method = "DELETE"
		}
		re.Request = httptest.NewRequest(method, "/", strings.NewReader(body))
		re.Request.Header.Set("Content-Type", "application/json")
		re.Request.SetPathValue("id", id)
		re.Request.SetPathValue("kind", kind)
		re.Response = httptest.NewRecorder()
		re.Set(auth.UserHTTPCtxKey, user)
		return a.ClearSubscriberActivity(re)
	}
	check := func(views, clicks int) {
		t.Helper()
		for table, want := range map[string]int{"campaign_views": views, "link_clicks": clicks} {
			var got int
			if err := db.NewQuery("SELECT count(*) FROM " + table + " JOIN subscribers s ON subscriber_id=s.id WHERE s.email LIKE 'activity-%'").Row(&got); err != nil || got != want {
				t.Fatalf("%s got %d want %d: %v", table, got, want, err)
			}
		}
	}
	check(2, 2)
	for _, body := range []string{`{"expected":2}`, `{"expected":1,"query":"TRUE"}`, `{"expected":2,"all":true}`, `{"expected":1,"list_record_ids":["missing"]}`, fmt.Sprintf(`{"expected":2,"subscriber_record_ids":[%q,%q]}`, sub.RecordID, other.RecordID)} {
		if err := clear("views", "", body); err == nil {
			t.Fatal(body)
		}
	}
	if clear("other", sub.RecordID, "") == nil || clear("views", other.RecordID, "") == nil {
		t.Fatal("invalid target")
	}
	check(2, 2)
	if err := clear("views", sub.RecordID, ""); err != nil {
		t.Fatal(err)
	}
	check(1, 2)
	if err := clear("clicks", "", fmt.Sprintf(`{"expected":1,"list_record_ids":[%q],"subscription_status":"confirmed","search":"activity-"}`, l.RecordID)); err != nil {
		t.Fatal(err)
	}
	check(1, 1)
	user.UserRoleID = auth.SuperAdminRoleID
	if err := clear("views", "", fmt.Sprintf(`{"expected":1,"subscriber_record_ids":[%q]}`, other.RecordID)); err != nil {
		t.Fatal(err)
	}
	check(0, 1)
}
