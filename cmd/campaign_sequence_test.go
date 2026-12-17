package main

import (
	"fmt"
	"testing"

	"github.com/compdani/list_pocket/internal/pbdb"
	"github.com/compdani/list_pocket/models"
)

func TestFollowUpSequence(t *testing.T) {
	for _, mode := range []string{"", "opened_no_click"} {
		t.Run("mode-"+mode, func(t *testing.T) {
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
			exec := func(q string, args ...any) { t.Helper(); _, err := db.Exec(q, args...); check(err) }
			list, err := a.core.CreateList(models.List{Name: "Sequence"})
			check(err)
			for i := 0; i < 3; i++ {
				_, _, err := a.core.InsertSubscriber(models.Subscriber{Email: fmt.Sprintf("reader%d@example.org", i)}, []int{list.ID}, nil, true, false)
				check(err)
			}
			c, err := a.core.CreateCampaign(models.Campaign{Subject: "Original", Name: "Launch", Type: "regular", Messenger: "email", Body: "News", Status: "running", ResendDays: 2, ResendSubject: "First", DeliveryRules: models.DeliveryRules{Mode: mode, Gap: 24, Stop: "purchased", Steps: []models.FollowUpStep{{Days: 3, Subject: "Second"}, {Days: 4, Subject: "Third"}}}}, []int{list.ID}, nil)
			check(err)
			root := c.RecordID
			var prior string
			for i, subject := range []string{"Original", "First", "Second", "Third"} {
				if c.Subject != subject || len(c.DeliveryRules.Prior) != i || c.DeliveryRules.Gap != 24 {
					t.Fatalf("step %d %q %+v", i, c.Subject, c.DeliveryRules)
				}
				if i > 0 {
					if c.NonOpenerSource != root || c.Status != "scheduled" || c.Engagement != mode || !c.SendAt.Valid {
						t.Fatal("incorrect scheduled step")
					}
					exec("UPDATE campaigns SET status='running' WHERE id=?", c.RecordID)
					exec("UPDATE campaign_send_ledger SET updated=datetime('now','-2 days') WHERE status='sent'")
				}
				check(s.PrepareCampaign(&c))
				if i == 3 {
					exec(`UPDATE subscribers SET attribs='{"tags":["Purchased"]}' WHERE id IN (SELECT subscriber_id FROM campaign_send_ledger WHERE campaign_id=? LIMIT 1)`, c.RecordID)
				}
				if i == 2 {
					// A late action on the first follow-up must suppress the second and third.
					if mode == "" {
						exec("INSERT INTO campaign_views(id,campaign_id,subscriber_id) SELECT 'lateopen',?,subscriber_id FROM campaign_send_ledger WHERE campaign_id=? LIMIT 1", prior, prior)
					} else {
						exec("INSERT INTO link_clicks(id,campaign_id,subscriber_id) SELECT 'lateclick',?,subscriber_id FROM campaign_send_ledger WHERE campaign_id=? LIMIT 1", prior, prior)
					}
				}
				rows, more, err := s.NextSubscribers(c.ID, 20)
				check(err)
				want := 3
				if mode != "" && i > 0 {
					want--
				}
				if i >= 2 {
					want--
				}
				if i == 3 {
					want--
				}
				if len(rows) != want || more {
					t.Fatalf("step %d got %d, want %d", i, len(rows), want)
				}
				exec("UPDATE campaign_send_ledger SET status='sent' WHERE campaign_id=?", c.RecordID)
				if mode != "" && i == 0 {
					for _, sub := range rows[:2] {
						exec("INSERT INTO campaign_views(id,campaign_id,subscriber_id) VALUES(?,?,?)", sub.RecordID, root, sub.RecordID)
					}
				}
				check(a.core.FinishCampaign(c.ID))
				prior = c.RecordID
				var ids []string
				check(db.Select(&ids, "SELECT id FROM campaigns WHERE status='scheduled' AND non_opener_source=?", root))
				if i == 3 {
					if len(ids) != 0 {
						t.Fatal("extra follow-up")
					}
					break
				}
				if len(ids) != 1 {
					t.Fatalf("step %d, scheduled %v", i, ids)
				}
				c, err = a.core.GetCampaign(ids[0], "", "")
				check(err)
			}
		})
	}
}
