package migrations

import (
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

// A backfill gives all recipients the same created time. Include the tie-breaker
// so a limited claim can stop after the first limit+1 index entries.
func init() {
	m.Register(func(app core.App) error {
		col, err := app.FindCollectionByNameOrId("campaign_send_ledger")
		if err != nil {
			return err
		}
		col.RemoveIndex("idx_campaign_ledger_status_created")
		col.AddIndex("idx_campaign_ledger_claim", false, "campaign_id, status, created, id", "")
		col.AddIndex("idx_campaign_ledger_retention", false, "campaign_id, updated", "status IN ('sent','skipped')")
		return app.Save(col)
	}, func(app core.App) error {
		col, err := app.FindCollectionByNameOrId("campaign_send_ledger")
		if err != nil {
			return err
		}
		col.RemoveIndex("idx_campaign_ledger_claim")
		col.RemoveIndex("idx_campaign_ledger_retention")
		col.AddIndex("idx_campaign_ledger_status_created", false, "campaign_id, status, created", "")
		return app.Save(col)
	})
}
