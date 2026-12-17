package migrations

import (
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(func(app core.App) error {
		for _, stmt := range []string{
			`CREATE TABLE campaign_reviews(campaign_id TEXT PRIMARY KEY REFERENCES campaigns(id) ON DELETE CASCADE,
 state TEXT NOT NULL DEFAULT '', required INTEGER NOT NULL DEFAULT 0, requester TEXT NOT NULL DEFAULT '', revision INTEGER NOT NULL DEFAULT 0)`,
			`CREATE TABLE campaign_review_events(id INTEGER PRIMARY KEY AUTOINCREMENT,campaign_id TEXT NOT NULL REFERENCES campaigns(id) ON DELETE CASCADE,
 author TEXT NOT NULL, action TEXT NOT NULL, comment TEXT NOT NULL, created TEXT NOT NULL DEFAULT(strftime('%Y-%m-%dT%H:%M:%fZ','now')))`,
			`CREATE INDEX review_events_campaign ON campaign_review_events(campaign_id,id)`,
		} {
			if _, err := app.DB().NewQuery(stmt).Execute(); err != nil {
				return err
			}
		}
		return nil
	}, func(app core.App) error {
		if _, err := app.DB().NewQuery("DROP TABLE campaign_review_events").Execute(); err != nil {
			return err
		}
		_, err := app.DB().NewQuery("DROP TABLE campaign_reviews").Execute()
		return err
	})
}
