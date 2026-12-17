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
		col.Fields.Add(&core.JSONField{Name: "activity_rules"})
		return app.Save(col)
	}, func(app core.App) error {
		col, err := app.FindCollectionByNameOrId("campaigns")
		if err != nil {
			return err
		}
		col.Fields.RemoveByName("activity_rules")
		return app.Save(col)
	})
}
