package migrations

import (
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

// Bound chart queries by both list and date even on long-lived lists.
func init() {
	m.Register(func(app core.App) error {
		col, err := app.FindCollectionByNameOrId("subscriber_lists")
		if err != nil {
			return err
		}
		col.AddIndex("idx_sub_lists_list_created", false, "list_id, created", "")
		col.AddIndex("idx_sub_lists_unsub_updated", false, "list_id, updated", "status = 'unsubscribed'")
		return app.Save(col)
	}, func(app core.App) error {
		col, err := app.FindCollectionByNameOrId("subscriber_lists")
		if err != nil {
			return err
		}
		col.RemoveIndex("idx_sub_lists_list_created")
		col.RemoveIndex("idx_sub_lists_unsub_updated")
		return app.Save(col)
	})
}
