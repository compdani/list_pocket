package campaignledger

import (
	"context"
	"database/sql"
	"fmt"
	"testing"
	"time"

	"github.com/compdani/list_pocket/internal/pbdb"
	"github.com/compdani/list_pocket/models"
	"github.com/jmoiron/sqlx"
	_ "modernc.org/sqlite"
)

func TestPlaceholders(t *testing.T) {
	t.Parallel()
	if got := placeholders(0); got != "" {
		t.Fatalf("placeholders(0) = %q, want empty", got)
	}
	if got := placeholders(1); got != "?" {
		t.Fatalf("placeholders(1) = %q", got)
	}
	if got := placeholders(3); got != "?,?,?" {
		t.Fatalf("placeholders(3) = %q", got)
	}
}

func TestMarkSentRollbackInflight(t *testing.T) {
	db := newTestLedgerDB(t)
	campRec := "camp_rec_1"
	subRec := "sub_rec_1"
	mustExec(t, db, `INSERT INTO campaigns (id, type, status, to_send, sent) VALUES (?, 'broadcast', 'running', 0, 0)`, campRec)
	mustExec(t, db, `INSERT INTO subscribers (id, uuid, email, status) VALUES (?, 'u1', 'a@b.c', 'enabled')`, subRec)
	mustExec(t, db, `INSERT INTO campaign_send_ledger (id, campaign_id, subscriber_id, status, created, updated) VALUES ('l1', ?, ?, 'inflight', '2026-01-01', '2026-01-01')`, campRec, subRec)

	if err := MarkSent(db, campRec, subRec); err != nil {
		t.Fatal(err)
	}
	var st string
	mustGet(t, db, &st, `SELECT status FROM campaign_send_ledger WHERE campaign_id = ? AND subscriber_id = ?`, campRec, subRec)
	if st != "sent" {
		t.Fatalf("status after MarkSent: %q", st)
	}

	mustExec(t, db, `UPDATE campaign_send_ledger SET status = 'inflight' WHERE campaign_id = ? AND subscriber_id = ?`, campRec, subRec)
	if err := RollbackInflight(db, campRec, subRec); err != nil {
		t.Fatal(err)
	}
	mustGet(t, db, &st, `SELECT status FROM campaign_send_ledger WHERE campaign_id = ? AND subscriber_id = ?`, campRec, subRec)
	if st != "pending" {
		t.Fatalf("status after RollbackInflight: %q", st)
	}
}

func TestMarkSentOnlyInflight(t *testing.T) {
	db := newTestLedgerDB(t)
	campRec := "camp_rec_1"
	subRec := "sub_rec_1"
	mustExec(t, db, `INSERT INTO campaigns (id, type, status) VALUES (?, 'broadcast', 'running')`, campRec)
	mustExec(t, db, `INSERT INTO subscribers (id, uuid, email, status) VALUES (?, 'u1', 'a@b.c', 'enabled')`, subRec)
	mustExec(t, db, `INSERT INTO campaign_send_ledger (id, campaign_id, subscriber_id, status, created, updated) VALUES ('l1', ?, ?, 'pending', '2026-01-01', '2026-01-01')`, campRec, subRec)

	if err := MarkSent(db, campRec, subRec); err != nil {
		t.Fatal(err)
	}
	var st string
	mustGet(t, db, &st, `SELECT status FROM campaign_send_ledger WHERE campaign_id = ? AND subscriber_id = ?`, campRec, subRec)
	if st != "pending" {
		t.Fatalf("MarkSent should not update non-inflight row; got status %q", st)
	}
}

func TestMarkSkippedInflight(t *testing.T) {
	db := newTestLedgerDB(t)
	campRec := "camp_rec_1"
	subRec := "sub_rec_1"
	mustExec(t, db, `INSERT INTO campaigns (id, type, status, to_send, sent) VALUES (?, 'broadcast', 'running', 0, 0)`, campRec)
	mustExec(t, db, `INSERT INTO subscribers (id, uuid, email, status) VALUES (?, 'u1', 'a@b.c', 'enabled')`, subRec)
	mustExec(t, db, `INSERT INTO campaign_send_ledger (id, campaign_id, subscriber_id, status, created, updated) VALUES ('l1', ?, ?, 'inflight', '2026-01-01', '2026-01-01')`, campRec, subRec)

	if err := MarkSkipped(db, campRec, subRec); err != nil {
		t.Fatal(err)
	}
	var st string
	mustGet(t, db, &st, `SELECT status FROM campaign_send_ledger WHERE campaign_id = ? AND subscriber_id = ?`, campRec, subRec)
	if st != "skipped" {
		t.Fatalf("status after MarkSkipped: %q", st)
	}

	stats, err := RecoveryStats(db, campRec)
	if err != nil {
		t.Fatal(err)
	}
	if stats.Skipped != 1 || stats.Inflight != 0 || stats.Sent != 0 {
		t.Fatalf("unexpected stats after skip: %+v", stats)
	}
}

func TestMarkSkippedOnlyInflight(t *testing.T) {
	db := newTestLedgerDB(t)
	campRec := "camp_rec_1"
	subRec := "sub_rec_1"
	mustExec(t, db, `INSERT INTO campaigns (id, type, status) VALUES (?, 'broadcast', 'running')`, campRec)
	mustExec(t, db, `INSERT INTO subscribers (id, uuid, email, status) VALUES (?, 'u1', 'a@b.c', 'enabled')`, subRec)
	mustExec(t, db, `INSERT INTO campaign_send_ledger (id, campaign_id, subscriber_id, status, created, updated) VALUES ('l1', ?, ?, 'sent', '2026-01-01', '2026-01-01')`, campRec, subRec)

	if err := MarkSkipped(db, campRec, subRec); err != nil {
		t.Fatal(err)
	}
	var st string
	mustGet(t, db, &st, `SELECT status FROM campaign_send_ledger WHERE campaign_id = ? AND subscriber_id = ?`, campRec, subRec)
	if st != "sent" {
		t.Fatalf("MarkSkipped should not update already-sent row; got status %q", st)
	}
}

func TestFinalizeCampaignStats(t *testing.T) {
	db := newTestLedgerDB(t)
	campRec := "camp_rec_1"
	var campRowID int
	mustExec(t, db, `INSERT INTO campaigns (id, type, status, to_send, sent) VALUES (?, 'broadcast', 'running', 99, 99)`, campRec)
	mustGet(t, db, &campRowID, `SELECT rowid FROM campaigns WHERE id = ?`, campRec)

	sub1 := "sub_1"
	sub2 := "sub_2"
	mustExec(t, db, `INSERT INTO subscribers (id, uuid, email, status) VALUES (?, 'u1', 'a@b.c', 'enabled')`, sub1)
	mustExec(t, db, `INSERT INTO subscribers (id, uuid, email, status) VALUES (?, 'u2', 'b@b.c', 'enabled')`, sub2)

	sub3 := "sub_3"
	mustExec(t, db, `INSERT INTO subscribers (id, uuid, email, status) VALUES (?, 'u3', 'c@b.c', 'enabled')`, sub3)

	mustExec(t, db, `INSERT INTO campaign_send_ledger (id, campaign_id, subscriber_id, status, created, updated) VALUES ('l1', ?, ?, 'sent', '2026-01-01', '2026-01-01')`, campRec, sub1)
	mustExec(t, db, `INSERT INTO campaign_send_ledger (id, campaign_id, subscriber_id, status, created, updated) VALUES ('l2', ?, ?, 'pending', '2026-01-01', '2026-01-01')`, campRec, sub2)
	mustExec(t, db, `INSERT INTO campaign_send_ledger (id, campaign_id, subscriber_id, status, created, updated) VALUES ('l3', ?, ?, 'inflight', '2026-01-01', '2026-01-01')`, campRec, sub3)

	sub4 := "sub_4"
	mustExec(t, db, `INSERT INTO subscribers (id, uuid, email, status) VALUES (?, 'u4', 'd@b.c', 'enabled')`, sub4)
	mustExec(t, db, `INSERT INTO campaign_send_ledger (id, campaign_id, subscriber_id, status, created, updated) VALUES ('l4', ?, ?, 'skipped', '2026-01-01', '2026-01-01')`, campRec, sub4)

	if err := FinalizeCampaignStats(db, campRowID, campRec); err != nil {
		t.Fatal(err)
	}
	var toSend, sent int
	mustGet(t, db, &toSend, `SELECT to_send FROM campaigns WHERE rowid = ?`, campRowID)
	mustGet(t, db, &sent, `SELECT sent FROM campaigns WHERE rowid = ?`, campRowID)
	if toSend != 4 || sent != 2 {
		t.Fatalf("FinalizeCampaignStats: to_send=%d sent=%d, want to_send=4 sent=2 (sent+skipped)", toSend, sent)
	}
}

func TestSyncToSendFromLedger(t *testing.T) {
	db := newTestLedgerDB(t)
	campRec := "camp_rec_1"
	var campRowID int
	mustExec(t, db, `INSERT INTO campaigns (id, type, status, to_send, sent) VALUES (?, 'broadcast', 'running', 0, 0)`, campRec)
	mustGet(t, db, &campRowID, `SELECT rowid FROM campaigns WHERE id = ?`, campRec)
	sub1 := "sub_1"
	mustExec(t, db, `INSERT INTO subscribers (id, uuid, email, status) VALUES (?, 'u1', 'a@b.c', 'enabled')`, sub1)
	mustExec(t, db, `INSERT INTO campaign_send_ledger (id, campaign_id, subscriber_id, status, created, updated) VALUES ('l1', ?, ?, 'pending', '2026-01-01', '2026-01-01')`, campRec, sub1)

	if err := SyncToSendFromLedger(db, campRowID, campRec); err != nil {
		t.Fatal(err)
	}
	var toSend int
	mustGet(t, db, &toSend, `SELECT to_send FROM campaigns WHERE rowid = ?`, campRowID)
	if toSend != 1 {
		t.Fatalf("to_send = %d, want 1", toSend)
	}
}

func TestSyncToSendFromLedgerNoLedgerRows(t *testing.T) {
	db := newTestLedgerDB(t)
	campRec := "camp_rec_1"
	var campRowID int
	mustExec(t, db, `INSERT INTO campaigns (id, type, status, to_send, sent) VALUES (?, 'broadcast', 'running', 5, 0)`, campRec)
	mustGet(t, db, &campRowID, `SELECT rowid FROM campaigns WHERE id = ?`, campRec)

	if err := SyncToSendFromLedger(db, campRowID, campRec); err != nil {
		t.Fatal(err)
	}
	var toSend int
	mustGet(t, db, &toSend, `SELECT to_send FROM campaigns WHERE rowid = ?`, campRowID)
	if toSend != 5 {
		t.Fatalf("to_send unchanged when no ledger: got %d", toSend)
	}
}

func TestCleanupSentOlderThan(t *testing.T) {
	pbdbDB := newTestLedgerPBDB(t)
	campRec := "camp_finished"
	var campRowID int
	mustExec(t, pbdbDB, `INSERT INTO campaigns (id, type, status, to_send, sent) VALUES (?, 'broadcast', 'finished', 0, 0)`, campRec)
	mustGet(t, pbdbDB, &campRowID, `SELECT rowid FROM campaigns WHERE id = ?`, campRec)

	mustExec(t, pbdbDB, `INSERT INTO subscribers (id, uuid, email, status) VALUES ('s1', 'u1', 'a@b.c', 'enabled')`)
	mustExec(t, pbdbDB, `INSERT INTO subscribers (id, uuid, email, status) VALUES ('s2', 'u2', 'b@b.c', 'enabled')`)
	mustExec(t, pbdbDB, `INSERT INTO campaign_send_ledger (id, campaign_id, subscriber_id, status, created, updated) VALUES ('l1', ?, 's1', 'sent', '2026-01-01', '2026-01-01')`, campRec)
	mustExec(t, pbdbDB, `INSERT INTO campaign_send_ledger (id, campaign_id, subscriber_id, status, created, updated) VALUES ('l2', ?, 's2', 'sent', '2026-01-02', '2026-01-02')`, campRec)

	deleted, reconciled, err := CleanupSentOlderThan(pbdbDB, time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if deleted != 2 {
		t.Fatalf("deleted=%d, want 2", deleted)
	}
	if reconciled != 1 {
		t.Fatalf("reconciled=%d, want 1", reconciled)
	}

	var toSend, sent, remaining int
	mustGet(t, pbdbDB, &toSend, `SELECT to_send FROM campaigns WHERE rowid = ?`, campRowID)
	mustGet(t, pbdbDB, &sent, `SELECT sent FROM campaigns WHERE rowid = ?`, campRowID)
	mustGet(t, pbdbDB, &remaining, `SELECT COUNT(1) FROM campaign_send_ledger WHERE campaign_id = ?`, campRec)
	if toSend != 2 || sent != 2 {
		t.Fatalf("campaign stats after cleanup: to_send=%d sent=%d, want 2/2", toSend, sent)
	}
	if remaining != 0 {
		t.Fatalf("remaining ledger rows=%d, want 0", remaining)
	}
}

func TestCleanupSentOlderThanDeletesSkipped(t *testing.T) {
	pbdbDB := newTestLedgerPBDB(t)
	campRec := "camp_finished"
	var campRowID int
	mustExec(t, pbdbDB, `INSERT INTO campaigns (id, type, status, to_send, sent) VALUES (?, 'broadcast', 'finished', 0, 0)`, campRec)
	mustGet(t, pbdbDB, &campRowID, `SELECT rowid FROM campaigns WHERE id = ?`, campRec)

	mustExec(t, pbdbDB, `INSERT INTO subscribers (id, uuid, email, status) VALUES ('s1', 'u1', 'a@b.c', 'enabled')`)
	mustExec(t, pbdbDB, `INSERT INTO subscribers (id, uuid, email, status) VALUES ('s2', 'u2', 'b@b.c', 'enabled')`)
	mustExec(t, pbdbDB, `INSERT INTO campaign_send_ledger (id, campaign_id, subscriber_id, status, created, updated) VALUES ('l1', ?, 's1', 'sent', '2026-01-01', '2026-01-01')`, campRec)
	mustExec(t, pbdbDB, `INSERT INTO campaign_send_ledger (id, campaign_id, subscriber_id, status, created, updated) VALUES ('l2', ?, 's2', 'skipped', '2026-01-01', '2026-01-01')`, campRec)

	deleted, reconciled, err := CleanupSentOlderThan(pbdbDB, time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if deleted != 2 {
		t.Fatalf("deleted=%d, want 2", deleted)
	}
	if reconciled != 1 {
		t.Fatalf("reconciled=%d, want 1", reconciled)
	}

	var toSend, sent, remaining int
	mustGet(t, pbdbDB, &toSend, `SELECT to_send FROM campaigns WHERE rowid = ?`, campRowID)
	mustGet(t, pbdbDB, &sent, `SELECT sent FROM campaigns WHERE rowid = ?`, campRowID)
	mustGet(t, pbdbDB, &remaining, `SELECT COUNT(1) FROM campaign_send_ledger WHERE campaign_id = ?`, campRec)
	if toSend != 2 || sent != 2 {
		t.Fatalf("campaign stats after cleanup: to_send=%d sent=%d, want 2/2", toSend, sent)
	}
	if remaining != 0 {
		t.Fatalf("remaining ledger rows=%d, want 0", remaining)
	}
}

func TestSkipPendingSMSForSubscribers(t *testing.T) {
	db := newTestLedgerDB(t)
	mustExec(t, db, `INSERT INTO campaigns (id, type, status, messenger) VALUES ('quo_a', 'broadcast', 'running', 'quo')`)
	mustExec(t, db, `INSERT INTO campaigns (id, type, status, messenger) VALUES ('quo_b', 'broadcast', 'running', 'quo')`)
	mustExec(t, db, `INSERT INTO campaigns (id, type, status, messenger) VALUES ('quo_c', 'broadcast', 'running', 'quo')`)
	mustExec(t, db, `INSERT INTO campaigns (id, type, status, messenger) VALUES ('email_a', 'broadcast', 'running', 'email')`)
	mustExec(t, db, `INSERT INTO subscribers (id, uuid, email, status) VALUES ('sub_a', 'u-a', 'a@b.c', 'enabled')`)
	mustExec(t, db, `INSERT INTO subscribers (id, uuid, email, status) VALUES ('sub_other', 'u-o', 'o@b.c', 'enabled')`)

	mustExec(t, db, `INSERT INTO campaign_send_ledger (id, campaign_id, subscriber_id, status, created, updated) VALUES ('l1', 'quo_a', 'sub_a', 'pending', '2026-01-01', '2026-01-01')`)
	mustExec(t, db, `INSERT INTO campaign_send_ledger (id, campaign_id, subscriber_id, status, created, updated) VALUES ('l2', 'quo_b', 'sub_a', 'inflight', '2026-01-01', '2026-01-01')`)
	mustExec(t, db, `INSERT INTO campaign_send_ledger (id, campaign_id, subscriber_id, status, created, updated) VALUES ('l3', 'email_a', 'sub_a', 'pending', '2026-01-01', '2026-01-01')`)
	mustExec(t, db, `INSERT INTO campaign_send_ledger (id, campaign_id, subscriber_id, status, created, updated) VALUES ('l4', 'quo_a', 'sub_other', 'pending', '2026-01-01', '2026-01-01')`)
	mustExec(t, db, `INSERT INTO campaign_send_ledger (id, campaign_id, subscriber_id, status, created, updated) VALUES ('l5', 'quo_c', 'sub_a', 'sent', '2026-01-01', '2026-01-01')`)

	n, err := SkipPendingSMSForSubscribers(db, []string{"sub_a", "sub_a", "  "})
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("skipped %d rows, want 1 pending Quo row", n)
	}

	assertStatus := func(id, want string) {
		t.Helper()
		var st string
		mustGet(t, db, &st, `SELECT status FROM campaign_send_ledger WHERE id = ?`, id)
		if st != want {
			t.Fatalf("ledger %s status = %q, want %q", id, st, want)
		}
	}
	assertStatus("l1", "skipped")
	assertStatus("l2", "inflight")
	assertStatus("l3", "pending")
	assertStatus("l4", "pending")
	assertStatus("l5", "sent")
}

func TestCleanupSentOlderThanSkipsRunningAndPending(t *testing.T) {
	pbdbDB := newTestLedgerPBDB(t)
	mustExec(t, pbdbDB, `INSERT INTO campaigns (id, type, status, to_send, sent) VALUES ('camp_running', 'broadcast', 'running', 0, 0)`)
	mustExec(t, pbdbDB, `INSERT INTO campaigns (id, type, status, to_send, sent) VALUES ('camp_finished', 'broadcast', 'finished', 0, 0)`)
	mustExec(t, pbdbDB, `INSERT INTO subscribers (id, uuid, email, status) VALUES ('s1', 'u1', 'a@b.c', 'enabled')`)
	mustExec(t, pbdbDB, `INSERT INTO subscribers (id, uuid, email, status) VALUES ('s2', 'u2', 'b@b.c', 'enabled')`)
	mustExec(t, pbdbDB, `INSERT INTO campaign_send_ledger (id, campaign_id, subscriber_id, status, created, updated) VALUES ('l1', 'camp_running', 's1', 'sent', '2026-01-01', '2026-01-01')`)
	mustExec(t, pbdbDB, `INSERT INTO campaign_send_ledger (id, campaign_id, subscriber_id, status, created, updated) VALUES ('l2', 'camp_finished', 's2', 'pending', '2026-01-01', '2026-01-01')`)

	deleted, reconciled, err := CleanupSentOlderThan(pbdbDB, time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if deleted != 0 {
		t.Fatalf("deleted=%d, want 0", deleted)
	}
	if reconciled != 0 {
		t.Fatalf("reconciled=%d, want 0", reconciled)
	}

	var n int
	mustGet(t, pbdbDB, &n, `SELECT COUNT(1) FROM campaign_send_ledger`)
	if n != 2 {
		t.Fatalf("ledger row count=%d, want 2", n)
	}
}

func TestNextPending(t *testing.T) {
	pbdbDB := newTestLedgerPBDB(t)
	campRec := "camp_rec_1"
	mustExec(t, pbdbDB, `INSERT INTO campaigns (id, type, status) VALUES (?, 'broadcast', 'running')`, campRec)
	ids := []string{"l1", "l2", "l3"}
	for i, sid := range []string{"s1", "s2", "s3"} {
		mustExec(t, pbdbDB, `INSERT INTO subscribers (id, uuid, email, first_name, last_name, name, attribs, status, created, updated) VALUES (?, ?, ?, '', '', '', '', 'enabled', '2026-01-01', '2026-01-01')`, sid, sid, sid+"@t.c")
		mustExec(t, pbdbDB, `INSERT INTO campaign_send_ledger (id, campaign_id, subscriber_id, status, created, updated) VALUES (?, ?, ?, 'pending', '2026-01-01', '2026-01-02')`,
			ids[i], campRec, sid)
	}

	mustExec(t, pbdbDB, "UPDATE campaign_send_ledger SET message_id=id||'@test'")
	rows, hasMore, err := NextPending(pbdbDB, campRec, 2)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if row.MessageID == "" {
			t.Fatal("missing preloaded message ID")
		}
	}
	if !hasMore {
		t.Fatal("expected hasMore true with 3 pending and limit 2")
	}
	if len(rows) != 2 {
		t.Fatalf("len(rows)=%d", len(rows))
	}

	rows2, hasMore2, err := NextPending(pbdbDB, campRec, 2)
	if err != nil {
		t.Fatal(err)
	}
	if hasMore2 {
		t.Fatal("expected hasMore false for last row")
	}
	if len(rows2) != 1 {
		t.Fatalf("second batch len=%d", len(rows2))
	}

	var inflight int
	mustGet(t, pbdbDB, &inflight, `SELECT COUNT(1) FROM campaign_send_ledger WHERE campaign_id = ? AND status = 'inflight'`, campRec)
	if inflight != 3 {
		t.Fatalf("inflight count = %d", inflight)
	}
}

func TestNextPendingEmpty(t *testing.T) {
	pbdbDB := newTestLedgerPBDB(t)
	campRec := "camp_rec_1"
	mustExec(t, pbdbDB, `INSERT INTO campaigns (id, type, status) VALUES (?, 'broadcast', 'running')`, campRec)

	rows, hasMore, err := NextPending(pbdbDB, campRec, 10)
	if err != nil {
		t.Fatal(err)
	}
	if hasMore || len(rows) != 0 {
		t.Fatalf("empty: rows=%d hasMore=%v", len(rows), hasMore)
	}
}

func TestBackfillIfEmpty(t *testing.T) {
	db := newTestLedgerDB(t)
	campRec := "camp_rec_1"
	listRec := "list_rec_1"
	subRec := "sub_rec_1"
	var campRowID int

	mustExec(t, db, `INSERT INTO campaigns (id, type, status, messenger, to_send, sent) VALUES (?, 'broadcast', 'scheduled', 'email', 0, 0)`, campRec)
	mustGet(t, db, &campRowID, `SELECT rowid FROM campaigns WHERE id = ?`, campRec)
	mustExec(t, db, `INSERT INTO lists (id, optin) VALUES (?, 'single')`, listRec)
	mustExec(t, db, `INSERT INTO subscribers (id, uuid, email, status) VALUES (?, 'u1', 'a@b.c', 'enabled')`, subRec)
	mustExec(t, db, `INSERT INTO campaign_lists (campaign_id, list_id) VALUES (?, ?)`, campRec, listRec)
	mustExec(t, db, `INSERT INTO subscriber_lists (subscriber_id, list_id, status) VALUES (?, ?, 'confirmed')`, subRec, listRec)

	ran, err := BackfillIfEmpty(db, campRowID, campRec)
	if err != nil {
		t.Fatal(err)
	}
	if !ran {
		t.Fatal("expected backfill to run")
	}
	var n int
	mustGet(t, db, &n, `SELECT COUNT(1) FROM campaign_send_ledger WHERE campaign_id = ?`, campRec)
	if n != 1 {
		t.Fatalf("ledger rows = %d", n)
	}
	mustGet(t, db, &n, `SELECT to_send FROM campaigns WHERE rowid = ?`, campRowID)
	if n != 1 {
		t.Fatalf("to_send = %d", n)
	}

	ran2, err := BackfillIfEmpty(db, campRowID, campRec)
	if err != nil {
		t.Fatal(err)
	}
	if ran2 {
		t.Fatal("second backfill should be skipped when ledger non-empty")
	}
}

func TestRecoveryStatsAndRecoverMissing(t *testing.T) {
	db := newTestLedgerDB(t)
	campRec := "camp_rec_1"
	listRec := "list_rec_1"
	var campRowID int

	mustExec(t, db, `INSERT INTO campaigns (id, type, status, messenger, to_send, sent) VALUES (?, 'broadcast', 'paused', 'email', 99, 99)`, campRec)
	mustGet(t, db, &campRowID, `SELECT rowid FROM campaigns WHERE id = ?`, campRec)
	mustExec(t, db, `INSERT INTO lists (id, optin) VALUES (?, 'single')`, listRec)
	mustExec(t, db, `INSERT INTO campaign_lists (campaign_id, list_id) VALUES (?, ?)`, campRec, listRec)

	for _, sid := range []string{"s1", "s2", "s3", "s4"} {
		mustExec(t, db, `INSERT INTO subscribers (id, uuid, email, status) VALUES (?, ?, ?, 'enabled')`, sid, sid, sid+"@t.c")
		mustExec(t, db, `INSERT INTO subscriber_lists (subscriber_id, list_id, status) VALUES (?, ?, 'confirmed')`, sid, listRec)
	}
	mustExec(t, db, `INSERT INTO subscribers (id, uuid, email, status) VALUES ('s5', 's5', 's5@t.c', 'blocklisted')`)
	mustExec(t, db, `INSERT INTO subscriber_lists (subscriber_id, list_id, status) VALUES ('s5', ?, 'confirmed')`, listRec)
	mustExec(t, db, `INSERT INTO campaign_send_ledger (id, campaign_id, subscriber_id, status, created, updated) VALUES ('l1', ?, 's1', 'sent', '2026-01-01', '2026-01-01')`, campRec)
	mustExec(t, db, `INSERT INTO campaign_send_ledger (id, campaign_id, subscriber_id, status, created, updated) VALUES ('l2', ?, 's2', 'pending', '2026-01-01', '2026-01-01')`, campRec)
	mustExec(t, db, `INSERT INTO campaign_send_ledger (id, campaign_id, subscriber_id, status, created, updated) VALUES ('l3', ?, 's3', 'inflight', '2026-01-01', '2026-01-01')`, campRec)

	stats, err := RecoveryStats(db, campRec)
	if err != nil {
		t.Fatal(err)
	}
	if stats.Eligible != 4 || stats.LedgerTotal != 3 || stats.Sent != 1 || stats.Pending != 1 || stats.Inflight != 1 || stats.Missing != 1 {
		t.Fatalf("unexpected stats before recovery: %+v", stats)
	}

	stats, err = RecoverMissing(db, campRowID, campRec)
	if err != nil {
		t.Fatal(err)
	}
	if stats.Inserted != 1 || stats.ResetInflight != 1 || stats.Eligible != 4 || stats.LedgerTotal != 4 || stats.Sent != 1 || stats.Pending != 3 || stats.Inflight != 0 || stats.Missing != 0 {
		t.Fatalf("unexpected stats after recovery: %+v", stats)
	}

	var sentStatus, inflightStatus, missingStatus string
	mustGet(t, db, &sentStatus, `SELECT status FROM campaign_send_ledger WHERE campaign_id = ? AND subscriber_id = 's1'`, campRec)
	mustGet(t, db, &inflightStatus, `SELECT status FROM campaign_send_ledger WHERE campaign_id = ? AND subscriber_id = 's3'`, campRec)
	mustGet(t, db, &missingStatus, `SELECT status FROM campaign_send_ledger WHERE campaign_id = ? AND subscriber_id = 's4'`, campRec)
	if sentStatus != "sent" || inflightStatus != "pending" || missingStatus != "pending" {
		t.Fatalf("statuses after recovery: sent=%q inflight=%q missing=%q", sentStatus, inflightStatus, missingStatus)
	}

	var toSend, sent int
	mustGet(t, db, &toSend, `SELECT to_send FROM campaigns WHERE rowid = ?`, campRowID)
	mustGet(t, db, &sent, `SELECT sent FROM campaigns WHERE rowid = ?`, campRowID)
	if toSend != 4 || sent != 1 {
		t.Fatalf("campaign counters after recovery: to_send=%d sent=%d", toSend, sent)
	}
}

func TestInsertPendingIfEligible(t *testing.T) {
	db := newTestLedgerDB(t)
	campRec := "camp_rec_1"
	listRec := "list_rec_1"
	subRec := "sub_rec_1"

	mustExec(t, db, `INSERT INTO campaigns (id, type, status) VALUES (?, 'broadcast', 'scheduled')`, campRec)
	mustExec(t, db, `INSERT INTO lists (id, optin) VALUES (?, 'single')`, listRec)
	mustExec(t, db, `INSERT INTO subscribers (id, uuid, email, status) VALUES (?, 'u1', 'a@b.c', 'enabled')`, subRec)
	mustExec(t, db, `INSERT INTO campaign_lists (campaign_id, list_id) VALUES (?, ?)`, campRec, listRec)
	mustExec(t, db, `INSERT INTO subscriber_lists (subscriber_id, list_id, status) VALUES (?, ?, 'confirmed')`, subRec, listRec)

	if err := InsertPendingIfEligible(db, listRec, subRec); err != nil {
		t.Fatal(err)
	}
	var n int
	mustGet(t, db, &n, `SELECT COUNT(1) FROM campaign_send_ledger WHERE campaign_id = ? AND subscriber_id = ?`, campRec, subRec)
	if n != 1 {
		t.Fatalf("expected one ledger row, got %d", n)
	}

	if err := InsertPendingIfEligible(db, listRec, subRec); err != nil {
		t.Fatal(err)
	}
	mustGet(t, db, &n, `SELECT COUNT(1) FROM campaign_send_ledger WHERE campaign_id = ? AND subscriber_id = ?`, campRec, subRec)
	if n != 1 {
		t.Fatalf("duplicate hook should be ignored; count = %d", n)
	}
}

func TestInsertPendingIfEligibleNotEligibleWhenPausedCampaignExcluded(t *testing.T) {
	db := newTestLedgerDB(t)
	campRec := "camp_rec_1"
	listRec := "list_rec_1"
	subRec := "sub_rec_1"

	mustExec(t, db, `INSERT INTO campaigns (id, type, status) VALUES (?, 'broadcast', 'draft')`, campRec)
	mustExec(t, db, `INSERT INTO lists (id, optin) VALUES (?, 'single')`, listRec)
	mustExec(t, db, `INSERT INTO subscribers (id, uuid, email, status) VALUES (?, 'u1', 'a@b.c', 'enabled')`, subRec)
	mustExec(t, db, `INSERT INTO campaign_lists (campaign_id, list_id) VALUES (?, ?)`, campRec, listRec)
	mustExec(t, db, `INSERT INTO subscriber_lists (subscriber_id, list_id, status) VALUES (?, ?, 'confirmed')`, subRec, listRec)

	if err := InsertPendingIfEligible(db, listRec, subRec); err != nil {
		t.Fatal(err)
	}
	var n int
	mustGet(t, db, &n, `SELECT COUNT(1) FROM campaign_send_ledger`)
	if n != 0 {
		t.Fatalf("draft campaign should not get ledger rows, count=%d", n)
	}
}

func TestNoSecondDeliveryAfterSent(t *testing.T) {
	pbdbDB := newTestLedgerPBDB(t)
	campRec := "camp_rec_1"
	listRec := "list_rec_1"
	subRec := "sub_rec_1"

	mustExec(t, pbdbDB, `INSERT INTO campaigns (id, type, status) VALUES (?, 'broadcast', 'scheduled')`, campRec)
	mustExec(t, pbdbDB, `INSERT INTO lists (id, optin) VALUES (?, 'single')`, listRec)
	mustExec(t, pbdbDB, `INSERT INTO subscribers (id, uuid, email, first_name, last_name, name, attribs, status, created, updated) VALUES (?, 'u1', 'a@b.c', '', '', '', '', 'enabled', '2026-01-01', '2026-01-01')`, subRec)
	mustExec(t, pbdbDB, `INSERT INTO campaign_lists (campaign_id, list_id) VALUES (?, ?)`, campRec, listRec)
	mustExec(t, pbdbDB, `INSERT INTO subscriber_lists (subscriber_id, list_id, status) VALUES (?, ?, 'confirmed')`, subRec, listRec)
	mustExec(t, pbdbDB, `INSERT INTO campaign_send_ledger (id, campaign_id, subscriber_id, status, created, updated) VALUES ('l1', ?, ?, 'pending', '2026-01-01', '2026-01-01')`, campRec, subRec)

	rows, _, err := NextPending(pbdbDB, campRec, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatalf("first claim: got %d rows", len(rows))
	}
	if err := MarkSent(pbdbDB, campRec, subRec); err != nil {
		t.Fatal(err)
	}

	rows2, _, err := NextPending(pbdbDB, campRec, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows2) != 0 {
		t.Fatalf("after sent, NextPending should return no rows, got %d", len(rows2))
	}

	if err := InsertPendingIfEligible(pbdbDB, listRec, subRec); err != nil {
		t.Fatal(err)
	}
	var st string
	mustGet(t, pbdbDB, &st, `SELECT status FROM campaign_send_ledger WHERE campaign_id = ? AND subscriber_id = ?`, campRec, subRec)
	if st != "sent" {
		t.Fatalf("InsertPendingIfEligible must not recreate row; status=%q", st)
	}
	var n int
	mustGet(t, pbdbDB, &n, `SELECT COUNT(1) FROM campaign_send_ledger WHERE campaign_id = ? AND subscriber_id = ?`, campRec, subRec)
	if n != 1 {
		t.Fatalf("ledger rows for pair: %d, want 1", n)
	}

	if err := MarkSent(pbdbDB, campRec, subRec); err != nil {
		t.Fatal(err)
	}
	mustGet(t, pbdbDB, &st, `SELECT status FROM campaign_send_ledger WHERE campaign_id = ? AND subscriber_id = ?`, campRec, subRec)
	if st != "sent" {
		t.Fatalf("second MarkSent should leave row sent, got %q", st)
	}
}

func TestResetInflight(t *testing.T) {
	db := newTestLedgerDB(t)
	campRec := "camp_rec_1"
	otherCamp := "camp_rec_2"
	mustExec(t, db, `INSERT INTO campaigns (id, type, status) VALUES (?, 'broadcast', 'running')`, campRec)
	mustExec(t, db, `INSERT INTO campaigns (id, type, status) VALUES (?, 'broadcast', 'running')`, otherCamp)
	for i, sid := range []string{"s1", "s2", "s3", "s4"} {
		mustExec(t, db, `INSERT INTO subscribers (id, uuid, email, status) VALUES (?, ?, ?, 'enabled')`, sid, sid, sid+"@t.c")
		statuses := []string{"inflight", "inflight", "sent", "pending"}
		mustExec(t, db,
			`INSERT INTO campaign_send_ledger (id, campaign_id, subscriber_id, status, created, updated) VALUES (?, ?, ?, ?, '2026-01-01', '2026-01-01')`,
			"l"+sid, campRec, sid, statuses[i])
	}
	mustExec(t, db,
		`INSERT INTO subscribers (id, uuid, email, status) VALUES ('s5', 's5', 's5@t.c', 'enabled')`)
	mustExec(t, db,
		`INSERT INTO campaign_send_ledger (id, campaign_id, subscriber_id, status, created, updated) VALUES ('l5', ?, 's5', 'inflight', '2026-01-01', '2026-01-01')`, otherCamp)

	n, err := ResetInflight(db, campRec)
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("ResetInflight rows reset = %d, want 2", n)
	}

	var inflight, pending, sent int
	mustGet(t, db, &inflight, `SELECT COUNT(1) FROM campaign_send_ledger WHERE campaign_id = ? AND status = 'inflight'`, campRec)
	mustGet(t, db, &pending, `SELECT COUNT(1) FROM campaign_send_ledger WHERE campaign_id = ? AND status = 'pending'`, campRec)
	mustGet(t, db, &sent, `SELECT COUNT(1) FROM campaign_send_ledger WHERE campaign_id = ? AND status = 'sent'`, campRec)
	if inflight != 0 {
		t.Fatalf("inflight count after reset = %d, want 0", inflight)
	}
	if pending != 3 {
		t.Fatalf("pending count after reset = %d, want 3", pending)
	}
	if sent != 1 {
		t.Fatalf("sent count after reset = %d, want 1 (sent rows must not be downgraded)", sent)
	}

	// Other campaign's inflight row must not be touched.
	var otherInflight int
	mustGet(t, db, &otherInflight, `SELECT COUNT(1) FROM campaign_send_ledger WHERE campaign_id = ? AND status = 'inflight'`, otherCamp)
	if otherInflight != 1 {
		t.Fatalf("other campaign inflight count = %d, want 1 (reset must be scoped to the target campaign)", otherInflight)
	}
}

func TestMarkInflightSent(t *testing.T) {
	db := newTestLedgerDB(t)
	campRec := "camp_rec_1"
	otherCamp := "camp_rec_2"
	mustExec(t, db, `INSERT INTO campaigns (id, type, status) VALUES (?, 'broadcast', 'finished')`, campRec)
	mustExec(t, db, `INSERT INTO campaigns (id, type, status) VALUES (?, 'broadcast', 'finished')`, otherCamp)
	for i, sid := range []string{"s1", "s2", "s3", "s4"} {
		mustExec(t, db, `INSERT INTO subscribers (id, uuid, email, status) VALUES (?, ?, ?, 'enabled')`, sid, sid, sid+"@t.c")
		statuses := []string{"inflight", "inflight", "pending", "sent"}
		mustExec(t, db,
			`INSERT INTO campaign_send_ledger (id, campaign_id, subscriber_id, status, created, updated) VALUES (?, ?, ?, ?, '2026-01-01', '2026-01-01')`,
			"l"+sid, campRec, sid, statuses[i])
	}
	mustExec(t, db,
		`INSERT INTO subscribers (id, uuid, email, status) VALUES ('s5', 's5', 's5@t.c', 'enabled')`)
	mustExec(t, db,
		`INSERT INTO campaign_send_ledger (id, campaign_id, subscriber_id, status, created, updated) VALUES ('l5', ?, 's5', 'inflight', '2026-01-01', '2026-01-01')`, otherCamp)

	n, err := MarkInflightSent(db, campRec)
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("MarkInflightSent rows updated = %d, want 2", n)
	}

	var inflight, pending, sent int
	mustGet(t, db, &inflight, `SELECT COUNT(1) FROM campaign_send_ledger WHERE campaign_id = ? AND status = 'inflight'`, campRec)
	mustGet(t, db, &pending, `SELECT COUNT(1) FROM campaign_send_ledger WHERE campaign_id = ? AND status = 'pending'`, campRec)
	mustGet(t, db, &sent, `SELECT COUNT(1) FROM campaign_send_ledger WHERE campaign_id = ? AND status = 'sent'`, campRec)
	if inflight != 0 {
		t.Fatalf("inflight count after MarkInflightSent = %d, want 0", inflight)
	}
	if pending != 1 {
		t.Fatalf("pending count after MarkInflightSent = %d, want 1 (pending must not be promoted to sent)", pending)
	}
	if sent != 3 {
		t.Fatalf("sent count after MarkInflightSent = %d, want 3 (both inflight rows + original sent row)", sent)
	}

	var otherInflight int
	mustGet(t, db, &otherInflight, `SELECT COUNT(1) FROM campaign_send_ledger WHERE campaign_id = ? AND status = 'inflight'`, otherCamp)
	if otherInflight != 1 {
		t.Fatalf("other campaign inflight count = %d, want 1 (MarkInflightSent must be scoped)", otherInflight)
	}
}

func TestRollbackInflightDoesNotDowngradeSent(t *testing.T) {
	db := newTestLedgerDB(t)
	campRec := "camp_rec_1"
	subRec := "sub_rec_1"
	mustExec(t, db, `INSERT INTO campaigns (id, type, status) VALUES (?, 'broadcast', 'running')`, campRec)
	mustExec(t, db, `INSERT INTO subscribers (id, uuid, email, status) VALUES (?, 'u1', 'a@b.c', 'enabled')`, subRec)
	mustExec(t, db, `INSERT INTO campaign_send_ledger (id, campaign_id, subscriber_id, status, created, updated) VALUES ('l1', ?, ?, 'sent', '2026-01-01', '2026-01-01')`, campRec, subRec)

	if err := RollbackInflight(db, campRec, subRec); err != nil {
		t.Fatal(err)
	}
	var st string
	mustGet(t, db, &st, `SELECT status FROM campaign_send_ledger WHERE campaign_id = ? AND subscriber_id = ?`, campRec, subRec)
	if st != "sent" {
		t.Fatalf("RollbackInflight must not change sent rows; got %q", st)
	}
}

func TestGetMessageIDReturnsStoredValue(t *testing.T) {
	db := newTestLedgerDB(t)
	campRec := "camp_rec_1"
	subRec := "sub_rec_1"
	mustExec(t, db, `INSERT INTO campaigns (id, type, status) VALUES (?, 'broadcast', 'running')`, campRec)
	mustExec(t, db, `INSERT INTO subscribers (id, uuid, email, status) VALUES (?, 'u1', 'a@b.c', 'enabled')`, subRec)
	mustExec(t, db, `INSERT INTO campaign_send_ledger (id, campaign_id, subscriber_id, message_id, status, created, updated) VALUES ('l1', ?, ?, 'custom@domain.test', 'pending', '2026-01-01', '2026-01-01')`, campRec, subRec)

	mid, err := GetMessageID(db, campRec, subRec)
	if err != nil {
		t.Fatal(err)
	}
	if mid != "custom@domain.test" {
		t.Fatalf("message_id=%q, want custom@domain.test", mid)
	}
}

func TestGetMessageIDLazilyBackfillsLegacyRow(t *testing.T) {
	db := newTestLedgerDB(t)
	campRec := "camp_rec_1"
	subRec := "sub_rec_1"
	mustExec(t, db, `INSERT INTO campaigns (id, type, status) VALUES (?, 'broadcast', 'running')`, campRec)
	mustExec(t, db, `INSERT INTO subscribers (id, uuid, email, status) VALUES (?, 'u1', 'a@b.c', 'enabled')`, subRec)
	mustExec(t, db, `INSERT INTO campaign_send_ledger (id, campaign_id, subscriber_id, status, created, updated) VALUES ('legacy_l1', ?, ?, 'pending', '2026-01-01', '2026-01-01')`, campRec, subRec)

	mid, err := GetMessageID(db, campRec, subRec)
	if err != nil {
		t.Fatal(err)
	}
	if mid != "legacy_l1@listpocket.local" {
		t.Fatalf("message_id=%q, want legacy_l1@listpocket.local", mid)
	}

	var stored string
	mustGet(t, db, &stored, `SELECT message_id FROM campaign_send_ledger WHERE id = 'legacy_l1'`)
	if stored != "legacy_l1@listpocket.local" {
		t.Fatalf("stored message_id=%q", stored)
	}
}

// --- test helpers ---

func newTestLedgerDB(t *testing.T) *sqlx.DB {
	t.Helper()
	db := openMemSQLite(t)
	applyLedgerSchema(t, db)
	return db
}

func newTestLedgerPBDB(t *testing.T) *pbdb.DB {
	t.Helper()
	db := openMemSQLite(t)
	applyLedgerSchema(t, db)
	return pbdb.NewFromSQLX(db)
}

func openMemSQLite(t *testing.T) *sqlx.DB {
	t.Helper()
	db, err := sqlx.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.Ping(); err != nil {
		t.Fatalf("ping: %v", err)
	}
	return db
}

func applyLedgerSchema(t *testing.T, db *sqlx.DB) {
	t.Helper()
	ddl := `
CREATE TABLE campaign_ledger_backfills(campaign_id TEXT PRIMARY KEY NOT NULL REFERENCES campaigns(id) ON DELETE CASCADE);
CREATE TABLE campaigns (
  id TEXT NOT NULL PRIMARY KEY,
  type TEXT,
  status TEXT,
  messenger TEXT DEFAULT 'email',
  to_send INTEGER DEFAULT 0,
  sent INTEGER DEFAULT 0,
  updated TEXT
);
CREATE TABLE lists (
  id TEXT NOT NULL PRIMARY KEY,
  optin TEXT
);
CREATE TABLE subscribers (
  id TEXT NOT NULL PRIMARY KEY,
  uuid TEXT,
  email TEXT,
  phone TEXT,
  first_name TEXT,
  last_name TEXT,
  name TEXT,
  attribs TEXT,
  status TEXT,
  created TEXT,
  updated TEXT
);
CREATE TABLE campaign_lists (
  campaign_id TEXT NOT NULL,
  list_id TEXT NOT NULL
);
CREATE TABLE subscriber_lists (
  subscriber_id TEXT NOT NULL,
  list_id TEXT NOT NULL,
  status TEXT,
  sms_status TEXT
);
CREATE TABLE campaign_send_ledger (
  id TEXT NOT NULL UNIQUE,
  campaign_id TEXT NOT NULL,
  subscriber_id TEXT NOT NULL,
	message_id TEXT,
  status TEXT NOT NULL,
  created TEXT,
  updated TEXT,
  UNIQUE (campaign_id, subscriber_id)
);
CREATE TABLE subscriber_addresses (
  subscriber TEXT NOT NULL,
  channel TEXT NOT NULL,
  address TEXT NOT NULL,
  status TEXT NOT NULL DEFAULT 'active',
  UNIQUE (channel, address)
);
CREATE TABLE subscriber_channel_consent (
  subscriber TEXT NOT NULL,
  list TEXT NOT NULL,
  channel TEXT NOT NULL,
  status TEXT NOT NULL,
  PRIMARY KEY (subscriber, list, channel)
);
CREATE INDEX idx_campaign_ledger_campaign_status ON campaign_send_ledger (campaign_id, status);
CREATE UNIQUE INDEX idx_campaign_ledger_message_id ON campaign_send_ledger (message_id) WHERE message_id IS NOT NULL AND message_id != '';
`
	if _, err := db.ExecContext(context.Background(), ddl); err != nil {
		t.Fatalf("schema: %v", err)
	}
}

func mustExec(t *testing.T, db interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}, query string, args ...any) {
	t.Helper()
	_, err := db.ExecContext(context.Background(), query, args...)
	if err != nil {
		t.Fatalf("exec: %v\nquery: %s", err, query)
	}
}

func mustGet(t *testing.T, db sqlx.QueryerContext, dest any, query string, args ...any) {
	t.Helper()
	if err := sqlx.GetContext(context.Background(), db, dest, query, args...); err != nil {
		t.Fatalf("get: %v", err)
	}
}

func backfillCount(t *testing.T, db *sqlx.DB, campRec string) int {
	t.Helper()
	var rowID, n int
	mustGet(t, db, &rowID, `SELECT rowid FROM campaigns WHERE id = ?`, campRec)
	if _, err := BackfillIfEmpty(db, rowID, campRec); err != nil {
		t.Fatal(err)
	}
	mustGet(t, db, &n, `SELECT COUNT(1) FROM campaign_send_ledger WHERE campaign_id = ?`, campRec)
	return n
}

func TestPluginChannelEligibility(t *testing.T) {
	const (
		channel = "ch:test"
		campRec = "camp_rec_1"
		listRec = "list_rec_1"
		subRec  = "sub_rec_1"
	)
	cases := []struct {
		name  string
		setup func(t *testing.T, db *sqlx.DB)
		want  int
	}{
		{"nothing set up fails closed", func(*testing.T, *sqlx.DB) {}, 0},
		{"address without consent", func(t *testing.T, db *sqlx.DB) {
			mustExec(t, db, `INSERT INTO subscriber_addresses (subscriber, channel, address) VALUES (?, ?, 'a1')`, subRec, channel)
		}, 0},
		{"consent without address", func(t *testing.T, db *sqlx.DB) {
			mustExec(t, db, `INSERT INTO subscriber_channel_consent VALUES (?, ?, ?, 'confirmed')`, subRec, listRec, channel)
		}, 0},
		{"consent and address", func(t *testing.T, db *sqlx.DB) {
			mustExec(t, db, `INSERT INTO subscriber_addresses (subscriber, channel, address) VALUES (?, ?, 'a1')`, subRec, channel)
			mustExec(t, db, `INSERT INTO subscriber_channel_consent VALUES (?, ?, ?, 'confirmed')`, subRec, listRec, channel)
		}, 1},
		{"withdrawn consent", func(t *testing.T, db *sqlx.DB) {
			mustExec(t, db, `INSERT INTO subscriber_addresses (subscriber, channel, address) VALUES (?, ?, 'a1')`, subRec, channel)
			mustExec(t, db, `INSERT INTO subscriber_channel_consent VALUES (?, ?, ?, 'unsubscribed')`, subRec, listRec, channel)
		}, 0},
		{"invalid address", func(t *testing.T, db *sqlx.DB) {
			mustExec(t, db, `INSERT INTO subscriber_addresses (subscriber, channel, address, status) VALUES (?, ?, 'a1', 'invalid')`, subRec, channel)
			mustExec(t, db, `INSERT INTO subscriber_channel_consent VALUES (?, ?, ?, 'confirmed')`, subRec, listRec, channel)
		}, 0},
		{"consent on another channel", func(t *testing.T, db *sqlx.DB) {
			mustExec(t, db, `INSERT INTO subscriber_addresses (subscriber, channel, address) VALUES (?, ?, 'a1')`, subRec, channel)
			mustExec(t, db, `INSERT INTO subscriber_channel_consent VALUES (?, ?, 'ch:other', 'confirmed')`, subRec, listRec)
		}, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db := newTestLedgerDB(t)
			mustExec(t, db, `INSERT INTO campaigns (id, type, status, messenger, to_send, sent) VALUES (?, 'regular', 'running', ?, 0, 0)`, campRec, channel)
			mustExec(t, db, `INSERT INTO lists (id, optin) VALUES (?, 'single')`, listRec)
			mustExec(t, db, `INSERT INTO subscribers (id, uuid, email, status) VALUES (?, 'u1', 'real@example.com', 'enabled')`, subRec)
			mustExec(t, db, `INSERT INTO campaign_lists (campaign_id, list_id) VALUES (?, ?)`, campRec, listRec)
			// A confirmed email subscription must not leak into channel eligibility.
			mustExec(t, db, `INSERT INTO subscriber_lists (subscriber_id, list_id, status, sms_status) VALUES (?, ?, 'confirmed', 'confirmed')`, subRec, listRec)
			tc.setup(t, db)
			if got := backfillCount(t, db, campRec); got != tc.want {
				t.Fatalf("eligible = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestPhoneSourcedChannelUsesPhoneColumn(t *testing.T) {
	models.RegisterChannel(models.ChannelSpec{ID: "ch:phonetest", Address: models.AddressSourcePhone, Consent: models.ConsentSourceChannel, TextPipeline: true})
	db := newTestLedgerDB(t)
	mustExec(t, db, `INSERT INTO campaigns (id, type, status, messenger, to_send, sent) VALUES ('c1', 'regular', 'running', 'ch:phonetest', 0, 0)`)
	mustExec(t, db, `INSERT INTO lists (id, optin) VALUES ('l1', 'single')`)
	mustExec(t, db, `INSERT INTO subscribers (id, uuid, email, phone, status) VALUES ('with', 'u1', 'a@example.com', '+15550100', 'enabled'), ('without', 'u2', 'b@example.com', '', 'enabled')`)
	mustExec(t, db, `INSERT INTO campaign_lists (campaign_id, list_id) VALUES ('c1', 'l1')`)
	mustExec(t, db, `INSERT INTO subscriber_lists (subscriber_id, list_id, status) VALUES ('with', 'l1', 'confirmed'), ('without', 'l1', 'confirmed')`)
	mustExec(t, db, `INSERT INTO subscriber_channel_consent VALUES ('with', 'l1', 'ch:phonetest', 'confirmed'), ('without', 'l1', 'ch:phonetest', 'confirmed')`)
	if got := backfillCount(t, db, "c1"); got != 1 {
		t.Fatalf("eligible = %d, want only the subscriber with a phone", got)
	}
}

func TestEmailCampaignSkipsPlaceholdersAndChannelConsentIsSeparate(t *testing.T) {
	db := newTestLedgerDB(t)
	mustExec(t, db, `INSERT INTO campaigns (id, type, status, messenger, to_send, sent) VALUES ('c1', 'regular', 'running', 'email', 0, 0)`)
	mustExec(t, db, `INSERT INTO lists (id, optin) VALUES ('l1', 'single')`)
	mustExec(t, db, `INSERT INTO subscribers (id, uuid, email, status) VALUES ('real', 'u1', 'a@example.com', 'enabled'), ('ghost', 'u2', ?, 'enabled')`, models.NewPlaceholderEmail())
	mustExec(t, db, `INSERT INTO campaign_lists (campaign_id, list_id) VALUES ('c1', 'l1')`)
	mustExec(t, db, `INSERT INTO subscriber_lists (subscriber_id, list_id, status) VALUES ('real', 'l1', 'confirmed'), ('ghost', 'l1', 'confirmed')`)
	if got := backfillCount(t, db, "c1"); got != 1 {
		t.Fatalf("eligible = %d, want the placeholder contact excluded", got)
	}
}

func TestRetentionChunksPreserveTotalsAcrossRuns(t *testing.T) {
	db := newTestLedgerPBDB(t)
	mustExec(t, db, `INSERT INTO campaigns(id,type,status,to_send,sent) VALUES('c','broadcast','finished',0,0)`)
	mustExec(t, db, `WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM n WHERE i<5002)
	INSERT INTO campaign_send_ledger(id,campaign_id,subscriber_id,status,updated)
	SELECT 'l'||i,'c','s'||i,'sent',CASE WHEN i=5002 THEN '2026-02-01' ELSE '2026-01-01' END FROM n`)
	for i, want := range []int{5001, 1, 0} {
		deleted, _, err := CleanupSentOlderThan(db, time.Date(2026, time.January+time.Month(i), 15, 0, 0, 0, 0, time.UTC))
		if err != nil || deleted != want {
			t.Fatalf("deleted %d want %d, err %v", deleted, want, err)
		}
		var sent int
		mustGet(t, db, &sent, "SELECT sent FROM campaigns WHERE id='c'")
		if sent != 5002 {
			t.Fatalf("retained sent count %d", sent)
		}
	}
}

func TestResumeInterruptedBackfill(t *testing.T) {
	db := newTestLedgerDB(t)
	mustExec(t, db, `INSERT INTO campaigns(id,type,status) VALUES('c','broadcast','running');
	INSERT INTO lists(id,optin) VALUES('l','single');
	INSERT INTO campaign_lists(campaign_id,list_id) VALUES('c','l');
	WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM n WHERE i<5002)
	INSERT INTO subscribers(id,email,status) SELECT 's'||i,i||'@example.com','enabled' FROM n;
	INSERT INTO subscriber_lists(subscriber_id,list_id,status) SELECT id,'l','confirmed' FROM subscribers;
	CREATE TRIGGER fail_chunk AFTER INSERT ON campaign_send_ledger
	WHEN NEW.rowid>5000
	BEGIN SELECT RAISE(ABORT,'interrupted'); END;`)
	if _, err := BackfillIfEmpty(db, 1, "c"); err == nil {
		t.Fatal("expected second chunk to fail")
	}
	var count int
	mustGet(t, db, &count, "SELECT COUNT(*) FROM campaign_send_ledger")
	if count != 5000 {
		t.Fatalf("first chunk has %d recipients", count)
	}
	mustExec(t, db, "DROP TRIGGER fail_chunk")
	if ran, err := BackfillIfEmpty(db, 1, "c"); err != nil || !ran {
		t.Fatalf("resume ran=%v err=%v", ran, err)
	}
	mustGet(t, db, &count, "SELECT to_send FROM campaigns WHERE id='c'")
	if count != 5002 {
		t.Fatalf("resumed count=%d", count)
	}
	if ran, err := BackfillIfEmpty(db, 1, "c"); err != nil || ran {
		t.Fatalf("completed ledger reran=%v err=%v", ran, err)
	}
}

func TestMarkSentBatchOnlyInflight(t *testing.T) {
	db := newTestLedgerDB(t)
	campRec := "camp_rec_1"
	mustExec(t, db, `INSERT INTO campaigns (id, type, status) VALUES (?, 'broadcast', 'running')`, campRec)
	for i, st := range []string{"inflight", "inflight", "pending", "inflight"} {
		sub := fmt.Sprintf("sub_rec_%d", i)
		mustExec(t, db, `INSERT INTO subscribers (id, uuid, email, status) VALUES (?, ?, ?, 'enabled')`, sub, fmt.Sprintf("u%d", i), fmt.Sprintf("%d@b.c", i))
		mustExec(t, db, `INSERT INTO campaign_send_ledger (id, campaign_id, subscriber_id, status, created, updated) VALUES (?, ?, ?, ?, '2026-01-01', '2026-01-01')`, fmt.Sprintf("l%d", i), campRec, sub, st)
	}
	// sub_rec_3 is inflight but not in the batch; sub_rec_2 is pending.
	if err := MarkSentBatch(db, campRec, []string{"sub_rec_0", "sub_rec_1", "sub_rec_2"}); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"sub_rec_0": "sent", "sub_rec_1": "sent", "sub_rec_2": "pending", "sub_rec_3": "inflight"}
	for sub, w := range want {
		var st string
		mustGet(t, db, &st, `SELECT status FROM campaign_send_ledger WHERE subscriber_id = ?`, sub)
		if st != w {
			t.Fatalf("%s status = %q, want %q", sub, st, w)
		}
	}
}
