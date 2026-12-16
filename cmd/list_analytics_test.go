package main

import (
	"encoding/json"
	"net/http/httptest"
	"testing"

	pbcore "ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/compdani/list_pocket/internal/auth"
	"github.com/compdani/list_pocket/internal/core"
	"github.com/compdani/list_pocket/internal/paginator"
	"github.com/compdani/list_pocket/models"
)

func TestListAnalytics(t *testing.T) {
	a, _, _ := boardsTestApp(t)
	a.pg = paginator.New(paginator.Opt{DefaultPerPage: 20, MaxPerPage: 50, NumPageNums: 10, AllowAll: true})
	list, err := a.core.CreateList(models.List{Name: "News"})
	if err != nil {
		t.Fatal(err)
	}
	other, err := a.core.CreateList(models.List{Name: "Other"})
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = a.core.InsertSubscriber(models.Subscriber{Email: "list-analytics@example.com"}, []int{list.ID, other.ID}, nil, true, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range []models.List{list, other} {
		if _, err := a.core.CreateCampaign(models.Campaign{Name: l.Name, Subject: "News"}, []int{l.ID}, nil); err != nil {
			t.Fatal(err)
		}
	}
	for _, sql := range []string{
		`UPDATE subscriber_lists SET created='2026-03-31 00:00:00.000Z',updated='2026-04-02 23:59:59.999Z',status='unsubscribed'`,
		`INSERT INTO campaign_views (campaign_id,subscriber_id,is_suspected_privacy_open,created)
 SELECT campaigns.id,subscribers.id,privacy,'2026-04-01 12:00:00.000Z' FROM campaigns,subscribers,(SELECT 0 privacy UNION ALL SELECT 1) WHERE subscribers.email='list-analytics@example.com'`,
	} {
		if _, err := a.pb.DB().NewQuery(sql).Execute(); err != nil {
			t.Fatal(err)
		}
	}
	user := auth.User{UserRoleID: 12, PermissionsMap: map[string]struct{}{}, GetListIDs: []string{list.RecordID}, ListPermissionsMap: map[string]map[string]struct{}{list.RecordID: {auth.PermListGet: {}}}}
	get := func(id, q string) (core.ListAnalytics, error) {
		re := &pbcore.RequestEvent{App: a.pb}
		re.Request = httptest.NewRequest("GET", "/?"+q, nil)
		re.Request.SetPathValue("id", id)
		w := httptest.NewRecorder()
		re.Response = w
		re.Set(auth.UserHTTPCtxKey, user)
		var body struct{ Data core.ListAnalytics }
		if err := a.GetListAnalytics(re); err != nil {
			return body.Data, err
		}
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		return body.Data, nil
	}
	const dates = "from=2026-03-31&to=2026-04-02"
	if _, err := get(other.RecordID, dates); err == nil {
		t.Fatal("unpermitted list")
	}
	for _, q := range []string{"interval=bad", "from=bogus", "from=2026-02-01&to=2026-01-01", "from=2020-01-01&to=2026-01-01"} {
		if _, err := get(list.RecordID, q); !isHTTPStatus(err, 400) {
			t.Fatalf("%s: %v", q, err)
		}
	}
	data, err := get(list.RecordID, dates)
	if err != nil || len(data.Activity) != 3 || data.Campaigns != nil || data.Activity[0].Views != nil || data.Activity[0].Subscriptions != 1 || data.Activity[1].Subscriptions != 0 || data.Activity[2].Unsubscribes != 1 {
		t.Fatalf("%+v %v", data, err)
	}
	user.PermissionsMap[auth.PermCampaignsGet] = struct{}{}
	data, err = get(list.RecordID, dates+"&interval=week")
	if err != nil || len(data.Activity) != 1 || data.Activity[0].Views != nil || data.Campaigns == nil || data.Campaigns.Total != 1 || data.Campaigns.Results[0].Name != "News" {
		t.Fatalf("%+v %v", data, err)
	}
	user.PermissionsMap[auth.PermCampaignsGetAnalytics] = struct{}{}
	data, err = get(list.RecordID, dates+"&interval=month&page=2&per_page=1")
	if err != nil || len(data.Activity) != 2 || data.Activity[1].Views == nil || *data.Activity[1].Views != 1 || len(data.Campaigns.Results) != 0 {
		t.Fatalf("%+v %v", data, err)
	}
}
