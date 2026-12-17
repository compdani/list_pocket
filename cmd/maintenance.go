package main

import (
	pbcore "ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/compdani/list_pocket/internal/apperr"
	"log"
	"time"

	"github.com/compdani/list_pocket/internal/pbdb"
)

// GCSubscribers garbage collects (deletes) orphaned or blocklisted subscribers.
func (a *App) GCSubscribers(re *pbcore.RequestEvent) error {
	var (
		typ = pathParam(re, "type")

		n   int
		err error
	)

	switch typ {
	case "blocklisted":
		n, err = a.core.DeleteBlocklistedSubscribers()
	case "orphan":
		n, err = a.core.DeleteOrphanSubscribers()
	default:
		err = apperr.BadRequest(a.i18n.T("globals.messages.invalidData"))
	}

	if err != nil {
		return err
	}

	return okJSON(re, struct {
		Count int `json:"count"`
	}{n})
}

// GCSubscriptions garbage collects (deletes) orphaned or blocklisted subscribers.
func (a *App) GCSubscriptions(re *pbcore.RequestEvent) error {
	// Validate the date.
	t, err := time.Parse(time.RFC3339, re.Request.FormValue("before_date"))
	if err != nil {
		return apperr.BadRequest(a.i18n.T("globals.messages.invalidData"))
	}

	// Delete unconfirmed subscriptions from the DB in bulk.
	n, err := a.core.DeleteUnconfirmedSubscriptions(t)
	if err != nil {
		return err
	}

	return okJSON(re, struct {
		Count int `json:"count"`
	}{n})
}

// GCCampaignAnalytics garbage collects (deletes) campaign analytics.
func (a *App) GCCampaignAnalytics(re *pbcore.RequestEvent) error {

	t, err := time.Parse(time.RFC3339, re.Request.FormValue("before_date"))
	if err != nil {
		return apperr.BadRequest(a.i18n.T("globals.messages.invalidData"))
	}

	switch pathParam(re, "type") {
	case "all":
		if err := a.core.DeleteCampaignViews(t); err != nil {
			return err
		}
		if err := a.core.DeleteCampaignLinkClicks(t); err != nil {
			return err
		}
		err = a.core.DeleteCampaignConversions(t)
	case "conversions":
		err = a.core.DeleteCampaignConversions(t)
	case "views":
		err = a.core.DeleteCampaignViews(t)
	case "clicks":
		err = a.core.DeleteCampaignLinkClicks(t)
	default:
		err = apperr.BadRequest(a.i18n.T("globals.messages.invalidData"))
	}

	if err != nil {
		return err
	}

	return okJSON(re, true)
}

// RunDBVacuum bounds online maintenance. Incremental vacuum only reclaims
// pages on databases already configured with auto_vacuum=INCREMENTAL. The
// checkpoint is PASSIVE: FULL/RESTART/TRUNCATE hold off new writers while
// they wait (up to busy_timeout) for readers, which would stall sends and
// tracking writes behind any long read. journal_size_limit already trims the
// WAL file once a checkpoint lets it reset.
func RunDBVacuum(db *pbdb.DB, lo *log.Logger) {
	for _, query := range []string{"PRAGMA optimize=0x10002", "PRAGMA incremental_vacuum(1000)", "PRAGMA wal_checkpoint(PASSIVE)"} {
		if _, err := db.Exec(query); err != nil {
			lo.Printf("error running %s: %v", query, err)
		}
	}
}
