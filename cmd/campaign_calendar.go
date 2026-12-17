package main

import (
	"strings"
	"time"

	pbcore "ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/compdani/list_pocket/internal/apperr"
	"github.com/compdani/list_pocket/internal/auth"
	"github.com/compdani/list_pocket/internal/core"
)

func (a *App) CampaignCalendar(re *pbcore.RequestEvent) error {
	user := auth.GetUserRE(re)
	all, lists := user.GetPermittedLists(auth.PermTypeGet | auth.PermTypeManage)
	from, e1 := time.Parse(time.RFC3339, queryParam(re, "from"))
	to, e2 := time.Parse(time.RFC3339, queryParam(re, "to"))
	id := queryParam(re, "compare")
	if e1 != nil || e2 != nil || !to.After(from) || to.Sub(from) > 43*24*time.Hour {
		return apperr.BadRequest("Invalid calendar dates.")
	}
	if id != "" {
		if err := a.checkCampaignPerm(auth.PermTypeGet, id, re); err != nil {
			return err
		}
		if err := a.checkCampaignSend(user, id); err != nil {
			return err
		}
		if to.Sub(from) > 48*time.Hour {
			return apperr.BadRequest("Choose a two-day comparison window.")
		}
	}
	ctx := re.Request.Context()
	rows, err := a.core.CalendarEvents(ctx, from, to, all || user.HasPerm(auth.PermCampaignsGetAll), all || user.HasPerm(auth.PermCampaignsManageAll), lists)
	if err != nil {
		return err
	}
	out := []core.CalendarEvent{}
	canSend := user.HasPerm(auth.PermCampaignsSend) && (user.HasPerm(auth.PermCampaignsManageAll) || user.HasPerm(auth.PermCampaignsManage))
	for _, row := range rows {
		at, _ := time.Parse(time.RFC3339, row.At)
		row.Movable = canSend && row.FullAccess && row.Status == "scheduled" && !row.Testing && !row.Started && !row.ApprovalLocked && at.After(time.Now())
		if id != "" {
			if row.ID == id || row.Status != "scheduled" || !row.FullAccess || !(row.Messenger == "email" || strings.HasPrefix(row.Messenger, "email-")) {
				continue
			}
			row.Shared, err = a.core.CalendarOverlap(ctx, id, row.ID)
			if err != nil {
				return err
			}
			if row.Shared == 0 {
				continue
			}
		}
		out = append(out, row)
	}
	re.Response.Header().Set("Cache-Control", "no-store")
	return okJSON(re, out)
}

func (a *App) MoveCampaign(re *pbcore.RequestEvent) error {
	id, err := a.resolveCampaignRouteID(re)
	if err != nil {
		return err
	}
	if err := a.checkCampaignPerm(auth.PermTypeManage, id, re); err != nil {
		return err
	}
	if err := a.checkCampaignSend(auth.GetUserRE(re), id); err != nil {
		return err
	}
	var req struct {
		At       time.Time `json:"at"`
		Revision string    `json:"revision"`
	}
	if err := bindJSON(re, &req); err != nil {
		return err
	}
	if err := a.checkFollowUpDelivery(re, id); err != nil {
		return err
	}
	if err := a.core.MoveCampaign(id, req.Revision, req.At); err != nil {
		return err
	}
	return okJSON(re, true)
}
