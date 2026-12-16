package migrations

import (
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/tests"
	"github.com/compdani/list_pocket/internal/subscriberlinks"
)

func TestSubscriberLinkKeyUpgrade(t *testing.T) {
	app, err := tests.NewTestApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer app.Cleanup()
	exec := func(sql string) {
		t.Helper()
		if _, err := app.DB().NewQuery(sql).Execute(); err != nil {
			t.Fatal(err)
		}
	}
	type keyRow struct {
		Secret   string `db:"secret"`
		Deadline int64  `db:"deadline"`
	}
	read := func() keyRow {
		t.Helper()
		var row keyRow
		if err := app.DB().NewQuery("SELECT secret, deadline FROM subscriber_link_keys WHERE id=1").One(&row); err != nil {
			t.Fatal(err)
		}
		if len(row.Secret) != 64 {
			t.Fatal("missing or truncated signing key")
		}
		return row
	}
	fresh := read()
	if fresh.Deadline != 0 {
		t.Fatal("fresh install allows unsigned links")
	}
	exec("INSERT INTO subscribers (id, uuid, email, status) VALUES ('sub_a', 'u-a', 'a@example.org', 'enabled')")
	if err := ensureSubscriberLinkKey(app); err != nil || read() != fresh {
		t.Fatalf("repair of healthy database changed key or deadline: %v", err)
	}

	// Simulate a populated database that already recorded migration 67.
	exec("DELETE FROM subscriber_link_keys")
	exec("DELETE FROM _migrations WHERE file = '000071_repair_subscriber_link_key.go'")
	start := time.Now().Add(90 * 24 * time.Hour).Unix()
	if err := app.RunAppMigrations(); err != nil {
		t.Fatal(err)
	}
	repaired := read()
	if repaired.Deadline < start || repaired.Deadline > time.Now().Add(90*24*time.Hour).Unix() {
		t.Fatalf("unexpected upgrade deadline %d", repaired.Deadline)
	}
	if _, err := subscriberlinks.Load(app, "https://example.org", false); err != nil {
		t.Fatal(err)
	}
	exec("UPDATE subscriber_link_keys SET deadline=1")
	if err := ensureSubscriberLinkKey(app); err != nil {
		t.Fatal(err)
	}
	if got := read(); got.Secret != repaired.Secret || got.Deadline != 1 {
		t.Fatal("repair rotated key or reopened expired grace period")
	}
}
