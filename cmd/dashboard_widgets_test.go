package main

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"testing"

	"ganigeorgiev.com/pocketbase/dbx"
	pbcore "ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/compdani/list_pocket/internal/auth"
	"github.com/compdani/list_pocket/internal/core"
	"github.com/compdani/list_pocket/models"
)

func TestDashboardWidgets(t *testing.T) {
	a, _, _ := boardsTestApp(t)
	list, err := a.core.CreateList(models.List{Name: "Visible"})
	if err != nil {
		t.Fatal(err)
	}
	outside, err := a.core.CreateList(models.List{Name: "Outside"})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 8; i++ {
		target := list.ID
		if i == 7 {
			target = outside.ID
		}
		if _, err := a.core.CreateCampaign(models.Campaign{Name: fmt.Sprintf("Campaign %d", i), Subject: "News"}, []int{target}, nil); err != nil {
			t.Fatal(err)
		}
	}
	type widgets struct {
		Campaigns []core.DashboardCampaign
		System    *dashboardSystem
	}
	user := auth.User{UserRoleID: 42, PermissionsMap: map[string]struct{}{}}
	read := func() widgets {
		t.Helper()
		w := httptest.NewRecorder()
		re := &pbcore.RequestEvent{App: a.pb}
		re.Request = httptest.NewRequest("GET", "/", nil)
		re.Response = w
		re.Set(auth.UserHTTPCtxKey, user)
		if err := a.GetDashboardWidgets(re); err != nil {
			t.Fatal(err)
		}
		var body struct{ Data widgets }
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		return body.Data
	}
	if v := read(); v.Campaigns != nil || v.System != nil {
		t.Fatal(v)
	}
	user.PermissionsMap[auth.PermCampaignsGet] = struct{}{}
	if v := read(); v.Campaigns == nil || len(v.Campaigns) > 0 {
		t.Fatal(v)
	}
	if _, total, err := a.core.QueryCampaigns("", nil, nil, "created_at", "desc", false, nil, 0, 10); err != nil || total != 0 {
		t.Fatalf("empty scope: %d %v", total, err)
	}
	user.GetListIDs = []string{list.RecordID}
	if v := read(); len(v.Campaigns) != 6 || v.Campaigns[0].Name != "Campaign 6" || v.System != nil {
		t.Fatal(v)
	}
	user.PermissionsMap[auth.PermCampaignsGetAll] = struct{}{}
	user.PermissionsMap[auth.PermSettingsGet] = struct{}{}
	if v := read(); len(v.Campaigns) != 6 || v.Campaigns[0].Name != "Campaign 7" || v.System == nil || v.System.CPUs < 1 || v.System.Heap == 0 {
		t.Fatal(v)
	}

	// Between batches a campaign is stored as scheduled; the row carries
	// enough to show it as sending.
	newest := v0(t, read().Campaigns)
	for _, attribs := range []string{`{"batching":{"enabled":true}}`, `{"batching":{"enabled":"true"}}`} {
		if _, err := a.pb.DB().NewQuery(`UPDATE campaigns SET status='scheduled', sent=3000, to_send=5996, attribs={:attribs} WHERE id={:id}`).
			Bind(dbx.Params{"attribs": attribs, "id": newest.ID}).Execute(); err != nil {
			t.Fatal(err)
		}
		if got := read().Campaigns[0]; got.ID != newest.ID || got.Status != "scheduled" || got.Sent != 3000 || got.ToSend != 5996 || !got.Batching {
			t.Fatalf("%s: %+v", attribs, got)
		}
	}
	if _, err := a.pb.DB().NewQuery(`UPDATE campaigns SET attribs='{}' WHERE id={:id}`).Bind(dbx.Params{"id": newest.ID}).Execute(); err != nil {
		t.Fatal(err)
	}
	if got := read().Campaigns[0]; got.Batching {
		t.Fatalf("no batching attribs: %+v", got)
	}
}

func v0(t *testing.T, rows []core.DashboardCampaign) core.DashboardCampaign {
	t.Helper()
	if len(rows) == 0 {
		t.Fatal("no dashboard campaigns")
	}
	return rows[0]
}

func TestDashboardHostMetrics(t *testing.T) {
	var s dashboardSystem
	s.readHost("MemTotal: 2048 kB\nMemAvailable: 512 kB", "1.00 0.20 0.05 1/103 214")
	if s.MemoryUsed != 1536*1024 || s.MemoryTotal != 2048*1024 || len(s.Load) != 3 || s.Load[1] != 0.2 {
		t.Fatal(s)
	}
	var missing dashboardSystem
	missing.readHost("MemTotal: 100 kB", "0.2 bad 0.1")
	if missing.MemoryTotal != 0 || missing.Load != nil {
		t.Fatal(missing)
	}
}
