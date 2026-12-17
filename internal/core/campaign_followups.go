package core

import (
	"context"
	"encoding/json"
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"
	"github.com/compdani/list_pocket/internal/campaignledger"
	"github.com/compdani/list_pocket/models"
	"github.com/gofrs/uuid/v5"
)

// FinishCampaign consumes the one-shot instruction in the same transaction
// as completion. A crash or later recovery cannot schedule a second copy.
func (c *Core) FinishCampaign(rowID int) error {
	tx, err := c.db.BeginTxx(context.Background(), nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var original string
	err = tx.Get(&original, `UPDATE campaigns SET status='finished', updated=strftime('%Y-%m-%d %H:%M:%fZ','now')
 WHERE rowid=? AND status='running' RETURNING id`, rowID)
	if err != nil {
		return err
	}
	var enabled bool
	var raw []byte
	var root string
	if err := tx.QueryRow(`SELECT resend_days>0,delivery_rules,non_opener_source FROM campaigns WHERE id=?`, original).Scan(&enabled, &raw, &root); err != nil {
		return err
	}
	if !enabled {
		return tx.Commit()
	}
	var rules models.DeliveryRules
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &rules); err != nil {
			return err
		}
	}
	if root == "" {
		root = original
	} else if len(rules.Prior) == 0 || rules.Prior[0] != root {
		return fmt.Errorf("invalid follow-up source")
	}
	if len(rules.Prior) >= 3 {
		return fmt.Errorf("follow-up limit reached")
	}
	child := rules
	// Convert a completion tag into a regular exclusion on the first follow-up.
	// All later steps inherit it and recheck it at claim time.
	child.Stop = ""
	child.Prior = append(child.Prior, original)
	var next models.FollowUpStep
	if len(child.Steps) > 0 {
		next = child.Steps[0]
		child.Steps = child.Steps[1:]
	}
	encoded, err := json.Marshal(child)
	if err != nil {
		return err
	}
	id := security.RandomString(15)
	uid, err := uuid.NewV4()
	if err != nil {
		return err
	}
	res, err := tx.Exec(`INSERT INTO campaigns
 (id,uuid,name,subject,from_email,body,body_source,altbody,content_type,send_at,headers,attribs,status,
 tags,include_tags,exclude_tags,type,messenger,template_id,non_opener_source,engagement,delivery_rules,resend_days,resend_subject,created,updated)
 SELECT ?,?, ? || (SELECT name FROM campaigns WHERE id=?), resend_subject,from_email,body,body_source,altbody,content_type,
 strftime('%Y-%m-%d %H:%M:%fZ','now','+'||CAST(resend_days AS INTEGER)||' days'),headers,
 json_remove(COALESCE(attribs,'{}'),'$.drip_automation'),'scheduled',tags,include_tags,
 CASE WHEN trim(?)='' THEN exclude_tags ELSE json_insert(CASE WHEN json_type(exclude_tags)='array' THEN exclude_tags ELSE '[]' END,'$[#]',trim(?)) END,
 type,messenger,template_id,?,?,?,?,?,updated,updated FROM campaigns
 WHERE id=? AND type='regular' AND messenger='email' AND EXISTS(SELECT 1 FROM campaigns WHERE id=?)
 AND resend_days BETWEEN 1 AND 30 AND trim(resend_subject)!=''
 AND EXISTS (SELECT 1 FROM campaign_send_ledger WHERE campaign_id=? AND status='sent')`, id, uid.String(), fmt.Sprintf("Follow-up %d – ", len(child.Prior)), root, rules.Stop, rules.Stop, root, child.Mode, string(encoded), next.Days, next.Subject, original, root, original)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n > 0 {
		for _, rel := range []struct{ table, fields string }{{"campaign_lists", "list_id,list_name"}, {"campaign_media", "media_id,filename"}} {
			_, err = tx.Exec(`INSERT INTO `+rel.table+` (id,campaign_id,`+rel.fields+`,created,updated)
  SELECT substr(lower(hex(randomblob(8))),1,15),?,`+rel.fields+`,strftime('%Y-%m-%d %H:%M:%fZ','now'),strftime('%Y-%m-%d %H:%M:%fZ','now')
  FROM `+rel.table+` WHERE campaign_id=?`, id, original)
			if err != nil {
				return err
			}
		}
	}
	if _, err := tx.Exec("UPDATE campaigns SET resend_days=0,resend_subject='',delivery_rules=json_remove(delivery_rules,'$.steps') WHERE id=?", original); err != nil {
		return err
	}
	return tx.Commit()
}

// EstimateCampaignAudience evaluates unsaved edits with the same membership
// rules as the ledger. No preview records are written.
func (c *Core) EstimateCampaignAudience(ctx context.Context, o models.Campaign, lists []string) (int, error) {
	return campaignledger.EstimateAudience(ctx, c.db, o, lists)
}

func (c *Core) FollowUpIDs(id string) ([]string, error) {
	var ids []string
	err := c.db.Select(&ids, `WITH root AS (SELECT COALESCE(NULLIF(non_opener_source,''),id) AS source FROM campaigns WHERE id=?)
 SELECT c.id FROM campaigns c JOIN root JOIN campaigns original ON original.id=root.source WHERE c.id=source OR c.non_opener_source=source ORDER BY c.id!=source,c.created,c.id`, id)
	return ids, err
}

type FollowUpRow struct {
	NewOpens  int    `db:"new_opens" json:"new_opens"`
	NewClicks int    `db:"new_clicks" json:"new_clicks"`
	ID        string `json:"id"`
	Name      string `json:"name"`
	Status    string `json:"status"`
	Sent      int    `json:"sent"`
	Opens     int    `json:"opens"`
	Clicks    int    `json:"clicks"`
}

type FollowUpReport struct {
	Rows     []FollowUpRow `json:"rows"`
	Readers  int           `json:"readers"`
	Clickers int           `json:"clickers"`
}

func (c *Core) FollowUpReport(ids []string) (FollowUpReport, error) {
	var report FollowUpReport
	raw, err := json.Marshal(ids)
	if err != nil {
		return report, err
	}
	// Credit each person once, to the earliest message in sequence order
	// with a recorded interaction. Late opens on the original count there.
	err = c.db.Select(&report.Rows, `WITH selected AS (SELECT key pos,value id FROM json_each(?)),
 interactions AS (
 SELECT j.pos,v.subscriber_id person,0 kind FROM selected j JOIN campaign_views v ON v.campaign_id=j.id
 WHERE v.subscriber_id!='' AND COALESCE(v.is_suspected_privacy_open,0)=0
 UNION ALL
 SELECT j.pos,k.subscriber_id,1 FROM selected j JOIN link_clicks k ON k.campaign_id=j.id WHERE k.subscriber_id!=''
 ), people AS (
 SELECT pos,kind,person,MIN(pos) OVER(PARTITION BY kind,person) first_pos
 FROM interactions GROUP BY pos,kind,person
 ), totals AS (
 SELECT pos,count(*) FILTER(WHERE kind=0) opens,count(*) FILTER(WHERE kind=1) clicks,
 count(*) FILTER(WHERE kind=0 AND pos=first_pos) new_opens,count(*) FILTER(WHERE kind=1 AND pos=first_pos) new_clicks
 FROM people GROUP BY pos)
 SELECT c.id,c.name,c.status,c.sent,COALESCE(t.opens,0) opens,COALESCE(t.clicks,0) clicks,
 COALESCE(t.new_opens,0) new_opens,COALESCE(t.new_clicks,0) new_clicks
 FROM selected j JOIN campaigns c ON c.id=j.id LEFT JOIN totals t ON t.pos=j.pos ORDER BY j.pos`, string(raw))
	for _, row := range report.Rows {
		report.Readers += row.NewOpens
		report.Clickers += row.NewClicks
	}
	return report, err
}

func (c *Core) PreviewCampaignAudience(ctx context.Context, o models.Campaign, lists []string, search string, page int, fatigue ...campaignledger.FatigueScope) ([]campaignledger.AudienceRecipient, error) {
	return campaignledger.PreviewAudience(ctx, c.db, o, lists, search, page, fatigue...)
}
