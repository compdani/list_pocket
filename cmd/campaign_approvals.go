package main

import (
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	pbcore "ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/compdani/list_pocket/internal/apperr"
	"github.com/compdani/list_pocket/internal/auth"
)

type reviewStatus struct {
	State     string `db:"state" json:"state"`
	Required  bool   `db:"required" json:"required"`
	Requester string `db:"requester" json:"-"`
	Revision  int    `db:"revision" json:"revision"`
	CanDecide bool   `db:"-" json:"can_decide"`
}

func readReview(app pbcore.App, id string) (reviewStatus, error) {
	var r reviewStatus
	err := app.DB().NewQuery(`SELECT coalesce(r.state,'') AS state,coalesce(r.required,0) AS required,
 coalesce(r.requester,'') AS requester,coalesce(r.revision,0) AS revision
 FROM campaigns c LEFT JOIN campaign_reviews r ON r.campaign_id=c.id WHERE c.id={:id}`).Bind(dbx.Params{"id": id}).One(&r)
	return r, err
}

func (a *App) CampaignReview(re *pbcore.RequestEvent) error {
	id := pathParam(re, "id")
	user := auth.GetUserRE(re)
	if user.RecordID == "" {
		return apperr.Forbidden("Sign in to review campaigns.")
	}
	if err := a.checkCampaignPerm(auth.PermTypeManage, id, re); err != nil {
		return err
	}
	canSend := a.checkCampaignSend(user, id) == nil
	if re.Request.Method == "POST" {
		var input struct {
			Action   string    `json:"action"`
			Comment  string    `json:"comment"`
			Required bool      `json:"required"`
			Updated  time.Time `json:"updated"`
			Revision int       `json:"revision"`
		}
		if err := bindJSON(re, &input); err != nil {
			return err
		}
		input.Comment = strings.TrimSpace(input.Comment)
		if len([]rune(input.Comment)) > 2000 || (input.Comment == "" && (input.Action == "comment" || input.Action == "changes")) {
			return apperr.BadRequest("Enter a comment of up to 2,000 characters.")
		}
		err := a.pb.RunInTransaction(func(tx pbcore.App) error {
			rec, err := tx.FindRecordById("campaigns", id)
			if err != nil {
				return err
			}
			r, err := readReview(tx, id)
			if err != nil {
				return err
			}
			if input.Action != "comment" {
				if rec.GetString("status") != "draft" || !rec.GetDateTime("updated").Time().Equal(input.Updated) || input.Revision != r.Revision {
					return apperr.BadRequest("This draft or review changed. Reload before reviewing it.")
				}
				switch input.Action {
				case "request":
					if r.State == "pending" {
						return apperr.BadRequest("A review is already pending.")
					}
					r.State = "pending"
					r.Required = r.Required || input.Required
					r.Requester = user.RecordID
				case "approve", "changes":
					if r.State != "pending" || r.Requester == user.RecordID || !canSend {
						return apperr.Forbidden("A different teammate with send permission must review this request.")
					}
					r.State = "changes"
					if input.Action == "approve" {
						r.State = "approved"
					}
				default:
					return apperr.BadRequest("Unknown review action.")
				}
				if _, err := tx.DB().NewQuery(`INSERT INTO campaign_reviews(campaign_id,state,required,requester,revision)
 VALUES({:id},{:state},{:required},{:owner},1) ON CONFLICT(campaign_id) DO UPDATE SET
 state=excluded.state,required=excluded.required,requester=excluded.requester,revision=revision+1`).Bind(dbx.Params{"id": id, "state": r.State, "required": r.Required, "owner": r.Requester}).Execute(); err != nil {
					return err
				}
			}
			_, err = tx.DB().NewQuery(`INSERT INTO campaign_review_events(campaign_id,author,action,comment) VALUES({:id},{:author},{:action},{:comment})`).Bind(dbx.Params{"id": id, "author": user.Username, "action": input.Action, "comment": input.Comment}).Execute()
			return err
		})
		if err != nil {
			return err
		}
	}
	r, err := readReview(a.pb, id)
	if err != nil {
		return err
	}
	r.CanDecide = canSend && r.Requester != user.RecordID && r.State == "pending"
	events := []struct {
		ID      int    `json:"id" db:"id"`
		Author  string `json:"author" db:"author"`
		Action  string `json:"action" db:"action"`
		Comment string `json:"comment" db:"comment"`
		Created string `json:"created" db:"created"`
	}{}
	if err := a.pb.DB().NewQuery("SELECT id,author,action,comment,created FROM campaign_review_events WHERE campaign_id={:id} ORDER BY id DESC LIMIT 50").Bind(dbx.Params{"id": id}).All(&events); err != nil {
		return err
	}
	return okJSON(re, map[string]any{"review": r, "events": events})
}
