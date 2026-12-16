package migrations

import (
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() { m.Register(grantCampaignSend, nil) }

// Backfill once. After migration managers can be explicitly restricted to drafts.
func grantCampaignSend(app core.App) error {
	_, err := app.DB().NewQuery(`UPDATE roles SET permissions=json_insert(permissions,'$[#]','campaigns:send')
 WHERE type='user' AND json_valid(permissions) AND json_type(permissions)='array'
 AND EXISTS (SELECT 1 FROM json_each(permissions) WHERE value IN ('campaigns:manage','campaigns:manage_all'))
 AND NOT EXISTS (SELECT 1 FROM json_each(permissions) WHERE value='campaigns:send')`).Execute()
	return err
}
