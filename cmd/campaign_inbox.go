package main

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	pbcore "ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/compdani/list_pocket/internal/apperr"
	"github.com/compdani/list_pocket/internal/auth"
)

// Each campaign has at most one current item. A new decision, schedule or
// delivery interruption changes its token, so a stale read can't hide it.
const inboxSQL = `WITH allowed AS (SELECT value FROM json_each({:lists}) WHERE type='text'),
 candidates AS (
 SELECT c.id,c.name,c.status,
 CASE WHEN c.status='scheduled' THEN 'scheduled'
      WHEN a.id IS NOT NULL THEN 'failure'
      ELSE r.state END AS kind,
 CASE WHEN c.status='scheduled' THEN c.send_at
      WHEN a.id IS NOT NULL THEN a.created
      WHEN r.state='revised' THEN c.updated
      ELSE (SELECT created FROM campaign_review_events e WHERE e.campaign_id=c.id AND action!='comment' ORDER BY id DESC LIMIT 1) END AS stamp,
 CASE WHEN c.status='scheduled' THEN 'schedule:'||c.send_at
      WHEN a.id IS NOT NULL THEN 'failure:'||a.id
      ELSE 'review:'||r.revision END AS token
 FROM campaigns c
 LEFT JOIN campaign_reviews r ON r.campaign_id=c.id
 LEFT JOIN campaign_delivery_alerts a ON a.campaign_id=c.id AND c.status IN ('paused','cancelled')
 WHERE (a.id IS NOT NULL
 OR (c.status='scheduled' AND julianday(c.send_at) BETWEEN julianday('now') AND julianday('now','+24 hours'))
 OR (c.status='draft' AND (
 (r.state='pending' AND r.requester!={:owner} AND {:send})
 OR (r.state IN ('changes','approved','revised') AND r.requester={:owner}))))
 AND ({:all} OR (EXISTS(SELECT 1 FROM campaign_lists WHERE campaign_id=c.id)
 AND NOT EXISTS(SELECT 1 FROM campaign_lists WHERE campaign_id=c.id AND list_id NOT IN allowed)))
 ), inbox AS (
 SELECT c.*, EXISTS(SELECT 1 FROM campaign_inbox_reads m WHERE m.campaign_id=c.id AND m.owner={:owner} AND m.token=c.token) AS seen
 FROM candidates c
 ) `

type inboxItem struct {
	ID     string `json:"id" db:"id"`
	Name   string `json:"name" db:"name"`
	Kind   string `json:"kind" db:"kind"`
	Status string `json:"status" db:"status"`
	Stamp  string `json:"stamp" db:"stamp"`
	Token  string `json:"token" db:"token"`
	Seen   bool   `json:"seen" db:"seen"`
}

func (a *App) CampaignInbox(re *pbcore.RequestEvent) error {
	u := auth.GetUserRE(re)
	if u.RecordID == "" {
		return apperr.Forbidden("Sign in to view the campaign inbox.")
	}
	all, ids := u.GetPermittedLists(auth.PermTypeGet | auth.PermTypeManage)
	lists, err := json.Marshal(ids)
	if err != nil {
		return err
	}
	p := dbx.Params{"owner": u.RecordID, "lists": string(lists), "all": all || u.HasPerm(auth.PermCampaignsManageAll), "send": u.HasPerm(auth.PermCampaignsSend)}
	re.Response.Header().Set("Cache-Control", "no-store")
	if re.Request.Method == "PUT" {
		var edit struct {
			ID    string `json:"id"`
			Token string `json:"token"`
			Seen  bool   `json:"seen"`
		}
		if err := bindJSON(re, &edit); err != nil {
			return err
		}
		p["id"] = edit.ID
		p["token"] = edit.Token
		stmt := `DELETE FROM campaign_inbox_reads WHERE owner={:owner} AND campaign_id={:id} AND token={:token}
 AND EXISTS(SELECT 1 FROM inbox WHERE id={:id} AND token={:token})`
		if edit.Seen {
			stmt = `INSERT INTO campaign_inbox_reads(owner,campaign_id,token)
 SELECT {:owner},id,token FROM inbox WHERE id={:id} AND token={:token}
 ON CONFLICT(campaign_id,owner) DO UPDATE SET token=excluded.token`
		}
		result, err := a.pb.DB().NewQuery(inboxSQL + stmt).Bind(p).Execute()
		if err != nil {
			return err
		}
		if n, _ := result.RowsAffected(); n == 0 {
			return apperr.NotFound("This item changed. Refresh the inbox.")
		}
		return okJSON(re, true)
	}
	if queryParam(re, "count") == "true" {
		var unread int
		if err := a.pb.DB().NewQuery(inboxSQL + "SELECT COUNT(*) FROM inbox WHERE seen=0").Bind(p).Row(&unread); err != nil {
			return err
		}
		return okJSON(re, map[string]int{"unread": unread})
	}
	items := []inboxItem{}
	if err := a.pb.DB().NewQuery(inboxSQL + `SELECT id,name,status,kind,token,seen,strftime('%Y-%m-%dT%H:%M:%fZ',stamp) AS stamp
 FROM inbox ORDER BY seen, CASE kind WHEN 'failure' THEN 0 WHEN 'pending' THEN 1 WHEN 'changes' THEN 2 WHEN 'scheduled' THEN 3 ELSE 4 END,
 CASE WHEN kind='scheduled' THEN julianday(stamp) ELSE -julianday(stamp) END,id`).Bind(p).All(&items); err != nil {
		return err
	}
	return okJSON(re, items)
}
