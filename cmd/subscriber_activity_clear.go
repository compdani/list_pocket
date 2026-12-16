package main

import (
	"net/url"
	"strings"

	pbcore "ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/compdani/list_pocket/internal/apperr"
	"github.com/compdani/list_pocket/internal/auth"
	"github.com/compdani/list_pocket/internal/core"
)

func (a *App) ClearSubscriberActivity(re *pbcore.RequestEvent) error {
	user := auth.GetUserRE(re)
	var sel core.ActivitySelection
	if id := pathParam(re, "id"); id != "" {
		sel.RecordIDs = []string{id}
		sel.Expected = 1
	} else {
		var req struct {
			subQueryReq
			Expected int `json:"expected"`
		}
		if err := bindJSON(re, &req); err != nil {
			return err
		}
		sel.Expected = req.Expected
		sel.Search = strings.TrimSpace(req.Search)
		sel.Query = formatSQLExp(req.Query)
		sel.Filters = req.Filters
		sel.Status = req.SubscriptionStatus
		sel.RecordIDs = uniqueNonEmptyStrings(req.SubscriberRecordIDs)
		filtered := sel.Search != "" || sel.Query != "" || hasSubscriberFilters(req.Filters) || len(req.ListRecordIDs) > 0
		if len(req.ListIDs) > 0 || (sel.Status != "" && len(req.ListRecordIDs) == 0) ||
			(req.SubscriberRecordIDs != nil && (len(sel.RecordIDs) == 0 || req.All || filtered)) ||
			(req.SubscriberRecordIDs == nil && req.All == filtered) {
			return apperr.BadRequest("Specify a selection, a filter or all subscribers")
		}
		if sel.Query != "" && !user.HasPerm(auth.PermSubscribersSqlQuery) {
			return apperr.Forbidden("SQL query permission required")
		}
		if len(sel.RecordIDs) == 0 {
			params := url.Values{}
			if len(req.ListRecordIDs) > 0 {
				ids, err := a.core.ResolveListIDs(nil, req.ListRecordIDs)
				if err != nil || len(ids) != len(req.ListRecordIDs) || len(user.FilterListsByPerm(auth.PermTypeGet|auth.PermTypeManage, req.ListRecordIDs)) != len(ids) {
					return apperr.Forbidden("List unavailable")
				}
				params["list_record_id"] = req.ListRecordIDs
			}
			ids, err := a.filterListQueryByPerm("list_record_id", params, user)
			if err != nil {
				return err
			}
			sel.ListIDs = ids
		}
	}
	unrestricted, allowed := user.GetPermittedLists(auth.PermTypeGet | auth.PermTypeManage)
	n, err := a.core.ClearSubscriberActivity(pathParam(re, "kind"), sel, unrestricted, allowed)
	if err != nil {
		return err
	}
	return okJSON(re, map[string]int64{"deleted": n})
}
