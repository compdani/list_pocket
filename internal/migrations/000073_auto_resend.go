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
		col.Fields.Add(&core.NumberField{Name: "resend_days", OnlyInt: true}, &core.TextField{Name: "resend_subject", Max: 5000})
		return app.Save(col)
	}, func(app core.App) error {
		col, err := app.FindCollectionByNameOrId("campaigns")
		if err != nil {
			return err
		}
		col.Fields.RemoveByName("resend_days")
		col.Fields.RemoveByName("resend_subject")
		return app.Save(col)
	})
}
