// Package campaignledger implements per-campaign send deduplication using SQLite
// and PocketBase collections (campaign_send_ledger).
//
// Double-send prevention (same campaign, same subscriber):
//   - The collection enforces a unique (campaign_id, subscriber_id) pair: at most one ledger row per pair.
//   - NextPending only selects status='pending'; after a successful send, MarkSent sets status='sent', so that
//     recipient is never claimed again for that campaign.
//   - Backfill and InsertPendingIfEligible use INSERT OR IGNORE, so they cannot add a second row for the same pair.
//
// Audit trail: application code does not delete ledger rows when a message is sent; rows remain (typically with
// status='sent' or 'skipped') so you can see what was delivered. FinalizeCampaignStats only updates aggregate
// counts on campaigns. A maintenance cleanup may later prune old sent/skipped rows after counters are reconciled.
// Note: PocketBase relation fields may still cascade-delete ledger rows if a parent campaign or subscriber record
// is removed from the DB; this package does not delete rows as part of the send pipeline.
package campaignledger

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"
	"github.com/compdani/list_pocket/internal/pbdb"
	"github.com/compdani/list_pocket/models"
	"github.com/jmoiron/sqlx"
)

const (
	tableName         = "campaign_send_ledger"
	ledgerInsertChunk = 5000
)

func ledgerMessageID(ledgerID string) string {
	ledgerID = strings.TrimSpace(ledgerID)
	if ledgerID == "" {
		return ""
	}
	return fmt.Sprintf("%s@listpocket.local", ledgerID)
}

func normalizeMessageID(raw string) string {
	raw = strings.TrimSpace(raw)
	raw = strings.Trim(raw, "<>")
	return strings.TrimSpace(raw)
}

// SubscriberRow matches cmd.manager_store sqliteStoreSubscriberRow for conversion to models.Subscriber.
type SubscriberRow struct {
	SubjectVariant string `db:"subject_variant"`
	MessageID      string `db:"message_id"`
	ID             int    `db:"id"`
	RecordID       string `db:"record_id"`
	CreatedAt      string `db:"created_at"`
	UpdatedAt      string `db:"updated_at"`
	UUID           string `db:"uuid"`
	Email          string `db:"email"`
	Phone          string `db:"phone"`
	FirstName      string `db:"first_name"`
	LastName       string `db:"last_name"`
	Name           string `db:"name"`
	Attribs        []byte `db:"attribs"`
	Status         string `db:"status"`
}

// RecoverStats describes the current ledger coverage for a campaign recovery.
type RecoverStats struct {
	Eligible      int   `json:"eligible"`
	LedgerTotal   int   `json:"ledger_total"`
	Sent          int   `json:"sent"`
	Pending       int   `json:"pending"`
	Inflight      int   `json:"inflight"`
	Skipped       int   `json:"skipped"`
	Missing       int   `json:"missing"`
	Inserted      int64 `json:"inserted,omitempty"`
	ResetInflight int64 `json:"reset_inflight,omitempty"`
}

// RecipientMembershipSQL filters list membership using email list status or SMS-specific
// sms_status (COALESCE with email status for rows before sms_status exists).
func RecipientMembershipSQL() string {
	return engagementSQL + deliverySQL + membershipSQL()
}

// A sequence never widens. Require a completed delivery at each prior step,
// and recheck engagement and bounces on every claim, including after a pause.
const deliverySQL = ` AND (
 COALESCE(json_extract(c.delivery_rules,'$.gap'),0)=0 OR NOT EXISTS (
 SELECT 1 FROM campaign_send_ledger recent JOIN campaigns other ON other.id=recent.campaign_id
 WHERE recent.subscriber_id=s.id AND recent.campaign_id!=c.id
 AND (other.messenger='email' OR other.messenger LIKE 'email-%')
 AND (recent.status='inflight' OR (recent.status='sent'
 AND julianday(recent.updated)>julianday('now')-json_extract(c.delivery_rules,'$.gap')/24.0))
 ))
 AND NOT EXISTS (
 SELECT 1 FROM json_each(c.delivery_rules,'$.prior') step WHERE
 NOT EXISTS (SELECT 1 FROM campaign_send_ledger prev JOIN campaigns p ON p.id=prev.campaign_id
 WHERE p.id=step.value AND p.status='finished' AND prev.subscriber_id=s.id AND prev.status='sent')
 OR EXISTS (SELECT 1 FROM bounces b WHERE b.subscriber_id=s.id AND b.campaign_id=step.value)
 OR EXISTS (SELECT 1 FROM link_clicks k WHERE k.subscriber_id=s.id AND k.campaign_id=step.value)
 OR (c.engagement='' AND EXISTS (SELECT 1 FROM campaign_views v WHERE v.subscriber_id=s.id AND v.campaign_id=step.value))
 )`

// Require positive send evidence. Missing history or a deleted source must never
// turn a follow-up into a broadcast. Even privacy opens count as possible reads.
const engagementSQL = ` AND (
 (c.non_opener_source='' AND c.engagement='' AND COALESCE(json_array_length(c.activity_rules,'$.extra'),0)=0)
 OR (c.non_opener_source!='' AND c.type='regular' AND c.messenger='email' AND (
 SELECT CASE WHEN json_extract(c.activity_rules,'$.any') THEN MAX(matched) ELSE MIN(matched) END
 FROM (
  SELECT EXISTS(
   SELECT 1 FROM campaigns src JOIN campaign_send_ledger original ON original.campaign_id=src.id
   WHERE src.id=json_extract(r.value,'$.source') AND src.status='finished' AND src.type='regular' AND src.messenger='email'
    AND original.subscriber_id=s.id AND original.status='sent'
    AND NOT EXISTS (SELECT 1 FROM bounces b WHERE b.campaign_id=src.id AND b.subscriber_id=s.id)
    AND (json_extract(r.value,'$.activity') IN ('opened','clicked','opened_no_click') OR json_extract(r.value,'$.days')=0
         OR julianday(original.updated)>=julianday('now')-json_extract(r.value,'$.days'))
    AND CASE json_extract(r.value,'$.activity')
     WHEN 'sent' THEN 1
     WHEN 'opened' THEN EXISTS (SELECT 1 FROM campaign_views v WHERE v.campaign_id=src.id AND v.subscriber_id=s.id
       AND COALESCE(v.is_suspected_privacy_open,0)=0 AND (json_extract(r.value,'$.days')=0 OR julianday(v.created)>=julianday('now')-json_extract(r.value,'$.days')))
     WHEN 'clicked' THEN EXISTS (SELECT 1 FROM link_clicks k WHERE k.campaign_id=src.id AND k.subscriber_id=s.id
       AND (json_extract(r.value,'$.days')=0 OR julianday(k.created)>=julianday('now')-json_extract(r.value,'$.days')))
     WHEN 'opened_no_click' THEN EXISTS (SELECT 1 FROM campaign_views v WHERE v.campaign_id=src.id AND v.subscriber_id=s.id
       AND COALESCE(v.is_suspected_privacy_open,0)=0 AND (json_extract(r.value,'$.days')=0 OR julianday(v.created)>=julianday('now')-json_extract(r.value,'$.days')))
       AND NOT EXISTS (SELECT 1 FROM link_clicks k WHERE k.campaign_id=src.id AND k.subscriber_id=s.id)
     WHEN 'not_clicked' THEN NOT EXISTS (SELECT 1 FROM link_clicks k WHERE k.campaign_id=src.id AND k.subscriber_id=s.id)
     WHEN '' THEN
       NOT EXISTS (SELECT 1 FROM campaign_views v WHERE v.campaign_id=src.id AND v.subscriber_id=s.id)
       AND NOT EXISTS (SELECT 1 FROM link_clicks k WHERE k.campaign_id=src.id AND k.subscriber_id=s.id)
       AND NOT EXISTS (
         SELECT 1 FROM campaigns sibling JOIN campaign_send_ledger prior ON prior.campaign_id=sibling.id
         WHERE sibling.non_opener_source!='' AND sibling.non_opener_source=src.id
           AND sibling.id!=c.id AND NOT EXISTS (SELECT 1 FROM json_each(c.delivery_rules,'$.prior') step WHERE step.value=sibling.id)
           AND prior.subscriber_id=s.id AND prior.status IN ('sent','inflight')
       )
     ELSE 0 END
  ) AS matched
  FROM json_each(json_insert(COALESCE(json_extract(c.activity_rules,'$.extra'),'[]'),'$[#]',
    json_object('source',c.non_opener_source,'activity',c.engagement,'days',COALESCE(json_extract(c.activity_rules,'$.days'),0)))) r
 )
 )))`

func membershipSQL() string {
	return ` AND (
    (trim(COALESCE(c.messenger, '')) = '` + models.CampaignMessengerQuo + `' AND (
      (c.type = 'optin' AND COALESCE(sl.sms_status, sl.status) = 'unconfirmed' AND l.optin = 'double') OR
      ((c.type != 'optin' OR c.type IS NULL OR c.type = '') AND (
        (l.optin = 'double' AND COALESCE(sl.sms_status, sl.status) = 'confirmed') OR
        (l.optin != 'double' AND COALESCE(sl.sms_status, sl.status) != 'unsubscribed')
      ))
    ) AND trim(COALESCE(s.phone, '')) != '')
    OR
    (trim(COALESCE(c.messenger, '')) != '` + models.CampaignMessengerQuo + `'
      AND trim(COALESCE(c.messenger, '')) NOT LIKE '` + models.ChannelMessengerPrefix + `%'
      AND s.email NOT LIKE '%@` + models.PlaceholderEmailDomain + `' AND (
      (c.type = 'optin' AND sl.status = 'unconfirmed' AND l.optin = 'double') OR
      ((c.type != 'optin' OR c.type IS NULL OR c.type = '') AND (
        (l.optin = 'double' AND sl.status = 'confirmed') OR
        (l.optin != 'double' AND sl.status != 'unsubscribed')
      ))
    ))
    OR
    (trim(COALESCE(c.messenger, '')) LIKE '` + models.ChannelMessengerPrefix + `%'
      AND (c.type != 'optin' OR c.type IS NULL OR c.type = '')
      AND EXISTS (
        SELECT 1 FROM subscriber_channel_consent cc
        WHERE cc.subscriber = sl.subscriber_id AND cc.list = sl.list_id
          AND cc.channel = trim(c.messenger) AND cc.status = 'confirmed'
      )
      AND (` + channelAddressSQL() + `))
  )`
}

// channelAddressSQL requires somewhere to send: the phone column for phone-sourced
// plugin channels, or an active row in subscriber_addresses for the rest. It's
// built per call because channels are registered at boot.
func channelAddressSQL() string {
	own := `EXISTS (
        SELECT 1 FROM subscriber_addresses sa
        WHERE sa.subscriber = sl.subscriber_id AND sa.channel = trim(c.messenger) AND sa.status = 'active'
      )`
	phoneChannels := models.PhoneSourcedChannels()
	if len(phoneChannels) == 0 {
		return own
	}
	return own + ` OR (trim(c.messenger) IN ('` + strings.Join(phoneChannels, `','`) + `') AND trim(COALESCE(s.phone, '')) != ''
        AND NOT EXISTS (
          SELECT 1 FROM subscriber_addresses bad
          WHERE bad.channel = trim(c.messenger) AND bad.address = trim(s.phone) AND bad.status = 'invalid'
        ))`
}

func eligibleDistinctSQL(missingOnly bool) string {
	q := `
SELECT DISTINCT s.id
FROM campaign_lists cl
JOIN campaigns c ON c.id = cl.campaign_id
JOIN lists l ON l.id = cl.list_id
JOIN subscriber_lists sl ON sl.list_id = cl.list_id
JOIN subscribers s ON s.id = sl.subscriber_id
WHERE cl.campaign_id = ?
  AND s.status != 'blocklisted'`
	q += RecipientMembershipSQL()
	if missingOnly {
		q += `
  AND NOT EXISTS (
    SELECT 1 FROM ` + tableName + ` csl
    WHERE csl.campaign_id = c.id AND csl.subscriber_id = s.id
  )`
	}
	return q
}

func eligibleQueryArgs(db sqlx.ExtContext, campaignRecID string, missingOnly bool) (string, []any, error) {
	includeTags, excludeTags, err := campaignTagFilters(db, campaignRecID)
	if err != nil {
		return "", nil, err
	}
	tagClause, tagArgs := sqliteSubscriberTagFilterClause(includeTags, excludeTags)
	args := []any{campaignRecID}
	args = append(args, tagArgs...)
	return eligibleDistinctSQL(missingOnly) + tagClause, args, nil
}

func countEligibleSubscribers(db sqlx.ExtContext, campaignRecID string, missingOnly bool) (int, error) {
	q, args, err := eligibleQueryArgs(db, campaignRecID, missingOnly)
	if err != nil {
		return 0, err
	}
	var n int
	if err := sqlx.GetContext(context.Background(), db, &n, `SELECT COUNT(*) FROM (`+q+`)`, args...); err != nil {
		return 0, err
	}
	return n, nil
}

// InsertEligiblePending adds pending ledger rows for every currently eligible
// subscriber that has none yet. Each chunk is its own statement, so callers can
// run it outside a long write transaction.
func InsertEligiblePending(db sqlx.ExtContext, campaignRecID string) (int64, error) {
	return insertEligiblePending(db, campaignRecID)
}

// insertEligiblePending walks eligible subscribers in s.id order with a keyset
// cursor, so each chunk only looks past the previous one instead of rescanning
// (and NOT EXISTS-probing) everything already inserted.
func insertEligiblePending(db sqlx.ExtContext, campaignRecID string) (int64, error) {
	ctx := context.Background()
	now := time.Now().UTC().Format("2006-01-02 15:04:05.000Z")
	inner, innerArgs, err := eligibleQueryArgs(db, campaignRecID, true)
	if err != nil {
		return 0, err
	}

	selectChunk := inner + `
  AND s.id > ?
ORDER BY s.id
LIMIT ?`
	insert := `
INSERT OR IGNORE INTO ` + tableName + ` (id, campaign_id, subscriber_id, message_id, status, created, updated)
SELECT lid, ?, subscriber_id, lid || '@listpocket.local', 'pending', ?, ?
FROM (
  SELECT substr(lower(hex(randomblob(8))), 1, 15) AS lid, CAST(value AS TEXT) AS subscriber_id
  FROM json_each(?)
)`

	var (
		inserted int64
		cursor   string
	)
	for {
		args := make([]any, 0, len(innerArgs)+2)
		args = append(args, innerArgs...)
		args = append(args, cursor, ledgerInsertChunk)
		var ids []string
		if err := sqlx.SelectContext(ctx, db, &ids, selectChunk, args...); err != nil {
			return inserted, err
		}
		if len(ids) == 0 {
			break
		}
		idsJSON, err := json.Marshal(ids)
		if err != nil {
			return inserted, err
		}
		res, err := db.ExecContext(ctx, insert, campaignRecID, now, now, string(idsJSON))
		if err != nil {
			return inserted, err
		}
		n, _ := res.RowsAffected()
		inserted += n
		if len(ids) < ledgerInsertChunk {
			break
		}
		cursor = ids[len(ids)-1]
	}
	return inserted, nil
}

// RecoveryStats calculates campaign ledger coverage without changing data.
func RecoveryStats(db sqlx.ExtContext, campaignRecID string) (RecoverStats, error) {
	ctx := context.Background()
	out := RecoverStats{}

	eligible, err := countEligibleSubscribers(db, campaignRecID, false)
	if err != nil {
		return out, err
	}
	out.Eligible = eligible

	missing, err := countEligibleSubscribers(db, campaignRecID, true)
	if err != nil {
		return out, err
	}
	out.Missing = missing

	rows := []struct {
		Status string `db:"status"`
		Count  int    `db:"count"`
	}{}
	if err := sqlx.SelectContext(ctx, db, &rows, `
SELECT status, COUNT(1) AS count
FROM `+tableName+`
WHERE campaign_id = ?
GROUP BY status`, campaignRecID); err != nil {
		return out, err
	}
	for _, row := range rows {
		out.LedgerTotal += row.Count
		switch row.Status {
		case "sent":
			out.Sent = row.Count
		case "pending":
			out.Pending = row.Count
		case "inflight":
			out.Inflight = row.Count
		case "skipped":
			out.Skipped = row.Count
		}
	}

	return out, nil
}

// RecoverMissing inserts pending ledger rows for currently eligible subscribers
// who are not yet represented in the ledger, resets stranded inflight rows, and
// reconciles campaign counters. Existing sent and skipped rows are preserved.
func RecoverMissing(db sqlx.ExtContext, campaignRowID int, campaignRecID string) (RecoverStats, error) {
	out, err := RecoveryStats(db, campaignRecID)
	if err != nil {
		return out, err
	}

	inserted, err := insertEligiblePending(db, campaignRecID)
	if err != nil {
		return out, err
	}
	out.Inserted = inserted

	reset, err := ResetInflight(db, campaignRecID)
	if err != nil {
		return out, err
	}
	out.ResetInflight = reset

	if err := FinalizeCampaignStats(db, campaignRowID, campaignRecID); err != nil {
		return out, err
	}

	updated, err := RecoveryStats(db, campaignRecID)
	if err != nil {
		return out, err
	}
	updated.Inserted = out.Inserted
	updated.ResetInflight = out.ResetInflight
	return updated, nil
}

// BackfillIfEmpty resumes an interrupted first fill. A completed ledger is a
// snapshot: never append newly eligible recipients just because a pipe resumed.
func BackfillIfEmpty(db sqlx.ExtContext, campaignRowID int, campaignRecID string) (bool, error) {
	ctx := context.Background()
	var complete bool
	if err := sqlx.GetContext(ctx, db, &complete, `
SELECT EXISTS(SELECT 1 FROM `+tableName+` WHERE campaign_id=?)
 AND NOT EXISTS(SELECT 1 FROM campaign_ledger_backfills WHERE campaign_id=?)`, campaignRecID, campaignRecID); err != nil {
		return false, err
	}
	if complete {
		return false, nil
	}

	// Keep the marker across chunk commits, process restarts and count errors.
	if _, err := db.ExecContext(ctx, `INSERT OR IGNORE INTO campaign_ledger_backfills(campaign_id) VALUES (?)`, campaignRecID); err != nil {
		return false, err
	}
	if _, err := insertEligiblePending(db, campaignRecID); err != nil {
		return false, err
	}

	if _, err := db.ExecContext(ctx, `
UPDATE campaigns
SET to_send = (SELECT COUNT(1) FROM `+tableName+` WHERE campaign_id = ?),
    updated = (strftime('%Y-%m-%d %H:%M:%fZ', 'now'))
WHERE rowid = ?`, campaignRecID, campaignRowID); err != nil {
		return false, err
	}

	if _, err := db.ExecContext(ctx, `DELETE FROM campaign_ledger_backfills WHERE campaign_id=?`, campaignRecID); err != nil {
		return false, err
	}
	return true, nil
}

// NextPending claims up to limit pending rows (pending → inflight) and returns those subscribers.
// hasMore is true if additional pending rows remain after this claim. Uses a transaction so
// overlapping NextSubscribers calls cannot claim the same recipients.
func NextPending(db *pbdb.DB, campaignRecID string, limit int) ([]SubscriberRow, bool, error) {
	ctx := context.Background()
	if limit < 1 {
		limit = 1
	}

	tx, err := db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, false, err
	}
	defer tx.Rollback()

	var source string
	var sampling, testing, limited bool
	if err := tx.QueryRow(`SELECT non_opener_source, COALESCE(json_extract(subject_test,'$.winner')='',0), json_extract(subject_test,'$.winner') IS NOT NULL, COALESCE(json_extract(delivery_rules,'$.gap'),0)>0 FROM campaigns WHERE id=?`, campaignRecID).Scan(&source, &sampling, &testing, &limited); err != nil {
		return nil, false, err
	}
	filter := ""
	if sampling {
		filter = " AND subject_variant != ''"
	}
	var rowIDs []int64
	for {
		rowIDs = nil
		if err := sqlx.SelectContext(ctx, tx, &rowIDs, `
SELECT rowid FROM `+tableName+`
WHERE campaign_id = ? AND status = 'pending'`+filter+`
ORDER BY created, id
LIMIT ?`, campaignRecID, limit+1); err != nil {
			return nil, false, err
		}
		if (source == "" && !testing && !limited) || len(rowIDs) == 0 {
			break
		}
		// Recheck only the pending batch, including current consent and tag filters.
		eligible, args, err := eligibleQueryArgs(tx, campaignRecID, false)
		if err != nil {
			return nil, false, err
		}
		ids, err := json.Marshal(rowIDs)
		if err != nil {
			return nil, false, err
		}
		result, err := tx.Exec(`DELETE FROM campaign_send_ledger
 WHERE rowid IN (SELECT value FROM json_each(?)) AND status='pending'
 AND NOT EXISTS (`+eligible+` AND s.id=campaign_send_ledger.subscriber_id)`, append([]any{string(ids)}, args...)...)
		if err != nil {
			return nil, false, err
		}
		removed, err := result.RowsAffected()
		if err != nil {
			return nil, false, err
		}
		if removed == 0 {
			break
		}
	}
	hasMore := len(rowIDs) > limit
	if hasMore {
		rowIDs = rowIDs[:limit]
	}
	if len(rowIDs) == 0 {
		if err := tx.Commit(); err != nil {
			return nil, false, err
		}
		return nil, false, nil
	}

	ph := placeholders(len(rowIDs))
	args := make([]any, 0, len(rowIDs))
	for _, id := range rowIDs {
		args = append(args, id)
	}
	q := `UPDATE ` + tableName + ` SET status = 'inflight', updated = (strftime('%Y-%m-%d %H:%M:%fZ', 'now')) WHERE rowid IN (` + ph + `)`
	if _, err := tx.ExecContext(ctx, q, args...); err != nil {
		return nil, false, err
	}

	q2 := `
SELECT s.rowid AS id,
       csl.subject_variant, COALESCE(csl.message_id, '') AS message_id,
       s.id AS record_id,
       s.created AS created_at,
       s.updated AS updated_at,
       s.uuid,
       s.email,
       COALESCE(s.phone, '') AS phone,
       s.first_name,
       s.last_name,
       s.name,
       s.attribs,
       s.status
FROM ` + tableName + ` csl
JOIN subscribers s ON s.id = csl.subscriber_id
WHERE csl.campaign_id = ? AND csl.rowid IN (` + ph + `)`
	args2 := make([]any, 0, len(rowIDs)+1)
	args2 = append(args2, campaignRecID)
	for _, id := range rowIDs {
		args2 = append(args2, id)
	}
	var rows []SubscriberRow
	if err := sqlx.SelectContext(ctx, tx, &rows, q2, args2...); err != nil {
		return nil, false, err
	}

	if err := tx.Commit(); err != nil {
		return nil, false, err
	}
	return rows, hasMore, nil
}

func placeholders(n int) string {
	if n < 1 {
		return ""
	}
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}

// RollbackInflight marks an inflight row back to pending after a failed send attempt.
func RollbackInflight(db sqlx.ExecerContext, campaignRecID, subscriberRecID string) error {
	ctx := context.Background()
	_, err := db.ExecContext(ctx, `
UPDATE `+tableName+`
SET status = 'pending', updated = (strftime('%Y-%m-%d %H:%M:%fZ', 'now'))
WHERE campaign_id = ? AND subscriber_id = ? AND status = 'inflight'`, campaignRecID, subscriberRecID)
	return err
}

// ResetInflight rolls every inflight row for a campaign back to pending. Called when a
// pipe starts so rows stranded by a previous paused/cancelled/crashed run get picked up
// again, and when a pipe's cleanup routine reaches a naturally finished campaign so no
// subscriber is left permanently claimed as inflight. Returns the number of rows reset.
func ResetInflight(db sqlx.ExecerContext, campaignRecID string) (int64, error) {
	ctx := context.Background()
	res, err := db.ExecContext(ctx, `
UPDATE `+tableName+`
SET status = 'pending', updated = (strftime('%Y-%m-%d %H:%M:%fZ', 'now'))
WHERE campaign_id = ? AND status = 'inflight'`, campaignRecID)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return n, nil
}

// MarkInflightSent flips every inflight row for a campaign to sent. Used by the admin
// "resolve stranded inflight" flow when the operator is confident the messages did go
// out (e.g. Quo accepted them) but MarkSent never ran to close the ledger loop.
// Returns the number of rows updated.
func MarkInflightSent(db sqlx.ExecerContext, campaignRecID string) (int64, error) {
	ctx := context.Background()
	res, err := db.ExecContext(ctx, `
UPDATE `+tableName+`
SET status = 'sent', updated = (strftime('%Y-%m-%d %H:%M:%fZ', 'now'))
WHERE campaign_id = ? AND status = 'inflight'`, campaignRecID)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return n, nil
}

// MarkSent sets the ledger row to sent for this campaign + subscriber pair.
// Only rows in status inflight are updated, so a row already marked sent is never changed again.
func MarkSent(db sqlx.ExecerContext, campaignRecID, subscriberRecID string) error {
	ctx := context.Background()
	_, err := db.ExecContext(ctx, `
UPDATE `+tableName+`
SET status = 'sent', updated = (strftime('%Y-%m-%d %H:%M:%fZ', 'now'))
WHERE campaign_id = ? AND subscriber_id = ? AND status = 'inflight'`, campaignRecID, subscriberRecID)
	return err
}

// MarkSentBatch is MarkSent for many subscribers of one campaign in a single
// statement (one write transaction). Like MarkSent it only touches inflight rows.
func MarkSentBatch(db sqlx.ExecerContext, campaignRecID string, subscriberRecIDs []string) error {
	if len(subscriberRecIDs) == 0 {
		return nil
	}
	ids, err := json.Marshal(subscriberRecIDs)
	if err != nil {
		return err
	}
	_, err = db.ExecContext(context.Background(), `
UPDATE `+tableName+`
SET status = 'sent', updated = (strftime('%Y-%m-%d %H:%M:%fZ', 'now'))
WHERE campaign_id = ? AND status = 'inflight'
  AND subscriber_id IN (SELECT value FROM json_each(?))`, campaignRecID, string(ids))
	return err
}

// MarkSkipped sets the ledger row to skipped for this campaign + subscriber pair.
// Used for permanent per-recipient failures (opted-out, invalid number, etc.)
// so NextPending does not retry them. Only inflight rows are updated.
func MarkSkipped(db sqlx.ExecerContext, campaignRecID, subscriberRecID string) error {
	ctx := context.Background()
	_, err := db.ExecContext(ctx, `
UPDATE `+tableName+`
SET status = 'skipped', updated = (strftime('%Y-%m-%d %H:%M:%fZ', 'now'))
WHERE campaign_id = ? AND subscriber_id = ? AND status = 'inflight'`, campaignRecID, subscriberRecID)
	return err
}

// SkipPendingSMSForSubscribers marks pending Quo campaign ledger rows as skipped
// for the given subscribers so later SMS campaigns do not claim and POST them.
// Email campaigns and inflight rows (already claimed by a worker) are left alone.
func SkipPendingSMSForSubscribers(db sqlx.ExecerContext, subscriberRecIDs []string) (int64, error) {
	ids := make([]string, 0, len(subscriberRecIDs))
	seen := make(map[string]struct{}, len(subscriberRecIDs))
	for _, id := range subscriberRecIDs {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return 0, nil
	}

	args := make([]any, 0, len(ids)+1)
	for _, id := range ids {
		args = append(args, id)
	}
	args = append(args, models.CampaignMessengerQuo)

	ctx := context.Background()
	res, err := db.ExecContext(ctx, `
UPDATE `+tableName+`
SET status = 'skipped', updated = (strftime('%Y-%m-%d %H:%M:%fZ', 'now'))
WHERE status = 'pending'
  AND subscriber_id IN (`+placeholders(len(ids))+`)
  AND campaign_id IN (
    SELECT id FROM campaigns WHERE trim(COALESCE(messenger, '')) = ?
  )`, args...)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return n, nil
}

// SyncToSendFromLedger sets campaigns.to_send from the ledger row count when the ledger
// already has rows (e.g. subscriber_lists hooks ran before the first backfill).
func SyncToSendFromLedger(db sqlx.ExecerContext, campaignRowID int, campaignRecID string) error {
	ctx := context.Background()
	_, err := db.ExecContext(ctx, `
UPDATE campaigns SET
  to_send = (SELECT COUNT(1) FROM `+tableName+` WHERE campaign_id = ?),
  updated = (strftime('%Y-%m-%d %H:%M:%fZ', 'now'))
WHERE rowid = ?
  AND EXISTS (SELECT 1 FROM `+tableName+` WHERE campaign_id = ? LIMIT 1)`, campaignRecID, campaignRowID, campaignRecID)
	return err
}

// FinalizeCampaignStats writes authoritative to_send and sent counts from the ledger
// into the campaigns row (by rowid). Skipped recipients count as completed so a
// campaign that opted out many numbers still reports 100% progress.
func FinalizeCampaignStats(db sqlx.ExecerContext, campaignRowID int, campaignRecID string) error {
	ctx := context.Background()
	_, err := db.ExecContext(ctx, `
UPDATE campaigns SET
  to_send = (SELECT COUNT(1) FROM `+tableName+` WHERE campaign_id = ?),
  sent = (SELECT COUNT(1) FROM `+tableName+` WHERE campaign_id = ? AND status IN ('sent', 'skipped')),
  updated = (strftime('%Y-%m-%d %H:%M:%fZ', 'now'))
WHERE rowid = ?`, campaignRecID, campaignRecID, campaignRowID)
	return err
}

// Active follow-ups still need the original's recipients and the delivery
// evidence of earlier siblings for deduplication. Drafts do not pin history.
const noActiveFollowUp = ` AND NOT EXISTS (
 SELECT 1 FROM campaigns f WHERE f.status IN ('scheduled','running','paused')
 AND f.non_opener_source != '' AND (f.non_opener_source IN (c.id,c.non_opener_source)
 OR EXISTS (SELECT 1 FROM json_each(f.activity_rules,'$.extra') r WHERE json_extract(r.value,'$.source') IN (c.id,c.non_opener_source)))
)`

// CleanupSentOlderThan reconciles campaign counters from the ledger and then deletes old
// sent/skipped rows for completed campaigns.
//
// Only ledger rows that are:
//   - status IN ('sent', 'skipped')
//   - older than olderThan (based on updated timestamp)
//   - attached to campaigns in status finished/cancelled
//
// are deleted.
//
// It returns (deletedRows, reconciledCampaigns, error).
func CleanupSentOlderThan(db *pbdb.DB, olderThan time.Time) (int, int, error) {
	ctx := context.Background()
	cutoff := olderThan.UTC().Format("2006-01-02 15:04:05.000Z")

	// Use the retention index to find one matching row per terminal campaign.
	var campaigns []string
	if err := db.SelectContext(ctx, &campaigns, `
SELECT c.id FROM campaigns c WHERE c.status IN ('finished','cancelled')`+noActiveFollowUp+`
AND EXISTS (SELECT 1 FROM `+tableName+` l WHERE l.campaign_id=c.id
AND l.status IN ('sent','skipped') AND l.updated != '' AND l.updated <= ?)`, cutoff); err != nil {
		return 0, 0, err
	}

	const chunk = 5000
	deleted, reconciled := 0, 0
	for _, id := range campaigns {
		// An interrupted cleanup or an earlier retention window may already
		// have removed completed rows. Never lower the saved lifetime totals.
		res, err := db.ExecContext(ctx, `
UPDATE campaigns SET
 to_send=MAX(COALESCE(to_send,0),(SELECT COUNT(*) FROM `+tableName+` WHERE campaign_id=?)),
 sent=MAX(COALESCE(sent,0),(SELECT COUNT(*) FROM `+tableName+` WHERE campaign_id=? AND status IN ('sent','skipped')))
WHERE id=? AND status IN ('finished','cancelled')`, id, id, id)
		if err != nil {
			return deleted, reconciled, err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return deleted, reconciled, err
		}
		if n == 0 {
			continue
		}
		reconciled++
		for {
			// Each delete commits independently. Recheck status on every chunk.
			res, err := db.ExecContext(ctx, `
DELETE FROM `+tableName+` WHERE rowid IN (
 SELECT rowid FROM `+tableName+` WHERE campaign_id=? AND status IN ('sent','skipped')
 AND updated != '' AND updated <= ?
 AND EXISTS (SELECT 1 FROM campaigns c WHERE c.id=? AND c.status IN ('finished','cancelled')`+noActiveFollowUp+`)
 ORDER BY updated LIMIT ?)`, id, cutoff, id, chunk)
			if err != nil {
				return deleted, reconciled, err
			}
			n, err := res.RowsAffected()
			if err != nil {
				return deleted, reconciled, err
			}
			deleted += int(n)
			if n < chunk {
				break
			}
		}
	}
	return deleted, reconciled, nil
}

// InsertPendingIfEligible adds a ledger row when subscriber_lists gains an eligible membership
// for a list that belongs to an active campaign. Uses INSERT OR IGNORE for idempotency.
func InsertPendingIfEligible(db sqlx.ExtContext, listRecordID, subscriberRecordID string) error {
	ctx := context.Background()

	q := `
SELECT c.id
FROM campaigns c
JOIN campaign_lists cl ON cl.campaign_id = c.id AND cl.list_id = ?
JOIN lists l ON l.id = cl.list_id
JOIN subscriber_lists sl ON sl.list_id = cl.list_id AND sl.subscriber_id = ?
JOIN subscribers s ON s.id = sl.subscriber_id
WHERE c.status IN ('scheduled', 'running', 'paused')
  AND (c.non_opener_source = '' OR EXISTS (SELECT 1 FROM campaign_send_ledger queued WHERE queued.campaign_id=c.id))
  AND s.status != 'blocklisted'`
	q += RecipientMembershipSQL()

	var campaignIDs []string
	if err := sqlx.SelectContext(ctx, db, &campaignIDs, q, listRecordID, subscriberRecordID); err != nil {
		return err
	}

	filteredCampaignIDs := make([]string, 0, len(campaignIDs))
	for _, campaignID := range campaignIDs {
		includeTags, excludeTags, err := campaignTagFilters(db, campaignID)
		if err != nil {
			return err
		}
		matches, err := subscriberMatchesTagFilters(db, subscriberRecordID, includeTags, excludeTags)
		if err != nil {
			return err
		}
		if matches {
			filteredCampaignIDs = append(filteredCampaignIDs, campaignID)
		}
	}
	campaignIDs = filteredCampaignIDs

	now := time.Now().UTC().Format("2006-01-02 15:04:05.000Z")
	for _, cid := range campaignIDs {
		id := security.RandomString(15)
		messageID := ledgerMessageID(id)
		_, err := db.ExecContext(ctx, `
INSERT OR IGNORE INTO `+tableName+` (id, campaign_id, subscriber_id, message_id, status, created, updated)
VALUES (?, ?, ?, ?, 'pending', ?, ?)`, id, cid, subscriberRecordID, messageID, now, now)
		if err != nil && !isUniqueViolation(err) {
			return err
		}
	}
	return nil
}

// GetMessageID returns the campaign_send_ledger message_id for the given campaign/subscriber pair.
// Legacy rows with empty message_id are lazily populated using a deterministic value derived from ledger id.
func GetMessageID(db sqlx.ExtContext, campaignRecID, subscriberRecID string) (string, error) {
	ctx := context.Background()
	campaignRecID = strings.TrimSpace(campaignRecID)
	subscriberRecID = strings.TrimSpace(subscriberRecID)
	if campaignRecID == "" || subscriberRecID == "" {
		return "", nil
	}

	row := struct {
		ID        string `db:"id"`
		MessageID string `db:"message_id"`
	}{}
	err := sqlx.GetContext(ctx, db, &row, `
SELECT id, COALESCE(message_id, '') AS message_id
FROM `+tableName+`
WHERE campaign_id = ? AND subscriber_id = ?
LIMIT 1`, campaignRecID, subscriberRecID)
	if err != nil {
		if err == sql.ErrNoRows {
			return "", nil
		}
		return "", err
	}

	messageID := normalizeMessageID(row.MessageID)
	if messageID != "" {
		return messageID, nil
	}

	messageID = ledgerMessageID(row.ID)
	if messageID == "" {
		return "", nil
	}
	_, err = db.ExecContext(ctx, `
UPDATE `+tableName+`
SET message_id = ?, updated = (strftime('%Y-%m-%d %H:%M:%fZ', 'now'))
WHERE id = ? AND (message_id IS NULL OR trim(message_id) = '')`, messageID, row.ID)
	if err != nil {
		return "", err
	}

	return messageID, nil
}

func isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "unique") || strings.Contains(msg, "constraint")
}

func campaignTagFilters(db sqlx.ExtContext, campaignRecID string) ([]string, []string, error) {
	ctx := context.Background()
	row := struct {
		Include []byte `db:"include_tags"`
		Exclude []byte `db:"exclude_tags"`
	}{}
	if err := sqlx.GetContext(ctx, db, &row, `
SELECT
  COALESCE(c.include_tags, '[]') AS include_tags,
  COALESCE(c.exclude_tags, '[]') AS exclude_tags
FROM campaigns c
WHERE c.id = ?
LIMIT 1`, campaignRecID); err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "no such column") {
			return nil, nil, nil
		}
		return nil, nil, err
	}
	return decodeTagFilterJSON(row.Include), decodeTagFilterJSON(row.Exclude), nil
}

func decodeTagFilterJSON(raw []byte) []string {
	if len(raw) == 0 {
		return nil
	}
	var tags []string
	if err := json.Unmarshal(raw, &tags); err != nil {
		return nil
	}
	return normalizeTagFilterSet(tags)
}

func normalizeTagFilterSet(tags []string) []string {
	if len(tags) == 0 {
		return nil
	}
	seen := map[string]struct{}{}
	out := make([]string, 0, len(tags))
	for _, raw := range tags {
		tag := strings.ToLower(strings.TrimSpace(raw))
		if tag == "" {
			continue
		}
		if _, ok := seen[tag]; ok {
			continue
		}
		seen[tag] = struct{}{}
		out = append(out, tag)
	}
	return out
}

func sqliteSubscriberTagFilterClause(includeTags, excludeTags []string) (string, []any) {
	args := []any{}
	var b strings.Builder

	if len(includeTags) > 0 {
		b.WriteString(`
  AND EXISTS (
    SELECT 1
    FROM json_each(COALESCE(json_extract(s.attribs, '$.tags'), '[]')) jt
    WHERE lower(trim(CAST(jt.value AS TEXT))) IN (` + placeholders(len(includeTags)) + `)
  )`)
		for _, tag := range includeTags {
			args = append(args, tag)
		}
	}

	if len(excludeTags) > 0 {
		b.WriteString(`
  AND NOT EXISTS (
    SELECT 1
    FROM json_each(COALESCE(json_extract(s.attribs, '$.tags'), '[]')) jt
    WHERE lower(trim(CAST(jt.value AS TEXT))) IN (` + placeholders(len(excludeTags)) + `)
  )`)
		for _, tag := range excludeTags {
			args = append(args, tag)
		}
	}

	return b.String(), args
}

func subscriberMatchesTagFilters(db sqlx.ExtContext, subscriberRecID string, includeTags, excludeTags []string) (bool, error) {
	if len(includeTags) == 0 && len(excludeTags) == 0 {
		return true, nil
	}
	ctx := context.Background()

	args := []any{subscriberRecID}
	q := `
SELECT EXISTS (
  SELECT 1
  FROM subscribers s
  WHERE s.id = ?`

	includeClause, includeArgs := sqliteSubscriberTagFilterClause(includeTags, nil)
	excludeClause, excludeArgs := sqliteSubscriberTagFilterClause(nil, excludeTags)
	q += includeClause
	q += excludeClause
	q += `
)`
	args = append(args, includeArgs...)
	args = append(args, excludeArgs...)

	var matches bool
	if err := sqlx.GetContext(ctx, db, &matches, q, args...); err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "no such function: json_extract") {
			return true, nil
		}
		return false, err
	}
	return matches, nil
}

// draftAudienceSQL is shared by the live count and the recipient picker.
// Project only the fields needed by each caller.
func draftAudienceSQL(o models.Campaign, lists []string, projection string, projectionArgs ...any) (string, []any, error) {
	raw, err := json.Marshal(lists)
	if err != nil {
		return "", nil, err
	}
	tags, tagArgs := sqliteSubscriberTagFilterClause(normalizeTagFilterSet(o.IncludeTags), normalizeTagFilterSet(o.ExcludeTags))
	rules, err := json.Marshal(o.ActivityRules)
	if err != nil {
		return "", nil, err
	}
	delivery, err := json.Marshal(o.DeliveryRules)
	if err != nil {
		return "", nil, err
	}
	args := []any{o.RecordID, o.Type, o.Messenger, o.NonOpenerSource, o.Engagement, string(rules), string(delivery)}
	args = append(args, projectionArgs...)
	args = append(args, string(raw))
	q := `WITH draft(id,type,messenger,non_opener_source,engagement,activity_rules,delivery_rules) AS (VALUES(?,?,?,?,?,?,?))
 SELECT ` + projection + ` FROM draft c JOIN json_each(?) selected
 JOIN lists l ON l.id=selected.value JOIN subscriber_lists sl ON sl.list_id=l.id
 JOIN subscribers s ON s.id=sl.subscriber_id WHERE s.status!='blocklisted'` + RecipientMembershipSQL() + tags
	return q, append(args, tagArgs...), nil
}

func EstimateAudience(ctx context.Context, db sqlx.ExtContext, o models.Campaign, lists []string) (int, error) {
	q, args, err := draftAudienceSQL(o, lists, "COUNT(DISTINCT s.id)")
	if err != nil {
		return 0, err
	}
	var n int
	err = sqlx.GetContext(ctx, db, &n, q, args...)
	return n, err
}

type AudienceRecipient struct {
	Emails  int    `json:"emails,omitempty" db:"emails"`
	Name    string `json:"name"`
	Address string `json:"address"`
}

const AudiencePageSize = 25

func PreviewAudience(ctx context.Context, db sqlx.ExtContext, o models.Campaign, lists []string, search string, page int, fatigue ...FatigueScope) ([]AudienceRecipient, error) {
	address := "s.email"
	if o.Messenger == models.CampaignMessengerQuo {
		address = "s.phone"
	}
	q, args, err := draftAudienceSQL(o, lists, `s.id AS sid, COALESCE(s.name,'') AS name, `+address+` AS address`)
	if err != nil {
		return nil, err
	}
	if term := strings.TrimSpace(search); term != "" {
		q += ` AND (instr(lower(s.name),lower(?))>0 OR instr(lower(` + address + `),lower(?))>0)`
		args = append(args, term, term)
	}
	q += ` GROUP BY s.id`
	if len(fatigue) > 0 {
		q = `WITH audience(id,name,address) AS MATERIALIZED (` + q + `) SELECT name,address,emails FROM audience a JOIN (` + fatigueSQL + `) f ON f.subscriber_id=a.id ORDER BY emails DESC,address COLLATE NOCASE,a.id`
		args = append(args, fatigue[0].args(o.RecordID)...)
	} else {
		q = `SELECT name,address FROM (` + q + `) ORDER BY address COLLATE NOCASE,sid`
	}
	q += " LIMIT ? OFFSET ?"
	rows := []AudienceRecipient{}
	err = sqlx.SelectContext(ctx, db, &rows, q, append(args, AudiencePageSize+1, (page-1)*AudiencePageSize)...)
	return rows, err
}
