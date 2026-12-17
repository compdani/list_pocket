package migrations

import (
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(func(app core.App) error {
		campaigns, err := app.FindCollectionByNameOrId("campaigns")
		if err != nil {
			return err
		}
		campaigns.Fields.Add(&core.TextField{Name: "engagement"})
		if err := app.Save(campaigns); err != nil {
			return err
		}
		users, err := app.FindCollectionByNameOrId("users")
		if err != nil {
			return err
		}
		segments := core.NewBaseCollection("audience_segments")
		segments.Fields.Add(&core.RelationField{Name: "owner", CollectionId: users.Id, Required: true, CascadeDelete: true, MaxSelect: 1},
			&core.TextField{Name: "name", Required: true, Max: 100}, &core.JSONField{Name: "rules", Required: true})
		segments.AddIndex("idx_owner_segment_name", true, "owner,name COLLATE NOCASE", "")
		return app.Save(segments)
	}, func(app core.App) error {
		col, err := app.FindCollectionByNameOrId("audience_segments")
		if err != nil {
			return err
		}
		if err := app.Delete(col); err != nil {
			return err
		}
		campaigns, err := app.FindCollectionByNameOrId("campaigns")
		if err != nil {
			return err
		}
		campaigns.Fields.RemoveByName("engagement")
		return app.Save(campaigns)
	})
}
