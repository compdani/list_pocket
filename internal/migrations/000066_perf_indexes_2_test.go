package migrations

import (
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/tests"

	"github.com/compdani/list_pocket/internal/phoneutil"
)

func TestPerfIndexes2Migration(t *testing.T) {
	app, err := tests.NewTestApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer app.Cleanup()

	names := []string{}
	for _, ix := range perfRawIndexes2 {
		names = append(names, ix.name)
	}
	for _, ix := range perfIndexes2 {
		names = append(names, ix.name)
	}
	count := func(name string) int {
		var n int
		_ = app.DB().NewQuery("SELECT COUNT(*) FROM sqlite_master WHERE type = 'index' AND name = {:n}").
			Bind(map[string]any{"n": name}).Row(&n)
		return n
	}
	for _, name := range names {
		if count(name) != 1 {
			t.Fatalf("index %s missing after up", name)
		}
	}

	plan := func(q string) string {
		var rows []struct {
			Detail string `db:"detail"`
		}
		if err := app.DB().NewQuery("EXPLAIN QUERY PLAN " + q).All(&rows); err != nil {
			t.Fatal(err)
		}
		out := ""
		for _, r := range rows {
			out += r.Detail + "\n"
		}
		return out
	}
	if p := plan(`SELECT id FROM inbound_spam_rules WHERE (type = 'sender' AND LOWER(value) = 'a@b.c') OR (type = 'domain' AND LOWER(value) = 'b.c')`); !strings.Contains(p, "idx_spam_rules_type_lower_value") {
		t.Fatalf("spam rule lookup does not use the expression index:\n%s", p)
	}
	if p := plan(`SELECT rowid FROM subscribers WHERE lower(email) = 'a@b.c'`); !strings.Contains(p, "idx_subs_lower_email") {
		t.Fatalf("inbound email match does not use the lower(email) index:\n%s", p)
	}
	if p := plan(`SELECT rowid FROM subscribers s WHERE ` + phoneutil.SubscriberDigitsSQL + ` = '15551234567'`); !strings.Contains(p, "idx_subs_phone_digits") {
		t.Fatalf("phone digit match does not use the expression index:\n%s", p)
	}
	if p := plan(`SELECT rowid FROM subscribers s WHERE ` + phoneutil.SubscriberLast10SQL + ` = '5551234567' AND length(` + phoneutil.SubscriberDigitsSQL + `) >= 10`); !strings.Contains(p, "idx_subs_phone_last10") {
		t.Fatalf("phone last-10 match does not use the expression index:\n%s", p)
	}
	if p := plan(`SELECT id FROM channel_events ce WHERE ce.address != '' AND ce.campaign = ''`); !strings.Contains(p, "idx_channel_events_direct_occurred") {
		t.Fatalf("direct channel events do not use the partial index:\n%s", p)
	}
	if p := plan(`SELECT id FROM inbound_email_replies e WHERE e.spam_status = '' ORDER BY e.received_at DESC LIMIT 50`); strings.Contains(p, "TEMP B-TREE") {
		t.Fatalf("inbox default view sorts with a temp b-tree:\n%s", p)
	}
}
