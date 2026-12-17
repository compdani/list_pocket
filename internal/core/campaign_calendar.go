package core

import (
	"context"
	"encoding/json"
	"time"

	"github.com/compdani/list_pocket/internal/apperr"
	"github.com/compdani/list_pocket/internal/campaignledger"
)

type CalendarEvent struct {
	ApprovalLocked bool   `db:"approval_locked" json:"-"`
	ID             string `db:"id" json:"id"`
	Name           string `db:"name" json:"name"`
	Status         string `db:"status" json:"status"`
	Messenger      string `db:"messenger" json:"messenger"`
	At             string `db:"at" json:"at"`
	Revision       string `db:"revision" json:"revision"`
	FollowUp       bool   `db:"follow_up" json:"follow_up"`
	Testing        bool   `db:"testing" json:"testing"`
	Started        bool   `db:"started" json:"started"`
	FullAccess     bool   `db:"full_access" json:"-"`
	Movable        bool   `db:"-" json:"movable"`
	Shared         int    `db:"-" json:"shared"`
}

func (c *Core) CalendarEvents(ctx context.Context, from, to time.Time, all, manageAll bool, lists []string) ([]CalendarEvent, error) {
	allowed, err := json.Marshal(lists)
	if err != nil {
		return nil, err
	}
	rows := []CalendarEvent{}
	err = c.db.SelectContext(ctx, &rows, `WITH allowed AS (SELECT value FROM json_each(?)),
 events AS (
 SELECT id,name,status,messenger,updated || '|' || COALESCE(send_at,'') AS revision,
 CASE WHEN status='scheduled' THEN send_at ELSE COALESCE(NULLIF(started_at,''),NULLIF(send_at,''),updated) END AS at,
 non_opener_source!='' AS follow_up, json_extract(subject_test,'$.winner') IS NOT NULL AS testing,
 (COALESCE(started_at,'')!='' OR sent>0) AS started,
 EXISTS(SELECT 1 FROM campaign_reviews WHERE campaign_id=campaigns.id AND required=1) AS approval_locked
 FROM campaigns WHERE status IN ('scheduled','running','finished','paused')
 )
 SELECT e.*, (? OR (EXISTS (SELECT 1 FROM campaign_lists WHERE campaign_id=e.id)
 AND NOT EXISTS (SELECT 1 FROM campaign_lists WHERE campaign_id=e.id AND list_id NOT IN allowed))) AS full_access
 FROM events e WHERE julianday(at)>=julianday(?) AND julianday(at)<julianday(?)
 AND (? OR EXISTS (SELECT 1 FROM campaign_lists WHERE campaign_id=e.id AND list_id IN allowed))
 ORDER BY julianday(at),id`, string(allowed), manageAll, from.UTC().Format(time.RFC3339Nano), to.UTC().Format(time.RFC3339Nano), all)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		rows[i].At = parseNullTime(rows[i].At).Time.UTC().Format(time.RFC3339Nano)
	}
	return rows, nil
}

func (c *Core) CalendarOverlap(ctx context.Context, left, right string) (int, error) {
	return campaignledger.SharedRecipients(ctx, c.db, left, right)
}

func (c *Core) MoveCampaign(id, revision string, at time.Time) error {
	if !at.After(time.Now()) {
		return apperr.BadRequest("Choose a future delivery time.")
	}
	// Race the scheduler atomically. A stale calendar must never restart a send.
	res, err := c.db.Exec(`UPDATE campaigns SET send_at=?,updated=strftime('%Y-%m-%d %H:%M:%fZ','now')
 WHERE id=? AND (updated || '|' || send_at)=? AND status='scheduled' AND COALESCE(started_at,'')='' AND sent=0
 AND NOT EXISTS(SELECT 1 FROM campaign_reviews WHERE campaign_id=campaigns.id AND required=1)
 AND json_extract(subject_test,'$.winner') IS NULL AND julianday(send_at)>julianday('now')
 AND NOT EXISTS (SELECT 1 FROM campaign_send_ledger WHERE campaign_id=? AND status IN ('sent','inflight'))`,
		at.UTC().Format("2006-01-02 15:04:05.000Z"), id, revision, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return apperr.BadRequest("The campaign changed or delivery started. Refresh the calendar and try again.")
	}
	return nil
}
