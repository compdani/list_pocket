package migrations

import (
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	change := func(app core.App, add bool) error {
		col, err := app.FindCollectionByNameOrId("pictures")
		if err != nil {
			return err
		}
		if add {
			col.Fields.Add(&core.JSONField{Name: "tags", MaxSize: 16384})
		} else {
			col.Fields.RemoveByName("tags")
		}
		return app.Save(col)
	}
	m.Register(func(app core.App) error { return change(app, true) }, func(app core.App) error { return change(app, false) })
}
