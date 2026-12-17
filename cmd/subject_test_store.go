package main

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/compdani/list_pocket/models"
)

// Persist both the random split and the decision before claiming any deliveries.
// A resumed pipe reuses them even if new opens arrive later.
func (s *store) prepareSubjectTest(c *models.Campaign) error {
	settings := c.SubjectSettings.Defaults()
	if !settings.Valid() {
		return errors.New("invalid campaign subject test settings")
	}
	tx, err := s.db.BeginTxx(context.Background(), nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var raw []byte
	if err := tx.Get(&raw, "SELECT subject_test FROM campaigns WHERE id=?", c.RecordID); err != nil {
		return err
	}
	var test *models.SubjectTest
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &test); err != nil {
			return err
		}
	}
	if test == nil {
		test = &models.SubjectTest{}
		if c.ToSend < 3 {
			if settings.Metric == "manual" {
				test.Awaiting = true
			} else {
				test.Winner = "A"
			}
		} else {
			// Randomize once, alternating arms for equal sizes.
			_, err = tx.Exec(`WITH sample AS MATERIALIZED (
 SELECT rowid AS rid, row_number() OVER (ORDER BY random()) AS n
 FROM campaign_send_ledger WHERE campaign_id=? AND status='pending' ORDER BY n LIMIT ?
 ) UPDATE campaign_send_ledger SET subject_variant=CASE WHEN sample.n%2=1 THEN 'A' ELSE 'B' END
 FROM sample WHERE campaign_send_ledger.rowid=sample.rid`, c.RecordID, 2*max(1, c.ToSend*settings.Percent/100))
			if err != nil {
				return err
			}
		}
	} else if !test.Awaiting && test.Winner == "" && test.DecideAt != "" {
		deadline, err := time.Parse(time.RFC3339, test.DecideAt)
		if err != nil {
			return err
		}
		if !time.Now().Before(deadline) {
			err = tx.QueryRow(`WITH results AS (
 SELECT l.subject_variant AS arm, EXISTS(SELECT 1 FROM campaign_views v
 WHERE v.campaign_id=l.campaign_id AND v.subscriber_id=l.subscriber_id
 AND COALESCE(v.is_suspected_privacy_open,0)=0 AND julianday(v.created)<=julianday(?)) AS opened,
 EXISTS(SELECT 1 FROM link_clicks k WHERE k.campaign_id=l.campaign_id
 AND k.subscriber_id=l.subscriber_id AND julianday(k.created)<=julianday(?)) AS clicked
 FROM campaign_send_ledger l WHERE campaign_id=? AND status='sent' AND subject_variant!='')
 SELECT count(*) FILTER(WHERE arm='A'),count(*) FILTER(WHERE arm='B'),
 count(*) FILTER(WHERE arm='A' AND opened),count(*) FILTER(WHERE arm='B' AND opened),
 count(*) FILTER(WHERE arm='A' AND clicked),count(*) FILTER(WHERE arm='B' AND clicked)
 FROM results`, test.DecideAt, test.DecideAt, c.RecordID).Scan(&test.SentA, &test.SentB, &test.OpensA, &test.OpensB, &test.ClicksA, &test.ClicksB)
			if err != nil {
				return err
			}
			test.ClicksMeasured = true
			if settings.Metric == "manual" {
				test.Awaiting = true
			} else {
				a, b := test.OpensA, test.OpensB
				if settings.Metric == "clicks" {
					a, b = test.ClicksA, test.ClicksB
				}
				test.Winner = "A"
				if test.SentB > 0 && (test.SentA == 0 || b*test.SentA > a*test.SentB) {
					test.Winner = "B"
				}
			}
		}
	}
	data, err := json.Marshal(test)
	if err != nil {
		return err
	}
	// Persist the report and pause together. No worker can claim the remaining
	// audience until a permitted sender commits their selection.
	if _, err = tx.Exec(`UPDATE campaigns SET subject_test=?,
 status=CASE WHEN ? AND status='running' THEN 'paused' ELSE status END,
 updated=strftime('%Y-%m-%d %H:%M:%fZ','now') WHERE id=?`, string(data), test.Awaiting, c.RecordID); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	c.SubjectTest = test
	if test.Awaiting {
		s.publishCampaignStatsEvent("subject-decision", c.ID)
	}
	return nil
}
