package migrations

import (
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(func(app core.App) error {
		c, err := app.FindCollectionByNameOrId("campaigns")
		if err != nil {
			return err
		}
		c.Fields.Add(&core.TextField{Name: "subject_b", Max: 5000}, &core.JSONField{Name: "subject_test"})
		if err := app.Save(c); err != nil {
			return err
		}
		l, err := app.FindCollectionByNameOrId("campaign_send_ledger")
		if err != nil {
			return err
		}
		l.Fields.Add(&core.TextField{Name: "subject_variant", Max: 1})
		l.AddIndex("idx_subject_sample", false, "campaign_id,status,created,id", "subject_variant != ''")
		return app.Save(l)
	}, func(app core.App) error {
		l, err := app.FindCollectionByNameOrId("campaign_send_ledger")
		if err != nil {
			return err
		}
		l.RemoveIndex("idx_subject_sample")
		l.Fields.RemoveByName("subject_variant")
		if err := app.Save(l); err != nil {
			return err
		}
		c, err := app.FindCollectionByNameOrId("campaigns")
		if err != nil {
			return err
		}
		c.Fields.RemoveByName("subject_b")
		c.Fields.RemoveByName("subject_test")
		return app.Save(c)
	})
}
