package main

import (
	"encoding/json"
	"regexp"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	pbcore "ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/compdani/list_pocket/internal/apperr"
	"github.com/compdani/list_pocket/internal/auth"
)

var goalName = regexp.MustCompile("^[a-z][a-z0-9_-]{0,63}$")
var moneyCode = regexp.MustCompile("^[A-Z]{3}$")

func (a *App) CampaignConversions(re *pbcore.RequestEvent) error {
	id, err := a.resolveCampaignRouteID(re)
	if err != nil {
		return err
	}
	if a.cfg.Privacy.DisableTracking || !a.cfg.Privacy.IndividualTracking {
		return apperr.BadRequest("Conversions require individual tracking.")
	}
	user := auth.GetUserRE(re)
	if !user.HasPerm(auth.PermCampaignsGetAll) && !user.HasPerm(auth.PermCampaignsGet) {
		return apperr.Forbidden("Campaign access is required.")
	}
	if err := a.checkCampaignPerm(auth.PermTypeGet, id, re); err != nil {
		return err
	}
	re.Response.Header().Set("Cache-Control", "no-store")
	p := dbx.Params{"id": id}
	if re.Request.Method == "POST" {
		if !user.HasPerm(auth.PermCampaignsManageAll) && !user.HasPerm(auth.PermCampaignsManage) {
			return apperr.Forbidden("Campaign management permission is required.")
		}
		if err := a.checkCampaignPerm(auth.PermTypeManage, id, re); err != nil {
			return err
		}
		if !user.HasPerm(auth.PermSubscribersGetAll) && !user.HasPerm(auth.PermSubscribersGet) {
			return apperr.Forbidden("Subscriber access is required.")
		}
		var input struct {
			Event    string `json:"event_id"`
			Email    string `json:"email"`
			Goal     string `json:"goal"`
			Amount   int64  `json:"amount_cents"`
			Currency string `json:"currency"`
		}
		if err := bindJSON(re, &input); err != nil {
			return err
		}
		input.Event = strings.TrimSpace(input.Event)
		input.Email = strings.TrimSpace(input.Email)
		input.Goal = strings.ToLower(strings.TrimSpace(input.Goal))
		input.Currency = strings.ToUpper(strings.TrimSpace(input.Currency))
		if input.Email == "" || !strHasLen(input.Event, 1, 128) || !goalName.MatchString(input.Goal) || input.Amount < 0 || input.Amount > 1000000000000 || ((input.Amount != 0 || input.Currency != "") && !moneyCode.MatchString(input.Currency)) {
			return apperr.BadRequest("Supply an event ID, recipient email, goal slug and optional nonnegative cents with currency.")
		}
		all, lists := user.GetPermittedLists(auth.PermTypeGet | auth.PermTypeManage)
		raw, _ := json.Marshal(lists)
		p["all"] = all || user.HasPerm(auth.PermSubscribersGetAll)
		p["lists"] = string(raw)
		p["event"] = input.Event
		p["email"] = input.Email
		p["goal"] = input.Goal
		p["amount"] = input.Amount
		p["currency"] = input.Currency
		result, err := a.pb.DB().NewQuery(`INSERT INTO campaign_conversions(campaign_id,subscriber_id,event_id,goal,amount_cents,currency)
 SELECT l.campaign_id,l.subscriber_id,{:event},{:goal},{:amount},{:currency}
 FROM subscribers s JOIN campaign_send_ledger l ON l.subscriber_id=s.id
 JOIN campaigns c ON c.id=l.campaign_id
 WHERE l.campaign_id={:id} AND l.status='sent' AND s.email={:email} COLLATE NOCASE
 AND ({:all} OR EXISTS(SELECT 1 FROM subscriber_lists sl WHERE sl.subscriber_id=s.id AND sl.list_id IN (SELECT value FROM json_each({:lists}))))
 AND c.type='regular' AND c.messenger='email'
 ON CONFLICT(campaign_id,event_id) DO NOTHING`).Bind(p).Execute()
		if err != nil {
			return err
		}
		n, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if n == 0 {
			var same bool
			if err := a.pb.DB().NewQuery(`SELECT EXISTS(SELECT 1 FROM campaign_conversions e JOIN subscribers s ON s.id=e.subscriber_id WHERE campaign_id={:id} AND event_id={:event} AND s.email={:email} COLLATE NOCASE
 AND ({:all} OR EXISTS(SELECT 1 FROM subscriber_lists sl WHERE sl.subscriber_id=s.id AND sl.list_id IN (SELECT value FROM json_each({:lists})))) AND goal={:goal} AND amount_cents={:amount} AND currency={:currency})`).Bind(p).Row(&same); err != nil {
				return err
			}
			if !same {
				return apperr.BadRequest("No matching sent recipient or conflicting event ID.")
			}
		}
		return okJSON(re, map[string]bool{"recorded": n > 0})
	}
	rows := []struct {
		Goal     string `db:"goal" json:"goal"`
		Currency string `db:"currency" json:"currency"`
		Events   int    `db:"events" json:"events"`
		People   int    `db:"people" json:"people"`
		Amount   int64  `db:"amount" json:"amount_cents"`
	}{}
	if err := a.pb.DB().NewQuery(`SELECT goal,currency,count(*) AS events,count(DISTINCT subscriber_id) AS people,sum(amount_cents) AS amount
 FROM campaign_conversions WHERE campaign_id={:id} GROUP BY goal,currency ORDER BY events DESC,goal,currency`).Bind(p).All(&rows); err != nil {
		return err
	}
	return okJSON(re, rows)
}
