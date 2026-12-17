package main

import (
	"fmt"
	"strings"

	pbcore "ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/compdani/list_pocket/internal/apperr"
	"github.com/compdani/list_pocket/internal/auth"
	"github.com/compdani/list_pocket/models"
)

func (a *App) CampaignInsights(re *pbcore.RequestEvent) error {
	id, err := a.resolveCampaignRouteID(re)
	if err != nil {
		return err
	}
	if err := a.checkCampaignPerm(auth.PermTypeGet, id, re); err != nil {
		return err
	}
	user := auth.GetUserRE(re)
	if !user.HasPerm(auth.PermCampaignsGetAll) && !user.HasPerm(auth.PermCampaignsGet) {
		return apperr.Forbidden("Campaign access is required.")
	}
	if a.cfg.Privacy.DisableTracking || !a.cfg.Privacy.IndividualTracking {
		return apperr.BadRequest("Individual tracking is required for campaign insights.")
	}
	re.Response.Header().Set("Cache-Control", "no-store")
	if queryParam(re, "heatmap") != "true" {
		all, lists := user.GetPermittedLists(auth.PermTypeGet | auth.PermTypeManage)
		rows, err := a.core.CampaignPerformance(re.Request.Context(), id, all || user.HasPerm(auth.PermCampaignsGetAll), lists)
		if err != nil {
			return err
		}
		return okJSON(re, rows)
	}
	c, err := a.core.GetCampaign(id, "", "")
	if err != nil {
		return err
	}
	c.RecordID, c.UUID = models.PreviewTrackingRecordID, dummySubscriber.UUID
	funcs := a.manager.TestCampaignTemplateFuncs(&c)
	var urls []string
	indexes := map[string]int{}
	funcs["TrackLink"] = func(raw string, _ ...any) string {
		url := strings.ReplaceAll(raw, "&amp;", "&")
		i, exists := indexes[url]
		if !exists {
			i = len(urls)
			indexes[url] = i
			urls = append(urls, url)
		}
		return fmt.Sprintf("https://heatmap.invalid/%d", i)
	}
	if err := c.CompileTemplate(funcs); err != nil {
		return apperr.BadRequest("Could not compile the email for a heatmap.")
	}
	msg, err := a.manager.NewCampaignMessage(&c, dummySubscriber)
	if err != nil {
		return apperr.BadRequest("Could not render the email for a heatmap.")
	}
	counts, err := a.core.DestinationClicks(re.Request.Context(), id, urls)
	if err != nil {
		return err
	}
	return okJSON(re, map[string]any{"html": string(msg.Body()), "counts": counts})
}
