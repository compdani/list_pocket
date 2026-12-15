package main

import (
	"errors"
	"ganigeorgiev.com/pocketbase/pocketbase"
	"strings"
	"testing"

	"github.com/compdani/list_pocket/models"
)

func TestDeliverySettingsRefreshAfterSave(t *testing.T) {
	a := chatProvidersTestApp(t)
	bindDeliverySettings(a.pb)
	for _, item := range []struct {
		raw  string
		rate int
	}{
		{`{"send_limits":{"max_messages_per_second":7}}`, 7},
		{`{"send_limits":{"max_messages_per_second":12}}`, 12},
	} {
		if err := a.upsertTypedSettingsRecord(models.ListPocketSettingsTypeTextMessaging, item.raw); err != nil {
			t.Fatal(err)
		}
		if got := deliverySMS(a.pb).SendLimits.MaxMessagesPerSecond; got != item.rate {
			t.Fatalf("cached rate %d, want %d", got, item.rate)
		}
	}
}

func TestMigratedLedgerClaimPlan(t *testing.T) {
	a := chatProvidersTestApp(t)
	var redundant int
	if err := a.pb.DB().NewQuery(`SELECT COUNT(*) FROM sqlite_master WHERE type='index' AND name='idx_campaign_ledger_campaign_status'`).Row(&redundant); err != nil || redundant != 0 {
		t.Fatalf("redundant ledger index count %d: %v", redundant, err)
	}
	var rows []struct {
		Detail string `db:"detail"`
	}
	if err := a.pb.DB().NewQuery(`EXPLAIN QUERY PLAN SELECT rowid FROM campaign_send_ledger
	WHERE campaign_id='test' AND status='pending' ORDER BY created,id LIMIT 101`).All(&rows); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, row := range rows {
		if strings.Contains(row.Detail, "TEMP B-TREE") {
			t.Fatal(row.Detail)
		}
		found = found || strings.Contains(row.Detail, "idx_campaign_ledger_claim")
	}
	if !found {
		t.Fatalf("claim index missing from plan: %v", rows)
	}
}

func TestTransientDeliveryReadIsNotCached(t *testing.T) {
	pb := pocketbase.NewWithConfig(pocketbase.Config{DefaultDataDir: t.TempDir()})
	calls := 0
	read := func(*pocketbase.PocketBase) (int, error) {
		calls++
		if calls == 1 {
			return 0, errors.New("busy")
		}
		return 7, nil
	}
	for _, want := range []int{0, 7, 7} {
		if got := deliverySettings(pb, "test", read); got != want {
			t.Fatalf("got %d, want %d", got, want)
		}
	}
	if calls != 2 {
		t.Fatalf("read %d times", calls)
	}
}
