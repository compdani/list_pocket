package migrations

import (
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(func(app core.App) error {
		for _, stmt := range []string{
			`CREATE TABLE campaign_delivery_alerts (
 id INTEGER PRIMARY KEY AUTOINCREMENT, campaign_id TEXT NOT NULL UNIQUE REFERENCES campaigns(id) ON DELETE CASCADE,
 created TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')))`,
			`CREATE TRIGGER clear_campaign_delivery_alert AFTER UPDATE OF status ON campaigns
 WHEN NEW.status != OLD.status AND OLD.status IN ('paused','cancelled')
 BEGIN DELETE FROM campaign_delivery_alerts WHERE campaign_id=NEW.id; END`,
			`CREATE TABLE campaign_inbox_reads (
 owner TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 campaign_id TEXT NOT NULL REFERENCES campaigns(id) ON DELETE CASCADE,
 token TEXT NOT NULL, PRIMARY KEY(campaign_id,owner))`,
		} {
			if _, err := app.DB().NewQuery(stmt).Execute(); err != nil {
				return err
			}
		}
		return nil
	}, func(app core.App) error {
		for _, stmt := range []string{"DROP TRIGGER IF EXISTS clear_campaign_delivery_alert", "DROP TABLE campaign_delivery_alerts", "DROP TABLE campaign_inbox_reads"} {
			if _, err := app.DB().NewQuery(stmt).Execute(); err != nil {
				return err
			}
		}
		return nil
	})
}
