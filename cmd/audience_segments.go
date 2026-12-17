package main

import (
	"database/sql"
	"errors"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	pbcore "ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/compdani/list_pocket/internal/apperr"
	"github.com/compdani/list_pocket/internal/auth"
	"github.com/compdani/list_pocket/models"
)

// Store rules only. Recipients are resolved again against current list access,
// consent and activity when the segment is applied to a draft.
type segmentRules struct {
	Lists         []string             `json:"list_record_ids"`
	Include       []string             `json:"include_tags"`
	Exclude       []string             `json:"exclude_tags"`
	Source        string               `json:"non_opener_source"`
	ActivityRules models.ActivityRules `json:"activity_rules"`
	Engagement    string               `json:"engagement"`
}

type audienceSegment struct {
	ID    string       `json:"id"`
	Name  string       `json:"name"`
	Rules segmentRules `json:"rules"`
}

func (a *App) AudienceSegments(re *pbcore.RequestEvent) error {
	user := auth.GetUserRE(re)
	if user.RecordID == "" {
		return apperr.Forbidden("Sign in to manage personal segments.")
	}
	owner := dbx.Params{"owner": user.RecordID}
	var rec *pbcore.Record
	if re.Request.Method == "PUT" || re.Request.Method == "DELETE" {
		owner["id"] = pathParam(re, "id")
		var err error
		rec, err = a.pb.FindFirstRecordByFilter("audience_segments", "owner={:owner} && id={:id}", owner)
		if errors.Is(err, sql.ErrNoRows) {
			return apperr.NotFound("Segment not found.")
		}
		if err != nil {
			return err
		}
	}
	switch re.Request.Method {
	case "GET":
		records, err := a.pb.FindRecordsByFilter("audience_segments", "owner={:owner}", "name", 0, 0, owner)
		if err != nil {
			return err
		}
		out := make([]audienceSegment, 0, len(records))
		for _, record := range records {
			item := audienceSegment{ID: record.Id, Name: record.GetString("name")}
			if err := record.UnmarshalJSONField("rules", &item.Rules); err != nil {
				return err
			}
			out = append(out, item)
		}
		return okJSON(re, out)
	case "DELETE":
		if err := a.pb.Delete(rec); err != nil {
			return err
		}
		return okJSON(re, true)
	case "POST", "PUT":
		var item audienceSegment
		if err := bindJSON(re, &item); err != nil {
			return err
		}
		item.Name = strings.TrimSpace(item.Name)
		if !strHasLen(item.Name, 1, 100) {
			return apperr.BadRequest("Enter a segment name of up to 100 characters.")
		}
		r := &item.Rules
		target := campReq{ListRecordIDs: r.Lists, Campaign: models.Campaign{IncludeTags: r.Include}}
		allowed, err := a.campaignAudienceLists(user, &target)
		if err != nil {
			return err
		}
		if len(r.Lists) == 0 {
			r.Lists = allowed
		}
		ids, err := a.core.ResolveListIDs(nil, allowed)
		if err != nil {
			return err
		}
		if len(ids) == 0 || len(ids) != len(r.Lists) {
			return apperr.BadRequest("Choose available lists for this segment.")
		}
		if err := a.validateNonOpenerSource(re, "", models.Campaign{Type: "regular", Messenger: "email", NonOpenerSource: r.Source, Engagement: r.Engagement, ActivityRules: r.ActivityRules}); err != nil {
			return err
		}
		if rec == nil {
			col, err := a.pb.FindCollectionByNameOrId("audience_segments")
			if err != nil {
				return err
			}
			rec = pbcore.NewRecord(col)
		}
		rec.Set("owner", user.RecordID)
		rec.Set("name", item.Name)
		rec.Set("rules", *r)
		if err := a.pb.Save(rec); err != nil {
			return apperr.BadRequest("Could not save the segment. Use a unique name and check the filters.")
		}
		item.ID = rec.Id
		return okJSON(re, item)
	}
	return apperr.NotFound("Unknown segment action.")
}
