package core

import (
	"encoding/json"
	"ganigeorgiev.com/pocketbase/dbx"
	pbcore "ganigeorgiev.com/pocketbase/pocketbase/core"
)

type CampaignLibraryFilter struct {
	Owner, Folder string
	Favorites     bool
}

// Explicit allowlist keeps audience, scheduling and delivery settings out of copies.
type CampaignMessage struct {
	Subject   string `json:"subject"`
	Preheader string `json:"preheader"`
	Body      string `json:"body"`
	Source    string `json:"body_source"`
	Alt       string `json:"altbody"`
	Format    string `json:"content_type"`
	Template  string `json:"template_id"`
}

func SavedMessage(r *pbcore.Record) CampaignMessage {
	var attrs struct {
		Preheader string `json:"preheader"`
	}
	_ = r.UnmarshalJSONField("attribs", &attrs)
	return CampaignMessage{Subject: r.GetString("subject"), Preheader: attrs.Preheader, Body: r.GetString("body"), Source: r.GetString("body_source"), Alt: r.GetString("altbody"), Format: r.GetString("content_type"), Template: r.GetString("template_id")}
}

func archiveMessage(tx pbcore.App, id string, old CampaignMessage) error {
	data, err := json.Marshal(old)
	if err != nil {
		return err
	}
	p := dbx.Params{"id": id, "content": string(data)}
	if _, err = tx.DB().NewQuery(`INSERT INTO campaign_versions(campaign_id,content) VALUES({:id},{:content})`).Bind(p).Execute(); err != nil {
		return err
	}
	_, err = tx.DB().NewQuery(`DELETE FROM campaign_versions WHERE campaign_id={:id} AND id IN
 (SELECT id FROM campaign_versions WHERE campaign_id={:id} ORDER BY id DESC LIMIT -1 OFFSET 20)`).Bind(dbx.Params{"id": id}).Execute()
	return err
}
