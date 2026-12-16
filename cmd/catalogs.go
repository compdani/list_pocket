package main

import (
	"errors"
	validation "ganigeorgiev.com/pocketbase/ozzo-validation/v4"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	pbcore "ganigeorgiev.com/pocketbase/pocketbase/core"

	"github.com/compdani/list_pocket/internal/apperr"
)

func (a *App) listPictures(re *pbcore.RequestEvent) error {
	page, _ := strconv.Atoi(queryParam(re, "page"))
	if page < 1 {
		page = 1
	}
	size, _ := strconv.Atoi(queryParam(re, "perPage"))
	if size < 1 {
		size = 20
	}
	if size > 100 {
		size = 100
	}
	params := dbx.Params{}
	filter := "1=1"
	if q := strings.TrimSpace(queryParam(re, "query")); q != "" {
		filter += ` AND (instr(lower(original_name),lower({:q})) OR instr(lower(file),lower({:q})) OR EXISTS (SELECT 1 FROM json_each(pictures.tags) WHERE instr(lower(value),lower({:q}))))`
		params["q"] = q
	}
	if tag := strings.TrimSpace(queryParam(re, "tag")); tag != "" {
		filter += ` AND EXISTS (SELECT 1 FROM json_each(pictures.tags) WHERE value={:tag} COLLATE NOCASE)`
		params["tag"] = tag
	}
	expression := dbx.NewExp(filter, params)
	records := []*pbcore.Record{}
	if err := a.pb.RecordQuery("pictures").AndWhere(expression).OrderBy("created DESC", "id DESC").Limit(int64(size)).Offset(int64((page - 1) * size)).All(&records); err != nil {
		return err
	}
	total, err := a.pb.CountRecords("pictures", expression)
	if err != nil {
		return err
	}
	return okJSON(re, map[string]any{"items": records, "page": page, "perPage": size, "totalItems": total, "totalPages": (total + int64(size) - 1) / int64(size)})
}

func (a *App) uploadPicture(re *pbcore.RequestEvent) error {
	re.Request.Body = http.MaxBytesReader(re.Response, re.Request.Body, 21<<20)
	files, err := re.FindUploadedFiles("file")
	if err != nil || len(files) != 1 {
		return apperr.BadRequest("one picture is required")
	}
	col, err := a.pb.FindCachedCollectionByNameOrId("pictures")
	if err != nil {
		return err
	}
	rec := pbcore.NewRecord(col)
	rec.Set("file", files[0])
	rec.Set("original_name", files[0].OriginalName)
	if err := a.pb.Save(rec); err != nil {
		return err
	}
	return okJSON(re, rec)
}

func (a *App) deletePicture(re *pbcore.RequestEvent) error {
	rec, err := a.pb.FindRecordById("pictures", pathParam(re, "id"))
	if err != nil {
		return err
	}
	if err := a.pb.Delete(rec); err != nil {
		return err
	}
	return okJSON(re, true)
}

func (a *App) tagCatalog(collection string, create bool) func(*pbcore.RequestEvent) error {
	return func(re *pbcore.RequestEvent) error {
		if !create {
			// Only the tag column is needed; skip loading full records.
			// collection is one of the fixed catalog names from route setup.
			tags := []string{}
			if err := a.pb.DB().NewQuery("SELECT COALESCE(tag, '') FROM {{" + collection + "}}").Column(&tags); err != nil {
				return err
			}
			sort.Strings(tags)
			return okJSON(re, tags)
		}
		var body struct {
			Tag string `json:"tag"`
		}
		if err := re.BindBody(&body); err != nil {
			return err
		}
		body.Tag = strings.TrimSpace(body.Tag)
		if body.Tag == "" {
			return apperr.BadRequest("tag is required")
		}
		col, err := a.pb.FindCachedCollectionByNameOrId(collection)
		if err != nil {
			return err
		}
		rec := pbcore.NewRecord(col)
		rec.Set("tag", body.Tag)
		if err := a.pb.Save(rec); err != nil {
			var fields validation.Errors
			if !errors.As(err, &fields) {
				return err
			}
			fieldErr, ok := fields["tag"].(validation.Error)
			if !ok || fieldErr.Code() != "validation_not_unique" {
				return err
			}
			if _, found := a.pb.FindFirstRecordByFilter(collection, "tag = {:tag}", dbx.Params{"tag": body.Tag}); found != nil {
				return err
			}
		}
		return okJSON(re, true)
	}
}

func (a *App) updatePictureTags(re *pbcore.RequestEvent) error {
	var body struct {
		Tags []string `json:"tags"`
	}
	if err := bindJSON(re, &body); err != nil {
		return err
	}
	if body.Tags == nil || len(body.Tags) > 50 {
		return apperr.BadRequest("Expected up to 50 tags")
	}
	tags := []string{}
	seen := map[string]bool{}
	for _, v := range body.Tags {
		v = strings.TrimSpace(v)
		if len([]rune(v)) > 64 {
			return apperr.BadRequest("Tags must be at most 64 characters")
		}
		key := strings.ToLower(v)
		if v != "" && !seen[key] {
			tags = append(tags, v)
			seen[key] = true
		}
	}
	rec, err := a.pb.FindRecordById("pictures", pathParam(re, "id"))
	if err != nil {
		return apperr.NotFound("Media unavailable")
	}
	rec.Set("tags", tags)
	if err := a.pb.Save(rec); err != nil {
		return err
	}
	return okJSON(re, tags)
}
