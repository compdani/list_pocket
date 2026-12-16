package migrations

import m "ganigeorgiev.com/pocketbase/pocketbase/migrations"

func init() {
	// Older versions of 67 silently ignored a NULL deadline on populated databases.
	// Never rotate an existing key or extend its grace period.
	m.Register(ensureSubscriberLinkKey, nil)
}
