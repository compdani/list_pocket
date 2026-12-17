package migrations

import (
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(func(app core.App) error {
		for _, stmt := range []string{
			`CREATE TABLE campaign_organizers (
 owner TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 campaign_id TEXT NOT NULL REFERENCES campaigns(id) ON DELETE CASCADE,
 folder TEXT NOT NULL DEFAULT '', favorite INTEGER NOT NULL DEFAULT 0,
 PRIMARY KEY(owner,campaign_id))`,
			`CREATE INDEX organizers_campaign ON campaign_organizers(campaign_id)`,
			`CREATE TABLE campaign_notes (campaign_id TEXT PRIMARY KEY REFERENCES campaigns(id) ON DELETE CASCADE, note TEXT NOT NULL)`,
			`CREATE TABLE campaign_versions (id INTEGER PRIMARY KEY AUTOINCREMENT,
 campaign_id TEXT NOT NULL REFERENCES campaigns(id) ON DELETE CASCADE,
 captured TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')), content TEXT NOT NULL)`,
			`CREATE INDEX versions_campaign ON campaign_versions(campaign_id,id)`,
			`CREATE TABLE campaign_presets (id INTEGER PRIMARY KEY AUTOINCREMENT,
 owner TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 name TEXT NOT NULL COLLATE NOCASE, content TEXT NOT NULL, UNIQUE(owner,name))`,
		} {
			if _, err := app.DB().NewQuery(stmt).Execute(); err != nil {
				return err
			}
		}
		return nil
	}, func(app core.App) error {
		for _, table := range []string{"campaign_presets", "campaign_versions", "campaign_notes", "campaign_organizers"} {
			if _, err := app.DB().NewQuery("DROP TABLE " + table).Execute(); err != nil {
				return err
			}
		}
		return nil
	})
}
