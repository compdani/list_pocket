package core

import (
	"context"
	"encoding/json"

	"github.com/jmoiron/sqlx"
)

type CampaignPerformance struct {
	Selected bool   `json:"selected"`
	Sent     int    `json:"sent"`
	Opens    int    `json:"opens"`
	Clicks   int    `json:"clicks"`
	Started  string `json:"started"`
}

// Compare original sends with originals and follow-ups with follow-ups.
// Require at least one shared list the viewer can access.
func (c *Core) CampaignPerformance(ctx context.Context, id string, all bool, lists []string) ([]CampaignPerformance, error) {
	allowed, err := json.Marshal(lists)
	if err != nil {
		return nil, err
	}
	rows := []CampaignPerformance{}
	err = c.db.SelectContext(ctx, &rows, `WITH current AS (SELECT * FROM campaigns WHERE id=?),
 previous AS (
 SELECT p.id FROM campaigns p JOIN current x
 WHERE p.id!=x.id AND p.created<x.created AND p.status='finished' AND p.sent>0
 AND p.type='regular' AND p.messenger=x.messenger AND (p.non_opener_source='')=(x.non_opener_source='')
 AND EXISTS(SELECT 1 FROM campaign_lists a JOIN campaign_lists b ON b.list_id=a.list_id
 WHERE a.campaign_id=x.id AND b.campaign_id=p.id AND (? OR a.list_id IN (SELECT value FROM json_each(?))))
 ORDER BY p.created DESC,p.id LIMIT 50
 ), cohort AS (SELECT id,1 selected FROM current UNION ALL SELECT id,0 FROM previous)
 SELECT cohort.selected,c.sent,
 (SELECT COUNT(DISTINCT NULLIF(subscriber_id,'')) FROM campaign_views v WHERE v.campaign_id=c.id AND COALESCE(v.is_suspected_privacy_open,0)=0) opens,
 (SELECT COUNT(DISTINCT NULLIF(subscriber_id,'')) FROM link_clicks k WHERE k.campaign_id=c.id) clicks,
 COALESCE(NULLIF(c.started_at,''),(SELECT MIN(NULLIF(updated,'')) FROM campaign_send_ledger WHERE campaign_id=c.id AND status='sent'),'') started
 FROM cohort JOIN campaigns c ON c.id=cohort.id`, id, all, string(allowed))
	for i, row := range rows {
		if at := parseNullTime(row.Started); at.Valid {
			rows[i].Started = at.Time.UTC().Format("2006-01-02T15:04:05Z")
		} else {
			rows[i].Started = ""
		}
	}
	return rows, err
}

// Only look up destinations rendered for the preview subscriber. Personalized
// URLs belonging to real recipients must never be returned by the heatmap.
func (c *Core) DestinationClicks(ctx context.Context, id string, urls []string) ([]int, error) {
	raw, err := json.Marshal(urls)
	if err != nil {
		return nil, err
	}
	counts := []int{}
	err = sqlx.SelectContext(ctx, c.db, &counts, `SELECT COUNT(k.id) FROM json_each(?) dest
 LEFT JOIN links l ON l.url=dest.value LEFT JOIN link_clicks k ON k.link_id=l.id AND k.campaign_id=?
 GROUP BY dest.key ORDER BY dest.key`, string(raw), id)
	return counts, err
}
