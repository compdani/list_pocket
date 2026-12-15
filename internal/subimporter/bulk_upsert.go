package subimporter

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/compdani/list_pocket/models"
	"github.com/gofrs/uuid/v5"
)

const bulkUpsertBatchSize = 500

// BulkUpsertOpt configures a synchronous JSON bulk upsert.
type BulkUpsertOpt struct {
	TagsAdd            []string
	TagsRemove         []string
	ListUpdate         []string
	ListRemove         []string
	SubscriptionStatus string
	OverrideDetails    bool
}

// BulkUpsertResult summarizes a bulk upsert run.
type BulkUpsertResult struct {
	Created      int `json:"created"`
	Updated      int `json:"updated"`
	Skipped      int `json:"skipped"`
	TagsUpdated  int `json:"tags_updated"`
	ListsRemoved int `json:"lists_removed"`
	ListsUpdated int `json:"lists_updated"`
}

// BulkUpsertContacts upserts contacts synchronously without using the CSV import session.
func (im *Importer) BulkUpsertContacts(contacts []SubReq, opt BulkUpsertOpt) (BulkUpsertResult, error) {
	var result BulkUpsertResult
	if len(contacts) == 0 {
		return result, nil
	}

	opt.TagsAdd = NormalizeImportTags(opt.TagsAdd)
	opt.TagsRemove = NormalizeImportTags(opt.TagsRemove)
	opt.ListUpdate = uniqueNonEmptyStrings(opt.ListUpdate)
	opt.ListRemove = uniqueNonEmptyStrings(opt.ListRemove)

	subStatus := opt.SubscriptionStatus
	if subStatus == "" {
		subStatus = models.SubscriptionStatusUnconfirmed
	}

	listUpdateJSON := "[]"
	if len(opt.ListUpdate) > 0 {
		b, err := json.Marshal(opt.ListUpdate)
		if err != nil {
			return result, err
		}
		listUpdateJSON = string(b)
	}

	overwrite := opt.OverrideDetails
	overwriteListStatus := len(opt.ListUpdate) > 0

	for i := 0; i < len(contacts); i += bulkUpsertBatchSize {
		end := i + bulkUpsertBatchSize
		if end > len(contacts) {
			end = len(contacts)
		}
		batch := contacts[i:end]

		tx, err := im.db.Begin()
		if err != nil {
			return result, err
		}

		batchResult, err := im.bulkUpsertContactsTx(tx, batch, opt, listUpdateJSON, subStatus, overwrite, overwriteListStatus)
		if err != nil {
			_ = tx.Rollback()
			return result, err
		}

		if err := tx.Commit(); err != nil {
			return result, err
		}

		result.Created += batchResult.Created
		result.Updated += batchResult.Updated
		result.Skipped += batchResult.Skipped
		result.TagsUpdated += batchResult.TagsUpdated
		result.ListsRemoved += batchResult.ListsRemoved
		result.ListsUpdated += batchResult.ListsUpdated
	}

	return result, nil
}

func (im *Importer) bulkUpsertContactsTx(tx *sql.Tx, contacts []SubReq, opt BulkUpsertOpt, listUpdateJSON, subStatus string, overwrite, overwriteListStatus bool) (BulkUpsertResult, error) {
	var result BulkUpsertResult

	// Prepare each statement once per transaction; they're closed by Commit/Rollback.
	var prepErr error
	prep := func(q string) *sql.Stmt {
		if prepErr != nil {
			return nil
		}
		st, err := tx.Prepare(q)
		prepErr = err
		return st
	}
	existsStmt := prep(`SELECT COUNT(1) FROM subscribers WHERE email = ?`)
	upsertStmt := prep(sqliteUpsertSubscriber)
	var listsStmt, tagsSelect, tagsUpdate, removeStmt *sql.Stmt
	if len(opt.ListUpdate) > 0 {
		listsStmt = prep(sqliteUpsertSubscriberLists)
	}
	if len(opt.TagsAdd) > 0 || len(opt.TagsRemove) > 0 {
		tagsSelect = prep(sqliteSelectAttribsByEmail)
		tagsUpdate = prep(sqliteUpdateAttribsByEmail)
	}
	if len(opt.ListRemove) > 0 {
		removeStmt = prep(removeSubscriberListsSQL(len(opt.ListRemove)))
	}
	if prepErr != nil {
		return result, prepErr
	}

	for _, contact := range contacts {
		email := contact.Email
		if email == "" {
			result.Skipped++
			continue
		}

		var n int
		if err := existsStmt.QueryRow(email).Scan(&n); err != nil {
			return result, err
		}
		existed := n > 0

		uu, err := uuid.NewV4()
		if err != nil {
			return result, err
		}

		if _, err = upsertStmt.Exec(
			uu, email, contact.Phone, contact.FirstName, contact.LastName, contact.Name, contact.Attribs,
			overwrite, overwrite, overwrite, overwrite, overwrite,
		); err != nil {
			return result, fmt.Errorf("upsert subscriber %q: %w", email, err)
		}

		if existed {
			result.Updated++
		} else {
			result.Created++
		}

		if listsStmt != nil {
			res, err := listsStmt.Exec(
				subStatus, subStatus, listUpdateJSON, email,
				overwriteListStatus, overwriteListStatus,
			)
			if err != nil {
				return result, fmt.Errorf("upsert lists for %q: %w", email, err)
			}
			n, _ := res.RowsAffected()
			result.ListsUpdated += int(n)
		}

		if tagsSelect != nil {
			if err := applyBulkTagChanges(tagsSelect, tagsUpdate, email, opt.TagsAdd, opt.TagsRemove); err != nil {
				return result, fmt.Errorf("update tags for %q: %w", email, err)
			}
			result.TagsUpdated++
		}

		if removeStmt != nil {
			args := make([]any, 0, len(opt.ListRemove)+1)
			args = append(args, email)
			for _, id := range opt.ListRemove {
				args = append(args, id)
			}
			res, err := removeStmt.Exec(args...)
			if err != nil {
				return result, fmt.Errorf("remove lists for %q: %w", email, err)
			}
			n, _ := res.RowsAffected()
			result.ListsRemoved += int(n)
		}
	}

	return result, nil
}

func applyBulkTagChanges(sel, upd *sql.Stmt, email string, tagsAdd, tagsRemove []string) error {
	var rawAttribs sql.NullString
	if err := sel.QueryRow(email).Scan(&rawAttribs); err != nil {
		return err
	}

	var attribs models.JSON
	if rawAttribs.Valid && rawAttribs.String != "" {
		if err := json.Unmarshal([]byte(rawAttribs.String), &attribs); err != nil {
			attribs = nil
		}
	}

	merged := ApplyImportTagChanges(attribs, tagsAdd, tagsRemove)
	_, err := upd.Exec(merged, email)
	return err
}

func removeSubscriberListsSQL(n int) string {
	return `DELETE FROM subscriber_lists
WHERE subscriber_id = (SELECT id FROM subscribers WHERE email = ?)
  AND list_id IN (?` + strings.Repeat(",?", n-1) + `)`
}

func uniqueNonEmptyStrings(in []string) []string {
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	return out
}
