package migrations

import (
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(func(app core.App) error {
		col, err := app.FindCollectionByNameOrId("campaign_send_ledger")
		if err != nil {
			return err
		}
		// The claim index also covers campaign_id, status lookups.
		col.RemoveIndex("idx_campaign_ledger_campaign_status")
		if err := app.Save(col); err != nil {
			return err
		}
		_, err = app.DB().NewQuery(`CREATE TABLE IF NOT EXISTS campaign_ledger_backfills (
			campaign_id TEXT PRIMARY KEY NOT NULL REFERENCES campaigns(id) ON DELETE CASCADE
		)`).Execute()
		return err
	}, func(app core.App) error {
		col, err := app.FindCollectionByNameOrId("campaign_send_ledger")
		if err != nil {
			return err
		}
		col.AddIndex("idx_campaign_ledger_campaign_status", false, "campaign_id, status", "")
		if err := app.Save(col); err != nil {
			return err
		}
		_, err = app.DB().NewQuery("DROP TABLE IF EXISTS campaign_ledger_backfills").Execute()
		return err
	})
}
