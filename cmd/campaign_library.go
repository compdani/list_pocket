package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	pbcore "ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/compdani/list_pocket/internal/apperr"
	"github.com/compdani/list_pocket/internal/auth"
	"github.com/compdani/list_pocket/internal/core"
)

func (a *App) CampaignLibrary(re *pbcore.RequestEvent) error {
	owner := auth.GetUserRE(re).RecordID
	if owner == "" {
		return apperr.Forbidden("Sign in to use the campaign library.")
	}
	items := []struct {
		ID       string `json:"id" db:"id"`
		Folder   string `json:"folder" db:"folder"`
		Favorite bool   `json:"favorite" db:"favorite"`
	}{}
	presets := []struct {
		ID   int    `json:"id" db:"id"`
		Name string `json:"name" db:"name"`
	}{}
	p := dbx.Params{"owner": owner}
	if err := a.pb.DB().NewQuery("SELECT campaign_id AS id,folder,favorite FROM campaign_organizers WHERE owner={:owner} AND (favorite=1 OR folder!='')").Bind(p).All(&items); err != nil {
		return err
	}
	if err := a.pb.DB().NewQuery("SELECT id,name FROM campaign_presets WHERE owner={:owner} ORDER BY name").Bind(p).All(&presets); err != nil {
		return err
	}
	return okJSON(re, map[string]any{"items": items, "presets": presets})
}

func libraryMessage(re *pbcore.RequestEvent, q *dbx.Query) error {
	var content string
	if err := q.Row(&content); errors.Is(err, sql.ErrNoRows) {
		return apperr.NotFound("Message not found.")
	} else if err != nil {
		return err
	}
	return okJSON(re, json.RawMessage(content))
}

func (a *App) CampaignOrganization(re *pbcore.RequestEvent) error {
	id := pathParam(re, "id")
	owner := auth.GetUserRE(re).RecordID
	if owner == "" {
		return apperr.Forbidden("Sign in to organize campaigns.")
	}
	if err := a.checkCampaignPerm(auth.PermTypeManage, id, re); err != nil {
		return err
	}
	if _, err := a.pb.FindRecordById("campaigns", id); err != nil {
		return apperr.NotFound("Campaign not found.")
	}
	if re.Request.Method == "PUT" {
		var edit struct {
			Folder   *string `json:"folder"`
			Favorite *bool   `json:"favorite"`
			Note     *string `json:"note"`
			Previous string  `json:"previous"`
		}
		if err := bindJSON(re, &edit); err != nil {
			return err
		}
		if edit.Folder != nil {
			*edit.Folder = strings.TrimSpace(*edit.Folder)
		}
		if (edit.Folder != nil && len([]rune(*edit.Folder)) > 80) || (edit.Note != nil && len([]rune(*edit.Note)) > 4000) {
			return apperr.BadRequest("Use up to 80 characters for folders and 4,000 for notes.")
		}
		err := a.pb.RunInTransaction(func(tx pbcore.App) error {
			if edit.Note != nil {
				var previous string
				if err := tx.DB().NewQuery("SELECT COALESCE((SELECT note FROM campaign_notes WHERE campaign_id={:id}),'')").Bind(dbx.Params{"id": id}).Row(&previous); err != nil {
					return err
				}
				if previous != edit.Previous {
					return apperr.BadRequest("Someone changed this note. Reopen the campaign notes to see their changes.")
				}
				if _, err := tx.DB().NewQuery(`INSERT INTO campaign_notes(campaign_id,note) VALUES({:id},{:note}) ON CONFLICT(campaign_id) DO UPDATE SET note=excluded.note`).Bind(dbx.Params{"id": id, "note": *edit.Note}).Execute(); err != nil {
					return err
				}
			}
			_, err := tx.DB().NewQuery(`INSERT INTO campaign_organizers(owner,campaign_id,folder,favorite)
 VALUES({:owner},{:id},COALESCE({:folder},''),COALESCE({:favorite},0))
 ON CONFLICT(owner,campaign_id) DO UPDATE SET folder=COALESCE({:folder},folder),favorite=COALESCE({:favorite},favorite)`).Bind(dbx.Params{"owner": owner, "id": id, "folder": edit.Folder, "favorite": edit.Favorite}).Execute()
			return err
		})
		if err != nil {
			return err
		}
		return okJSON(re, true)
	}
	if version := queryParam(re, "version"); version != "" {
		return libraryMessage(re, a.pb.DB().NewQuery("SELECT content FROM campaign_versions WHERE campaign_id={:id} AND id={:version}").Bind(dbx.Params{"id": id, "version": version}))
	}
	p := dbx.Params{"id": id}
	var note string
	if err := a.pb.DB().NewQuery("SELECT note FROM campaign_notes WHERE campaign_id={:id}").Bind(p).Row(&note); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	versions := []struct {
		ID       int    `db:"id" json:"id"`
		Captured string `db:"captured" json:"captured"`
		Subject  string `db:"subject" json:"subject"`
	}{}
	if err := a.pb.DB().NewQuery(`SELECT id,captured,json_extract(content,'$.subject') AS subject FROM campaign_versions WHERE campaign_id={:id} ORDER BY id DESC`).Bind(p).All(&versions); err != nil {
		return err
	}
	return okJSON(re, map[string]any{"note": note, "versions": versions})
}

func (a *App) CampaignPresets(re *pbcore.RequestEvent) error {
	owner := auth.GetUserRE(re).RecordID
	if owner == "" {
		return apperr.Forbidden("Sign in to use presets.")
	}
	p := dbx.Params{"owner": owner, "id": pathParam(re, "id")}
	switch re.Request.Method {
	case "POST":
		var input struct {
			Name     string `json:"name"`
			Campaign string `json:"campaign_id"`
		}
		if err := bindJSON(re, &input); err != nil {
			return err
		}
		input.Name = strings.TrimSpace(input.Name)
		if !strHasLen(input.Name, 1, 100) || input.Campaign == "" {
			return apperr.BadRequest("Choose a campaign and a preset name up to 100 characters.")
		}
		if err := a.checkCampaignPerm(auth.PermTypeManage, input.Campaign, re); err != nil {
			return err
		}
		r, err := a.pb.FindRecordById("campaigns", input.Campaign)
		if err != nil || r.GetString("type") != "regular" || r.GetString("messenger") != "email" {
			return apperr.BadRequest("Choose a regular email campaign.")
		}
		data, err := json.Marshal(core.SavedMessage(r))
		if err != nil {
			return err
		}
		result, err := a.pb.DB().NewQuery(`INSERT INTO campaign_presets(owner,name,content) VALUES({:owner},{:name},{:content}) ON CONFLICT(owner,name) DO NOTHING`).Bind(dbx.Params{"owner": owner, "name": input.Name, "content": string(data)}).Execute()
		if err != nil {
			return err
		}
		if n, _ := result.RowsAffected(); n == 0 {
			return apperr.BadRequest("You already have a preset with that name.")
		}
	case "DELETE":
		result, err := a.pb.DB().NewQuery("DELETE FROM campaign_presets WHERE owner={:owner} AND id={:id}").Bind(p).Execute()
		if err != nil {
			return err
		}
		if n, _ := result.RowsAffected(); n == 0 {
			return apperr.NotFound("Preset not found.")
		}
	default:
		return libraryMessage(re, a.pb.DB().NewQuery("SELECT content FROM campaign_presets WHERE owner={:owner} AND id={:id}").Bind(p))
	}
	return okJSON(re, true)
}
