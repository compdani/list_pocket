package migrations

import (
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(func(app core.App) error {
		col, err := app.FindCollectionByNameOrId("campaigns")
		if err != nil {
			return err
		}
		// Keep the ID if the source is deleted. An empty filter would expand the audience.
		col.Fields.Add(&core.TextField{Name: "non_opener_source"})
		col.AddIndex("idx_campaign_non_opener_source", false, "non_opener_source", "non_opener_source != ''")
		return app.Save(col)
	}, func(app core.App) error {
		col, err := app.FindCollectionByNameOrId("campaigns")
		if err != nil {
			return err
		}
		col.RemoveIndex("idx_campaign_non_opener_source")
		col.Fields.RemoveByName("non_opener_source")
		return app.Save(col)
	})
}
