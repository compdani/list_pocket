package core

import (
	"database/sql"
	"github.com/compdani/list_pocket/internal/apperr"
	"strings"

	pbcore "ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/compdani/list_pocket/models"
	null "gopkg.in/volatiletech/null.v6"
)

func (c *Core) sqliteTemplateLegacyID(recordID string) int {
	recordID = strings.TrimSpace(recordID)
	if recordID == "" {
		return 0
	}

	var id int
	if err := c.db.Get(&id, `SELECT rowid FROM templates WHERE id = ? LIMIT 1`, recordID); err != nil {
		if err != sql.ErrNoRows {
			c.log.Printf("error resolving template rowid for %q: %v", recordID, err)
		}
		return 0
	}

	return id
}

func (c *Core) sqliteTemplateFromRecord(rec *pbcore.Record) models.Template {
	bodySource := null.String{}
	if value := strings.TrimSpace(rec.GetString("body_source")); value != "" {
		bodySource = null.StringFrom(value)
	}

	return models.Template{
		Base: models.Base{
			ID:        c.sqliteTemplateLegacyID(rec.Id),
			RecordID:  rec.Id,
			CreatedAt: parseNullTime(rec.GetString("created")),
			UpdatedAt: parseNullTime(rec.GetString("updated")),
		},
		Name:       rec.GetString("name"),
		Subject:    rec.GetString("subject"),
		Type:       rec.GetString("type"),
		Body:       rec.GetString("body"),
		BodySource: bodySource,
		Channel:    rec.GetString("channel"),
		IsDefault:  rec.GetBool("is_default"),
	}
}

// GetTemplates retrieves all templates.
func (c *Core) GetTemplates(status string, noBody bool) ([]models.Template, error) {
	pb := c.db.PocketBase()
	if pb == nil {
		return nil, apperr.Internal(c.i18n.Ts("globals.messages.errorFetching", "name", "{globals.terms.templates}", "error", "pocketbase unavailable"))
	}

	// One projected query: no per-row rowid lookups, and without body /
	// body_source when the caller doesn't need them (list views).
	bodyCols := `'' AS body, '' AS body_source`
	if !noBody {
		bodyCols = `COALESCE(body, '') AS body, COALESCE(body_source, '') AS body_source`
	}
	var rows []struct {
		ID         int    `db:"rowid"`
		RecordID   string `db:"id"`
		Created    string `db:"created"`
		Updated    string `db:"updated"`
		Name       string `db:"name"`
		Subject    string `db:"subject"`
		Type       string `db:"type"`
		Body       string `db:"body"`
		BodySource string `db:"body_source"`
		Channel    string `db:"channel"`
		IsDefault  bool   `db:"is_default"`
	}
	if err := c.db.Select(&rows, `
		SELECT rowid, id, COALESCE(created, '') AS created, COALESCE(updated, '') AS updated,
			COALESCE(name, '') AS name, COALESCE(subject, '') AS subject, COALESCE(type, '') AS type,
			`+bodyCols+`, COALESCE(channel, '') AS channel, COALESCE(is_default, 0) AS is_default
		FROM templates
		ORDER BY created, rowid`); err != nil {
		return nil, apperr.Internal(c.i18n.Ts("globals.messages.errorFetching", "name", "{globals.terms.templates}", "error", err.Error()))
	}

	out := make([]models.Template, 0, len(rows))
	for _, r := range rows {
		bodySource := null.String{}
		if v := strings.TrimSpace(r.BodySource); v != "" {
			bodySource = null.StringFrom(v)
		}
		out = append(out, models.Template{
			Base: models.Base{
				ID:        r.ID,
				RecordID:  r.RecordID,
				CreatedAt: parseNullTime(r.Created),
				UpdatedAt: parseNullTime(r.Updated),
			},
			Name:       r.Name,
			Subject:    r.Subject,
			Type:       r.Type,
			Body:       r.Body,
			BodySource: bodySource,
			Channel:    r.Channel,
			IsDefault:  r.IsDefault,
		})
	}

	return out, nil
}

// GetTemplate retrieves a given template.
func (c *Core) GetTemplate(recordID string, noBody bool) (models.Template, error) {
	pb := c.db.PocketBase()
	if pb == nil {
		return models.Template{}, apperr.Internal(c.i18n.Ts("globals.messages.errorFetching", "name", "{globals.terms.templates}", "error", "pocketbase unavailable"))
	}

	rec, err := pb.FindRecordById("templates", recordID)
	if err != nil {
		return models.Template{}, apperr.BadRequest(c.i18n.Ts("globals.messages.notFound", "name", "{globals.terms.template}"))
	}

	out := c.sqliteTemplateFromRecord(rec)
	if noBody {
		out.Body = ""
	}
	return out, nil
}

// CreateTemplate creates a new template.
func (c *Core) CreateTemplate(name, typ, subject string, body []byte, bodySource null.String, channel string) (models.Template, error) {
	pb := c.db.PocketBase()
	col, err := pb.FindCollectionByNameOrId("templates")
	if err != nil {
		return models.Template{}, apperr.Internal(c.i18n.Ts("globals.messages.errorCreating", "name", "{globals.terms.template}", "error", dbErr(err)))
	}
	rec := pbcore.NewRecord(col)
	rec.Set("name", name)
	rec.Set("type", typ)
	rec.Set("subject", subject)
	rec.Set("body", string(body))
	rec.Set("body_source", bodySource.String)
	rec.Set("channel", channel)
	rec.Set("is_default", false)
	if err := pb.Save(rec); err != nil {
		return models.Template{}, apperr.Internal(c.i18n.Ts("globals.messages.errorCreating", "name", "{globals.terms.template}", "error", dbErr(err)))
	}
	return c.sqliteTemplateFromRecord(rec), nil
}

// UpdateTemplate updates a given template.
func (c *Core) UpdateTemplate(recordID string, name, subject string, body []byte, bodySource null.String, channel string) (models.Template, error) {
	pb := c.db.PocketBase()
	rec, err := pb.FindRecordById("templates", recordID)
	if err != nil {
		return models.Template{}, apperr.BadRequest(c.i18n.Ts("globals.messages.notFound", "name", "{globals.terms.template}"))
	}
	rec.Set("name", name)
	rec.Set("subject", subject)
	rec.Set("body", string(body))
	rec.Set("body_source", bodySource.String)
	rec.Set("channel", channel)
	if err := pb.Save(rec); err != nil {
		return models.Template{}, apperr.Internal(c.i18n.Ts("globals.messages.errorUpdating", "name", "{globals.terms.template}", "error", dbErr(err)))
	}
	return c.sqliteTemplateFromRecord(rec), nil
}

// SetDefaultTemplate sets a template as default. Defaults are scoped per
// template type so that each channel (e.g. `campaign` for email HTML and
// `campaign_sms` for SMS) can have its own default independently.
func (c *Core) SetDefaultTemplate(recordID string) error {
	var tplType string
	if err := c.db.Get(&tplType, `SELECT type FROM templates WHERE id = ? LIMIT 1`, recordID); err != nil {
		return apperr.BadRequest(c.i18n.Ts("globals.messages.notFound", "name", "{globals.terms.template}"))
	}
	if _, err := c.db.Exec(`UPDATE templates SET is_default = 0 WHERE type = ?`, tplType); err != nil {
		return apperr.Internal(c.i18n.Ts("globals.messages.errorUpdating", "name", "{globals.terms.template}", "error", dbErr(err)))
	}
	if _, err := c.db.Exec(`UPDATE templates SET is_default = 1 WHERE id = ?`, recordID); err != nil {
		return apperr.Internal(c.i18n.Ts("globals.messages.errorUpdating", "name", "{globals.terms.template}", "error", dbErr(err)))
	}
	return nil
}

// DeleteTemplate deletes a given template.
func (c *Core) DeleteTemplate(recordID string) error {
	var isDefault bool
	if err := c.db.Get(&isDefault, `SELECT is_default FROM templates WHERE id = ? LIMIT 1`, recordID); err != nil {
		return apperr.BadRequest(c.i18n.Ts("globals.messages.notFound", "name", "{globals.terms.template}"))
	}
	if isDefault {
		return apperr.BadRequest(c.i18n.T("templates.cantDeleteDefault"))
	}
	if _, err := c.db.Exec(`DELETE FROM templates WHERE id = ?`, recordID); err != nil {
		return apperr.Internal(c.i18n.Ts("globals.messages.errorDeleting", "name", "{globals.terms.template}", "error", dbErr(err)))
	}
	return nil
}
