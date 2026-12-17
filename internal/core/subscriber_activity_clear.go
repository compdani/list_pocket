package core

import (
	"encoding/json"

	"github.com/compdani/list_pocket/internal/apperr"
)

// ActivitySelection uses the same filters as the subscriber table. Record IDs
// and query selectors are mutually exclusive at the HTTP boundary.
type ActivitySelection struct {
	RecordIDs             []string
	Search, Query, Status string
	Filters               json.RawMessage
	ListIDs               []int
	Expected              int
}

func (c *Core) ClearSubscriberActivity(kind string, sel ActivitySelection, unrestricted bool, allowed []string) (int64, error) {
	var table string
	switch kind {
	case "conversions":
		table = "campaign_conversions"
	case "views":
		table = "campaign_views"
	case "clicks":
		table = "link_clicks"
	default:
		return 0, apperr.BadRequest("Invalid activity type")
	}
	if sel.Expected < 1 {
		return 0, apperr.BadRequest("Missing selection count")
	}
	// Compile before opening the transaction, as list rules can query the DB.
	where, args, err := c.subscriberFilterSQLite(sel.Search, sel.Query, sel.Filters, sel.ListIDs, sel.Status)
	if err != nil {
		return 0, err
	}
	tx, err := c.db.Beginx()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	ids := sel.RecordIDs
	if len(ids) == 0 {
		// Keep SQL search expressions out of the DELETE and permission check.
		if err := tx.Select(&ids, "SELECT subscribers.id FROM subscribers WHERE "+where, args...); err != nil {
			return 0, apperr.BadRequest("Invalid subscriber query")
		}
	}
	encoded, _ := json.Marshal(ids)
	scope := "id IN (SELECT value FROM json_each(?))"
	params := []any{string(encoded)}
	if !unrestricted {
		lists, _ := json.Marshal(allowed)
		scope += ` AND EXISTS (SELECT 1 FROM subscriber_lists sl WHERE sl.subscriber_id=subscribers.id AND sl.list_id IN (SELECT value FROM json_each(?)))`
		params = append(params, string(lists))
	}
	var count int
	if err := tx.Get(&count, "SELECT count(*) FROM subscribers WHERE "+scope, params...); err != nil {
		return 0, err
	}
	if count != len(ids) {
		return 0, apperr.Forbidden("Subscriber selection unavailable")
	}
	if count != sel.Expected {
		return 0, apperr.BadRequest("Selection changed. Refresh subscribers and try again.")
	}
	res, err := tx.Exec("DELETE FROM "+table+" WHERE subscriber_id IN (SELECT value FROM json_each(?))", string(encoded))
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	c.charts.mu.Lock()
	c.charts.byTZ = nil
	c.charts.mu.Unlock()
	return n, nil
}
