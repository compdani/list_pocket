package main

import (
	"net/http/httptest"
	"strings"
	"testing"

	pbcore "ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/compdani/list_pocket/internal/auth"
	"github.com/compdani/list_pocket/internal/manager"
	"github.com/compdani/list_pocket/internal/pbdb"
	"github.com/compdani/list_pocket/models"
)

func TestCampaignInsights(t *testing.T) {
	a, _, _ := boardsTestApp(t)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	db, err := pbdb.NewFromPocketBase(a.pb)
	check(err)
	exec := func(q string, args ...any) { t.Helper(); _, err := db.Exec(q, args...); check(err) }
	list, err := a.core.CreateList(models.List{Name: "News"})
	check(err)
	create := func(name string) string {
		c, err := a.core.CreateCampaign(models.Campaign{Subject: "News", Body: `<a href="https://example.org/news@TrackLink">Read</a>`, Name: name, ContentType: "visual", Messenger: "email", Type: "regular", Status: "finished"}, []int{list.ID}, nil)
		check(err)
		return c.RecordID
	}
	prior, id, follow := create("Previous"), create("Now"), create("Later")
	exec("UPDATE campaigns SET sent=10,started_at='2026-01-04 13:00:00.000Z'")
	exec("UPDATE campaigns SET created='2026-01-01 10:00:00.000Z' WHERE id=?", prior)
	exec("UPDATE campaigns SET non_opener_source=? WHERE id=?", id, follow)
	exec("INSERT INTO links(id,url,uuid) VALUES('link','https://example.org/news','news')")
	for _, cid := range []string{id, follow} {
		for range 2 {
			exec("INSERT INTO link_clicks(id,campaign_id,subscriber_id,link_id) VALUES(hex(randomblob(8)),?,'reader','link')", cid)
			exec("INSERT INTO campaign_views(id,campaign_id,subscriber_id,is_suspected_privacy_open) VALUES(hex(randomblob(8)),?,'reader',0)", cid)
		}
		exec("INSERT INTO campaign_views(id,campaign_id,subscriber_id,is_suspected_privacy_open) VALUES(hex(randomblob(8)),?,'private',1)", cid)
	}
	exec("INSERT INTO link_clicks(id,campaign_id,subscriber_id,link_id) VALUES(hex(randomblob(8)),?,'new','link')", follow)
	report, err := a.core.FollowUpReport([]string{id, follow})
	check(err)
	if report.Readers != 1 || report.Clickers != 2 || report.Rows[1].NewOpens != 0 || report.Rows[1].NewClicks != 1 {
		t.Fatalf("report %+v", report)
	}
	rows, err := a.core.CampaignPerformance(t.Context(), id, false, []string{list.RecordID})
	check(err)
	if len(rows) != 2 {
		t.Fatalf("cohort %+v", rows)
	}
	for _, row := range rows {
		if row.Started != "2026-01-04T13:00:00Z" || row.Selected && (row.Opens != 1 || row.Clicks != 1) {
			t.Fatalf("metrics %+v", row)
		}
	}
	rows, err = a.core.CampaignPerformance(t.Context(), id, false, []string{"other"})
	check(err)
	if len(rows) != 1 || !rows[0].Selected {
		t.Fatal("unpermitted list included")
	}
	a.cfg = &Config{}
	a.cfg.Privacy.IndividualTracking = true
	a.manager = manager.New(manager.Config{}, nil, nil, nil)
	e := &pbcore.RequestEvent{App: a.pb}
	e.Request = httptest.NewRequest("GET", "/?heatmap=true", nil)
	e.Request.SetPathValue("id", id)
	e.Set(auth.UserHTTPCtxKey, auth.User{UserRoleID: 12, PermissionsMap: map[string]struct{}{auth.PermCampaignsGetAll: {}}})
	recorder := httptest.NewRecorder()
	e.Response = recorder
	check(a.CampaignInsights(e))
	result := recorder.Body.String()
	if !strings.Contains(result, `"counts":[2]`) || !strings.Contains(result, "heatmap.invalid/0") {
		t.Fatal(result)
	}
}
