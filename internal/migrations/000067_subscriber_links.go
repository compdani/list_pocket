package migrations

import (
	"crypto/rand"
	"encoding/hex"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(func(app core.App) error {
		// No collection API or settings export for the signing secret. The grace
		// deadline is fixed on upgrade and cannot slide forward on every reboot.
		if _, err := app.DB().NewQuery(`CREATE TABLE IF NOT EXISTS subscriber_link_keys (
   id INTEGER PRIMARY KEY CHECK(id=1), secret TEXT NOT NULL, deadline INTEGER NOT NULL
  )`).Execute(); err != nil {
			return err
		}
		key := make([]byte, 32)
		if _, err := rand.Read(key); err != nil {
			return err
		}
		_, err := app.DB().NewQuery(`INSERT OR IGNORE INTO subscriber_link_keys(id,secret,deadline)
   SELECT 1,{:secret},CASE WHEN EXISTS(SELECT 1 FROM subscribers) THEN unixepoch('+90 days') ELSE 0 END`).Bind(map[string]any{"secret": hex.EncodeToString(key)}).Execute()
		return err
	}, nil)
}
