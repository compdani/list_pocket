package migrations

import (
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(func(app core.App) error {
		_, err := app.DB().NewQuery(`CREATE TABLE campaign_conversions(
 campaign_id TEXT NOT NULL REFERENCES campaigns(id) ON DELETE CASCADE,
 subscriber_id TEXT NOT NULL REFERENCES subscribers(id) ON DELETE CASCADE,
 event_id TEXT NOT NULL, goal TEXT NOT NULL, amount_cents INTEGER NOT NULL, currency TEXT NOT NULL,
 created TEXT NOT NULL DEFAULT(strftime('%Y-%m-%dT%H:%M:%fZ','now')),
 PRIMARY KEY(campaign_id,event_id))`).Execute()
		if err != nil {
			return err
		}
		_, err = app.DB().NewQuery("CREATE INDEX conversion_subscriber ON campaign_conversions(subscriber_id)").Execute()
		return err
	}, func(app core.App) error {
		_, err := app.DB().NewQuery("DROP TABLE campaign_conversions").Execute()
		return err
	})
}
