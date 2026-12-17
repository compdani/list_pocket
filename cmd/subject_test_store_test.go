package main

import (
	"fmt"
	pbcore "ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/compdani/list_pocket/internal/auth"
	"github.com/compdani/list_pocket/internal/manager"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/compdani/list_pocket/internal/pbdb"
	"github.com/compdani/list_pocket/models"
)

func TestSubjectTestLifecycle(t *testing.T) {
	a, _, _ := boardsTestApp(t)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	db, err := pbdb.NewFromPocketBase(a.pb)
	check(err)
	s := store{db: db, core: a.core}
	list, err := a.core.CreateList(models.List{Name: "Sample"})
	check(err)
	for i := 0; i < 20; i++ {
		_, _, err := a.core.InsertSubscriber(models.Subscriber{Email: fmt.Sprintf("reader%d@example.org", i)}, []int{list.ID}, nil, true, false)
		check(err)
	}
	c, err := a.core.CreateCampaign(models.Campaign{Name: "Experiment", Subject: "First", SubjectB: "Second", Body: "Hello", Type: "regular", Messenger: "email", Status: "running"}, []int{list.ID}, nil)
	check(err)
	if c.SubjectB != "Second" {
		t.Fatalf("missing B %q", c.SubjectB)
	}
	check(s.PrepareCampaign(&c))
	check(s.PrepareCampaign(&c))
	sample, more, err := s.NextSubscribers(c.ID, 30)
	check(err)
	if len(sample) != 4 || more {
		t.Fatalf("sample %d, more %v, total %d", len(sample), more, c.ToSend)
	}
	exec := func(q string, args ...any) { t.Helper(); _, err := db.Exec(q, args...); check(err) }
	for _, sub := range sample {
		exec("UPDATE campaign_send_ledger SET status='sent' WHERE campaign_id=? AND subscriber_id=?", c.RecordID, sub.RecordID)
		for range 2 {
			exec(`INSERT INTO campaign_views (id,campaign_id,subscriber_id,is_suspected_privacy_open,created) VALUES(substr(hex(randomblob(8)),1,15),?,?,?,datetime('now','-1 hour'))`, c.RecordID, sub.RecordID, sub.SubjectVariant == "A")
		}
	}
	check(s.ScheduleCampaignBatch(c.ID, time.Now().Add(24*time.Hour)))
	if _, err := a.core.UpdateCampaignStatus(c.RecordID, "draft"); err == nil {
		t.Fatal("active test returned to draft")
	}
	_, err = a.core.UpdateCampaignStatus(c.RecordID, "paused")
	check(err)
	resumed, err := a.core.UpdateCampaignStatus(c.RecordID, "running")
	check(err)
	if resumed.Status != "scheduled" {
		t.Fatal("resume lost decision schedule")
	}
	check(s.PrepareCampaign(&c))
	waiting, _, err := s.NextSubscribers(c.ID, 50)
	check(err)
	if len(waiting) != 0 || c.SubjectTest.DecideAt == "" {
		t.Fatal("holdout released early")
	}
	exec("UPDATE subscribers SET status='blocklisted' WHERE id=(SELECT subscriber_id FROM campaign_send_ledger WHERE status='pending' LIMIT 1)")
	exec("UPDATE campaigns SET status='running', subject_test=json_set(subject_test,'$.decide_at',?) WHERE id=?", time.Now().Add(-time.Minute).UTC().Format(time.RFC3339), c.RecordID)
	check(s.PrepareCampaign(&c))
	loaded, err := a.core.GetCampaign(c.RecordID, "", "")
	check(err)
	r := loaded.SubjectTest
	if r == nil || r.Winner != "B" || r.SentA != 2 || r.SentB != 2 || r.OpensA != 0 || r.OpensB != 2 {
		t.Fatalf("report %+v", r)
	}
	rest, more, err := s.NextSubscribers(c.ID, 50)
	check(err)
	if len(rest) != 15 || more {
		t.Fatalf("remaining %d, more %v", len(rest), more)
	}
	for _, sub := range rest {
		if sub.SubjectVariant != "" {
			t.Fatal("sample included twice")
		}
	}
}

func TestAdvancedSubjectDecisions(t *testing.T) {
	a, _, _ := boardsTestApp(t)
	setup := newSetupTestApp(t)
	a.log, a.i18n, a.cfg = setup.log, setup.i18n, &Config{}
	a.cfg.Privacy.IndividualTracking = true
	a.manager = manager.New(manager.Config{}, nil, a.i18n, a.log)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	db, err := pbdb.NewFromPocketBase(a.pb)
	check(err)
	s := store{db: db, core: a.core}
	exec := func(q string, args ...any) { t.Helper(); _, err := db.Exec(q, args...); check(err) }
	list, err := a.core.CreateList(models.List{Name: "Decision"})
	check(err)
	for i := 0; i < 12; i++ {
		_, _, err := a.core.InsertSubscriber(models.Subscriber{Email: fmt.Sprintf("test%d@example.org", i)}, []int{list.ID}, nil, true, false)
		check(err)
	}
	for _, metric := range []string{"manual", "clicks", "opens"} {
		settings := models.SubjectSettings{Percent: 25, Hours: 6, Metric: metric}
		c, err := a.core.CreateCampaign(models.Campaign{Name: "Test " + metric, Subject: "First", SubjectB: "Second", Body: "Hello", Type: "regular", Messenger: "email", Status: "running", SubjectSettings: settings}, []int{list.ID}, nil)
		check(err)
		if c.SubjectSettings != settings {
			t.Fatalf("settings %+v", c.SubjectSettings)
		}
		check(s.PrepareCampaign(&c))
		sample, more, err := s.NextSubscribers(c.ID, 30)
		check(err)
		if more || len(sample) != 6 {
			t.Fatalf("sample size %d", len(sample))
		}
		for _, sub := range sample {
			exec("UPDATE campaign_send_ledger SET status='sent' WHERE subscriber_id=? AND campaign_id=?", sub.RecordID, c.RecordID)
			if sub.SubjectVariant == "A" {
				exec("INSERT INTO campaign_views(id,campaign_id,subscriber_id,created) VALUES(hex(randomblob(8)),?,?,datetime('now','-1 hour'))", c.RecordID, sub.RecordID)
				exec("INSERT INTO link_clicks(id,campaign_id,subscriber_id,created) VALUES(hex(randomblob(8)),?,?,datetime('now'))", c.RecordID, sub.RecordID)
			} else {
				for range 2 {
					exec("INSERT INTO link_clicks(id,campaign_id,subscriber_id,created) VALUES(hex(randomblob(8)),?,?,datetime('now','-1 hour'))", c.RecordID, sub.RecordID)
				}
			}
		}
		check(s.ScheduleCampaignBatch(c.ID, time.Now().Add(-time.Minute)))
		if _, err := a.core.ChooseSubjectWinner(c.RecordID, "A"); err == nil {
			t.Fatal("premature selection")
		}
		exec("UPDATE campaigns SET status='running' WHERE id=?", c.RecordID)
		check(s.PrepareCampaign(&c))
		c, err = a.core.GetCampaign(c.RecordID, "", "")
		check(err)
		r := c.SubjectTest
		if !r.ClicksMeasured || r.SentA != 3 || r.SentB != 3 || r.ClicksA != 0 || r.ClicksB != 3 || r.OpensA != 3 || r.OpensB != 0 {
			t.Fatalf("report %+v", r)
		}
		if metric == "manual" {
			if !r.Awaiting || r.Winner != "" || c.Status != "paused" {
				t.Fatalf("not waiting %+v %s", r, c.Status)
			}
			if _, err := a.core.UpdateCampaignStatus(c.RecordID, "running"); err == nil {
				t.Fatal("resume bypass")
			}
			if _, err := a.core.RecoverCampaign(c.RecordID); err == nil {
				t.Fatal("recovery bypass")
			}
			held, _, err := s.NextSubscribers(c.ID, 20)
			check(err)
			if len(held) != 0 {
				t.Fatal("released before decision")
			}
			choose := func(winner string, send bool) error {
				user := auth.User{UserRoleID: 12, PermissionsMap: map[string]struct{}{auth.PermCampaignsManageAll: {}}}
				if send {
					user.PermissionsMap[auth.PermCampaignsSend] = struct{}{}
				}
				e := &pbcore.RequestEvent{App: a.pb}
				e.Request = httptest.NewRequest("PUT", "/", strings.NewReader(`{"status":"running","winner":"`+winner+`"}`))
				e.Request.SetPathValue("id", c.RecordID)
				e.Request.Header.Set("Content-Type", "application/json")
				e.Response = httptest.NewRecorder()
				e.Set(auth.UserHTTPCtxKey, user)
				return a.UpdateCampaignStatus(e)
			}
			if !isHTTPStatus(choose("B", false), 403) {
				t.Fatal("missing send permission allowed")
			}
			if !isHTTPStatus(choose("C", true), 400) {
				t.Fatal("invalid winner accepted")
			}
			check(choose("B", true))
			if !isHTTPStatus(choose("A", true), 400) {
				t.Fatal("double selection accepted")
			}
			check(s.PrepareCampaign(&c))
		}
		want := "B"
		if metric == "opens" {
			want = "A"
		}
		if c.SubjectTest.Winner != want || c.SubjectTest.Awaiting {
			t.Fatalf("%s winner %+v", metric, c.SubjectTest)
		}
		rest, more, err := s.NextSubscribers(c.ID, 30)
		check(err)
		if len(rest) != 6 || more {
			t.Fatalf("remaining %d", len(rest))
		}
	}
}

func TestSubjectSettingLimits(t *testing.T) {
	defaults := (models.SubjectSettings{}).Defaults()
	if defaults.Percent != 10 || defaults.Hours != 24 || defaults.Metric != "opens" {
		t.Fatalf("legacy defaults %+v", defaults)
	}
	for _, settings := range []models.SubjectSettings{{Percent: -1}, {Percent: 46}, {Hours: -1}, {Hours: 169}, {Metric: "other"}} {
		if settings.Valid() {
			t.Fatalf("invalid settings allowed: %+v", settings)
		}
	}
}
