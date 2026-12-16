package main

import (
	"time"

	pbcore "ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/compdani/list_pocket/internal/apperr"
	"github.com/compdani/list_pocket/internal/auth"
)

func (a *App) GetListAnalytics(re *pbcore.RequestEvent) error {
	user := auth.GetUserRE(re)
	id, err := a.resolveListRouteID(re)
	if err != nil {
		return err
	}
	if err := user.HasListPerm(auth.PermTypeGet, id); err != nil {
		return err
	}
	q := re.Request.URL.Query()
	to, err := time.Parse(time.DateOnly, listAnalyticsDate(q.Get("to"), time.Now().UTC()))
	if err != nil || to.Year() > 9998 {
		return apperr.BadRequest("Invalid end date")
	}
	from, err := time.Parse(time.DateOnly, listAnalyticsDate(q.Get("from"), to.AddDate(0, 0, -29)))
	if err != nil || from.After(to) || to.Sub(from) > 365*24*time.Hour {
		return apperr.BadRequest("Select a range of 1 to 366 days")
	}
	interval := q.Get("interval")
	switch interval {
	case "":
		interval = "day"
	case "day", "week", "month":
	default:
		return apperr.BadRequest("Invalid interval")
	}
	ids, err := a.core.ResolveListIDs(nil, []string{id})
	if err != nil {
		return err
	}
	if len(ids) == 0 {
		return apperr.NotFound("List not found")
	}
	pg := a.pg.NewFromURL(q)
	if pg.Limit <= 0 || pg.Limit > 50 {
		return apperr.BadRequest("Invalid page size")
	}
	campaigns := user.HasPerm(auth.PermCampaignsGet) || user.HasPerm(auth.PermCampaignsGetAll)
	out, err := a.core.ListAnalytics(id, from, to, interval, campaigns, user.HasPerm(auth.PermCampaignsGetAnalytics), pg.Offset, pg.Limit)
	if err != nil {
		return apperr.Internal("Could not load list analytics")
	}
	return okJSON(re, out)
}

func listAnalyticsDate(raw string, fallback time.Time) string {
	if raw == "" {
		return fallback.Format(time.DateOnly)
	}
	return raw
}
