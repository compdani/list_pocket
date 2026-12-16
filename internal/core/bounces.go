package core

import (
	"database/sql"
	"encoding/json"
	"github.com/compdani/list_pocket/internal/apperr"
	"strings"
	"time"

	"github.com/compdani/list_pocket/models"
)

var bounceQuerySortFields = []string{"email", "campaign_name", "source", "created_at", "type"}

type sqliteBounceRow struct {
	ID               string `db:"id"`
	Type             string `db:"type"`
	Source           string `db:"source"`
	Meta             []byte `db:"meta"`
	CreatedAt        string `db:"created_at"`
	Email            string `db:"email"`
	SubscriberUUID   string `db:"subscriber_uuid"`
	SubscriberID     string `db:"subscriber_id"`
	SubscriberStatus string `db:"subscriber_status"`
	Campaign         []byte `db:"campaign"`
	Total            int    `db:"total"`
}

func sqliteBounceRowToModel(row sqliteBounceRow) models.Bounce {
	var campaign *json.RawMessage
	if len(row.Campaign) > 0 && string(row.Campaign) != "null" {
		raw := json.RawMessage(append([]byte(nil), row.Campaign...))
		campaign = &raw
	}

	createdAt := time.Time{}
	if parsed := parseNullTime(row.CreatedAt); parsed.Valid {
		createdAt = parsed.Time
	}

	return models.Bounce{
		ID:               row.ID,
		Type:             row.Type,
		Source:           row.Source,
		Meta:             json.RawMessage(row.Meta),
		CreatedAt:        createdAt,
		Email:            row.Email,
		SubscriberUUID:   row.SubscriberUUID,
		SubscriberID:     row.SubscriberID,
		SubscriberStatus: row.SubscriberStatus,
		Campaign:         campaign,
		Total:            row.Total,
	}
}

// QueryBounces retrieves paginated bounce entries based on the given params.
// It also returns the total number of bounce records in the DB.
func (c *Core) QueryBounces(campID, subID int, source, typ, orderBy, order string, offset, limit int) ([]models.Bounce, int, error) {
	var (
		campRecordID string
		subRecordID  string
	)

	if campID > 0 {
		recordIDs, err := c.ResolveCampaignRecordIDs([]int{campID})
		if err != nil {
			return nil, 0, apperr.BadRequest(c.i18n.Ts("globals.messages.errorInvalidIDs", "error", dbErr(err)))
		}
		if len(recordIDs) > 0 {
			campRecordID = recordIDs[0]
		}
	}

	if subID > 0 {
		recordIDs, err := c.ResolveSubscriberRecordIDs([]int{subID})
		if err != nil {
			return nil, 0, apperr.BadRequest(c.i18n.Ts("globals.messages.errorInvalidIDs", "error", dbErr(err)))
		}
		if len(recordIDs) > 0 {
			subRecordID = recordIDs[0]
		}
	}

	return c.queryBouncesSQLite(campRecordID, subRecordID, source, typ, orderBy, order, offset, limit)
}

// GetBounce retrieves bounce entries based on the given params.
func (c *Core) GetBounce(id string) (models.Bounce, error) {
	out, _, err := c.queryBouncesSQLite("", "", "", "", "id", SortAsc, 0, 1, id)
	if err != nil {
		return models.Bounce{}, err
	}
	if len(out) == 0 {
		return models.Bounce{}, apperr.BadRequest(c.i18n.Ts("globals.messages.notFound", "name", "{globals.terms.bounce}"))
	}
	return out[0], nil
}

// RecordBounce records a new bounce.
func (c *Core) RecordBounce(b models.Bounce) error {
	return c.recordBounceSQLite(b)
}

// BlocklistBouncedSubscribers blocklists all bounced subscribers.
func (c *Core) BlocklistBouncedSubscribers() error {
	if _, err := c.db.Exec(`
			UPDATE subscribers
			SET status='blocklisted', updated=(strftime('%Y-%m-%d %H:%M:%fZ'))
			WHERE id IN (SELECT DISTINCT subscriber_id FROM bounces WHERE source NOT LIKE '` + models.ChannelMessengerPrefix + `%')
		`); err != nil {
		c.log.Printf("error blocklisting bounced subscribers: %v", err)
		return apperr.Internal(c.i18n.Ts("subscribers.errorBlocklisting", "error", err.Error()))
	}

	if _, err := c.db.Exec(`
			UPDATE subscriber_lists
			SET status='unsubscribed', updated=(strftime('%Y-%m-%d %H:%M:%fZ'))
			WHERE subscriber_id IN (SELECT DISTINCT subscriber_id FROM bounces WHERE source NOT LIKE '` + models.ChannelMessengerPrefix + `%')
		`); err != nil {
		c.log.Printf("error unsubscribing bounced subscriber lists: %v", err)
		return apperr.Internal(c.i18n.Ts("subscribers.errorBlocklisting", "error", err.Error()))
	}

	return nil
}

// DeleteBounce deletes a list.
func (c *Core) DeleteBounce(id string) error {
	return c.DeleteBounces([]string{id}, false)
}

// DeleteBounces deletes multiple lists.
func (c *Core) DeleteBounces(ids []string, all bool) error {
	if all {
		if _, err := c.db.Exec(`DELETE FROM bounces`); err != nil {
			c.log.Printf("error deleting bounces: %v", err)
			return apperr.Internal(c.i18n.Ts("globals.messages.errorDeleting", "name", "{globals.terms.list}", "error", dbErr(err)))
		}
		return nil
	}

	if len(ids) == 0 {
		return nil
	}

	q := `DELETE FROM bounces WHERE id IN (` + sqlitePlaceholders(len(ids)) + `)`
	args := make([]any, 0, len(ids))
	for _, id := range ids {
		args = append(args, id)
	}
	if _, err := c.db.Exec(q, args...); err != nil {
		c.log.Printf("error deleting bounces: %v", err)
		return apperr.Internal(c.i18n.Ts("globals.messages.errorDeleting", "name", "{globals.terms.list}", "error", dbErr(err)))
	}
	return nil
}

func (c *Core) queryBouncesSQLite(campRecordID, subRecordID, source, typ, orderBy, order string, offset, limit int, onlyIDs ...string) ([]models.Bounce, int, error) {
	if !strSliceContains(orderBy, bounceQuerySortFields) {
		orderBy = "created_at"
	}
	if order != SortAsc && order != SortDesc {
		order = SortDesc
	}

	sortCol := map[string]string{
		"email":         "s.email",
		"campaign_name": "c.name",
		"source":        "b.source",
		"created_at":    "b.created",
		"type":          "b.type",
		"id":            "b.id",
	}[orderBy]
	if sortCol == "" {
		sortCol = "b.created"
	}

	q := `
		SELECT 0 AS total,
			b.id,
			b.type,
			b.source,
			b.meta,
			b.created AS created_at,
			s.id AS subscriber_id,
			s.uuid AS subscriber_uuid,
			s.email AS email,
			s.status AS subscriber_status,
			CASE WHEN b.campaign_id IS NOT NULL
			     THEN json_object('id', c.id, 'name', c.name)
			     ELSE NULL END AS campaign,
			COALESCE(c.name, '') AS campaign_name
		FROM bounces b
		LEFT JOIN subscribers s ON s.id = b.subscriber_id
		LEFT JOIN campaigns c ON c.id = b.campaign_id
		WHERE 1=1`

	// Every filter is on bounces itself, so the total is counted without the
	// joins and separately from the page query: a COUNT(*) OVER() window would
	// materialize every match before LIMIT/OFFSET could stop on the index.
	where := ""
	args := []any{}
	if len(onlyIDs) > 0 && strings.TrimSpace(onlyIDs[0]) != "" {
		where += ` AND b.id = ?`
		args = append(args, onlyIDs[0])
	}
	if campRecordID != "" {
		where += ` AND b.campaign_id = ?`
		args = append(args, campRecordID)
	}
	if subRecordID != "" {
		where += ` AND b.subscriber_id = ?`
		args = append(args, subRecordID)
	}
	if source != "" {
		where += ` AND b.source = ?`
		args = append(args, source)
	}

	if typ != "" {
		where += " AND b.type = ?"
		args = append(args, typ)
	}
	total := -1
	if limit > 0 {
		total = 0
		if err := c.db.Get(&total, `SELECT COUNT(*) FROM bounces b WHERE 1=1`+where, args...); err != nil {
			c.log.Printf("error counting bounces: %v", err)
			return nil, 0, apperr.Internal(c.i18n.Ts("globals.messages.errorFetching", "name", "{globals.terms.bounce}", "error", dbErr(err)))
		}
	}

	q += where + ` ORDER BY ` + sortCol + ` ` + strings.ToUpper(order)
	if limit > 0 {
		q += ` LIMIT ? OFFSET ?`
		args = append(args, limit, offset)
	}

	rows := []sqliteBounceRow{}
	if err := c.db.Select(&rows, q, args...); err != nil {
		c.log.Printf("error fetching bounces: %v", err)
		return nil, 0, apperr.Internal(c.i18n.Ts("globals.messages.errorFetching", "name", "{globals.terms.bounce}", "error", dbErr(err)))
	}

	out := make([]models.Bounce, 0, len(rows))
	for _, row := range rows {
		out = append(out, sqliteBounceRowToModel(row))
	}
	if total < 0 {
		total = len(out)
	}
	return out, total, nil
}

func (c *Core) recordBounceSQLite(b models.Bounce) error {
	// A plugin channel's bounce says nothing about the subscriber's email, so the
	// email bounce actions must not run for it. It's only recorded.
	channelBounce := strings.HasPrefix(b.Source, models.ChannelMessengerPrefix)
	action, ok := c.consts.BounceActions[b.Type]
	if !ok && !channelBounce {
		return apperr.BadRequest(c.i18n.Ts("globals.messages.invalidData") + ": " + b.Type)
	}

	tx, err := c.db.Beginx()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var sub struct {
		ID     string `db:"id"`
		Status string `db:"status"`
	}

	if b.SubscriberUUID != "" {
		err = tx.Get(&sub, `SELECT id, status FROM subscribers WHERE uuid = ? LIMIT 1`, b.SubscriberUUID)
	} else {
		err = tx.Get(&sub, `SELECT id, status FROM subscribers WHERE email = ? LIMIT 1`, b.Email)
	}
	if err == sql.ErrNoRows {
		c.log.Printf("bounced subscriber (%s / %s) not found", b.SubscriberUUID, b.Email)
		return nil
	}
	if err != nil {
		c.log.Printf("error recording bounce: %v", err)
		return err
	}

	campID := ""
	if mid := normalizeMessageID(b.MessageID); mid != "" {
		_ = tx.Get(&campID, `SELECT campaign_id FROM campaign_send_ledger WHERE message_id = ? LIMIT 1`, mid)
	}
	if campID == "" && b.CampaignUUID != "" {
		v := strings.TrimSpace(b.CampaignUUID)
		_ = tx.Get(&campID, `SELECT id FROM campaigns WHERE id = ? LIMIT 1`, v)
		if campID == "" {
			_ = tx.Get(&campID, `SELECT id FROM campaigns WHERE uuid = ? LIMIT 1`, v)
		}
	}
	if campID == "" && (strings.TrimSpace(b.MessageID) != "" || strings.TrimSpace(b.CampaignUUID) != "") {
		c.log.Printf("bounce linkage unresolved: source=%q subscriber=%q email=%q message_id=%q campaign_ref=%q", b.Source, b.SubscriberUUID, b.Email, b.MessageID, b.CampaignUUID)
	}

	var num int
	if err := tx.Get(&num, `SELECT COUNT(*) + 1 AS num FROM bounces WHERE subscriber_id = ? AND type = ?`, sub.ID, b.Type); err != nil {
		c.log.Printf("error counting bounces: %v", err)
		return err
	}

	if !channelBounce && sub.Status != models.SubscriberStatusBlockListed && num >= action.Count {
		switch action.Action {
		case "blocklist":
			if _, err := tx.Exec(`UPDATE subscribers SET status='blocklisted', updated=(strftime('%Y-%m-%d %H:%M:%fZ')) WHERE id = ?`, sub.ID); err != nil {
				return err
			}
		case "unsubscribe":
			if _, err := tx.Exec(`UPDATE subscriber_lists SET status='unsubscribed', updated=(strftime('%Y-%m-%d %H:%M:%fZ')) WHERE subscriber_id = ?`, sub.ID); err != nil {
				return err
			}
		case "delete":
			if _, err := tx.Exec(`DELETE FROM subscribers WHERE id = ?`, sub.ID); err != nil {
				return err
			}
		}
	}

	// Same behavior as legacy query: don't insert if already blocklisted or if over threshold.
	if channelBounce || (sub.Status != models.SubscriberStatusBlockListed && num <= action.Count) {
		meta := b.Meta
		if len(meta) == 0 {
			meta = json.RawMessage(`{}`)
		}
		createdAt := b.CreatedAt
		if createdAt.IsZero() {
			createdAt = time.Now()
		}

		if campID == "" && (b.Source == "sendgrid" || b.Source == "brevo" || channelBounce) {
			// campaign_id is required by schema; skip unresolved provider records.
			c.log.Printf("skipping bounce: missing/unknown campaign_id (source=%q campaign_uuid=%q subscriber=%q)", b.Source, b.CampaignUUID, b.Email)
		} else {
			if _, err := tx.Exec(`
				INSERT INTO bounces (subscriber_id, campaign_id, type, source, meta, created)
				VALUES (?, NULLIF(?, ''), ?, ?, ?, ?)`,
				sub.ID, campID, b.Type, b.Source, meta, createdAt.UTC().Format("2006-01-02 15:04:05")); err != nil {
				c.log.Printf("error recording bounce: %v", err)
				return err
			}
		}
	}

	return tx.Commit()
}
