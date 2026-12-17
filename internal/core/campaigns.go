package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	pbcore "ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/compdani/list_pocket/internal/apperr"
	"github.com/compdani/list_pocket/internal/campaignledger"
	"github.com/compdani/list_pocket/models"
	"github.com/gofrs/uuid/v5"
	"github.com/jmoiron/sqlx/types"
	null "gopkg.in/volatiletech/null.v6"
)

// NormalizeCampaignTags keeps draft estimates consistent with saved filters.
func NormalizeCampaignTags(tags []string) []string {
	// Subscriber tags may contain spaces, unlike campaign labels.
	var out []string
	for _, tag := range tags {
		if tag = strings.TrimSpace(tag); tag != "" {
			out = append(out, tag)
		}
	}
	return out
}

func sqliteCampaignAltBodyValue(v null.String) string {
	if v.Valid {
		return v.String
	}
	return ""
}

func sqliteCampaignStringValue(v null.String) string {
	if v.Valid {
		return v.String
	}
	return ""
}

func validateQuoCampaign(messenger, campType, contentType string) error {
	spec := models.ChannelFor(messenger)
	if !spec.TextPipeline {
		return nil
	}
	if campType == models.CampaignTypeOptin && !spec.AllowOptin {
		return errors.New("text messaging campaigns cannot use opt-in type")
	}
	if !spec.SupportsContentType(contentType) {
		return errors.New("text messaging campaigns require plain content type")
	}
	return nil
}

// validateCampaignTemplateType ensures a campaign is paired with a template of
// a compatible type: SMS campaigns must use `campaign_sms` templates, and email
// campaigns must not use `campaign_sms` templates.
func validateCampaignTemplateType(messenger, tplType string) error {
	if strings.TrimSpace(tplType) == "" {
		return nil
	}
	textPipeline := models.ChannelFor(messenger).TextPipeline
	if textPipeline && tplType != models.TemplateTypeCampaignSMS {
		return errors.New("text messaging campaigns require a campaign_sms template")
	}
	if !textPipeline && tplType == models.TemplateTypeCampaignSMS {
		return errors.New("email campaigns cannot use campaign_sms templates")
	}
	return nil
}

func sqliteCampaignTimeValue(v null.Time) string {
	if v.Valid {
		return v.Time.UTC().Format("2006-01-02 15:04:05.000Z")
	}
	return ""
}

func normalizeAnalyticsDateInput(value string, endOfDay bool) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", apperr.BadRequest("missing analytics date")
	}

	layouts := []string{
		"2006-01-02",
		"2006-01-02T15:04",
		"2006-01-02T15:04:05",
		"2006-01-02 15:04",
		"2006-01-02 15:04:05",
		"2006-01-02 15:04:05.000Z",
		"2006-01-02 15:04:05.000-07:00",
		time.RFC3339,
		"2006-01-02T15:04:05.000Z",
		"2006-01-02T15:04:05.999Z",
		"2006-01-02T15:04:05.000-07:00",
	}

	for _, layout := range layouts {
		if parsed, err := time.Parse(layout, value); err == nil {
			if layout == "2006-01-02" && endOfDay {
				parsed = parsed.Add(23*time.Hour + 59*time.Minute + 59*time.Second)
			}
			return parsed.UTC().Format("2006-01-02 15:04:05"), nil
		}
	}

	return "", apperr.BadRequest("invalid analytics date")
}

func (c *Core) sqliteTemplateRecordID(id null.String) (string, error) {
	if !id.Valid || strings.TrimSpace(id.String) == "" {
		return "", nil
	}
	return strings.TrimSpace(id.String), nil
}

type sqliteCampaignListRecordRow struct {
	ID   string `db:"id"`
	Name string `db:"name"`
}

type sqliteCampaignMediaRecordRow struct {
	ID       string `db:"id"`
	Filename string `db:"filename"`
}

type sqliteCampaignRow struct {
	ReviewState       string         `db:"review_state"`
	ApprovalRequired  bool           `db:"approval_required"`
	ID                int            `db:"id"`
	RecordID          string         `db:"record_id"`
	CreatedAt         string         `db:"created_at"`
	UpdatedAt         string         `db:"updated_at"`
	UUID              string         `db:"uuid"`
	Type              string         `db:"type"`
	Name              string         `db:"name"`
	Subject           string         `db:"subject"`
	FromEmail         string         `db:"from_email"`
	Body              string         `db:"body"`
	BodySource        string         `db:"body_source"`
	AltBody           string         `db:"altbody"`
	SendAt            string         `db:"send_at"`
	Status            string         `db:"status"`
	ContentType       string         `db:"content_type"`
	Tags              []byte         `db:"tags"`
	ResendDays        int            `db:"resend_days" json:"resend_days"`
	ResendSubject     string         `db:"resend_subject" json:"resend_subject"`
	SubjectB          string         `db:"subject_b"`
	SubjectSettings   []byte         `db:"subject_settings"`
	SubjectTest       []byte         `db:"subject_test"`
	DeliveryRules     []byte         `db:"delivery_rules"`
	ActivityRules     []byte         `db:"activity_rules"`
	Engagement        string         `db:"engagement" json:"engagement"`
	NonOpenerSource   string         `db:"non_opener_source"`
	IncludeTags       []byte         `db:"include_tags"`
	ExcludeTags       []byte         `db:"exclude_tags"`
	Headers           []byte         `db:"headers"`
	Attribs           []byte         `db:"attribs"`
	TemplateID        sql.NullString `db:"template_id"`
	Messenger         string         `db:"messenger"`
	Archive           bool           `db:"archive"`
	ArchiveSlug       string         `db:"archive_slug"`
	ArchiveTemplateID sql.NullString `db:"archive_template_id"`
	ArchiveMeta       []byte         `db:"archive_meta"`
	StartedAt         string         `db:"started_at"`
	ToSend            int            `db:"to_send"`
	Sent              int            `db:"sent"`
	TemplateBody      string         `db:"template_body"`
	TemplateType      string         `db:"template_type"`
	Lists             []byte         `db:"lists"`
	Media             []byte         `db:"media"`
	Views             int            `db:"views"`
	RawViews          int            `db:"raw_views"`
	SuspectedViews    int            `db:"suspected_views"`
	Clicks            int            `db:"clicks"`
	Bounces           int            `db:"bounces"`
	Total             int            `db:"total"`
}

type sqliteCampaignStatsRow struct {
	ID        int    `db:"id"`
	Status    string `db:"status"`
	ToSend    int    `db:"to_send"`
	Sent      int    `db:"sent"`
	StartedAt string `db:"started_at"`
	UpdatedAt string `db:"updated_at"`
}

func sqliteCampaignRowToModel(row sqliteCampaignRow) models.Campaign {
	var settings models.SubjectSettings
	_ = json.Unmarshal(row.SubjectSettings, &settings)
	var test *models.SubjectTest
	_ = json.Unmarshal(row.SubjectTest, &test)
	var delivery models.DeliveryRules
	_ = json.Unmarshal(row.DeliveryRules, &delivery)
	var rules models.ActivityRules
	if len(row.ActivityRules) > 0 {
		_ = json.Unmarshal(row.ActivityRules, &rules)
	}
	tags := []string{}
	if len(row.Tags) > 0 && string(row.Tags) != "null" {
		_ = json.Unmarshal(row.Tags, &tags)
	}
	includeTags := []string{}
	if len(row.IncludeTags) > 0 && string(row.IncludeTags) != "null" {
		_ = json.Unmarshal(row.IncludeTags, &includeTags)
	}
	excludeTags := []string{}
	if len(row.ExcludeTags) > 0 && string(row.ExcludeTags) != "null" {
		_ = json.Unmarshal(row.ExcludeTags, &excludeTags)
	}

	headers := models.Headers{}
	if len(row.Headers) > 0 && string(row.Headers) != "null" {
		_ = json.Unmarshal(row.Headers, &headers)
	}

	attribs := models.JSON{}
	if len(row.Attribs) > 0 && string(row.Attribs) != "null" {
		_ = json.Unmarshal(row.Attribs, &attribs)
	}

	var archiveMeta json.RawMessage
	if len(row.ArchiveMeta) > 0 && string(row.ArchiveMeta) != "null" {
		archiveMeta = json.RawMessage(row.ArchiveMeta)
	}

	templateID := null.String{}
	if row.TemplateID.Valid {
		templateID = null.StringFrom(row.TemplateID.String)
	}

	archiveTemplateID := null.String{}
	if row.ArchiveTemplateID.Valid {
		archiveTemplateID = null.StringFrom(row.ArchiveTemplateID.String)
	}

	bodySource := null.String{}
	if strings.TrimSpace(row.BodySource) != "" {
		bodySource = null.StringFrom(row.BodySource)
	}

	altBody := null.String{}
	if row.AltBody != "" {
		altBody = null.StringFrom(row.AltBody)
	}

	archiveSlug := null.String{}
	if strings.TrimSpace(row.ArchiveSlug) != "" {
		archiveSlug = null.StringFrom(row.ArchiveSlug)
	}

	return models.Campaign{
		Base: models.Base{
			ID:        row.ID,
			RecordID:  row.RecordID,
			CreatedAt: parseNullTime(row.CreatedAt),
			UpdatedAt: parseNullTime(row.UpdatedAt),
		},
		CampaignMeta: models.CampaignMeta{
			Views:          row.Views,
			RawViews:       row.RawViews,
			SuspectedViews: row.SuspectedViews,
			Clicks:         row.Clicks,
			Bounces:        row.Bounces,
			Lists:          types.JSONText(row.Lists),
			Media:          types.JSONText(row.Media),
			StartedAt:      parseNullTime(row.StartedAt),
			ToSend:         row.ToSend,
			Sent:           row.Sent,
		},
		ReviewState: row.ReviewState, ApprovalRequired: row.ApprovalRequired,
		UUID:        row.UUID,
		Type:        row.Type,
		Name:        row.Name,
		Subject:     row.Subject,
		FromEmail:   row.FromEmail,
		Body:        row.Body,
		BodySource:  bodySource,
		AltBody:     altBody,
		SendAt:      parseNullTime(row.SendAt),
		Status:      row.Status,
		ContentType: row.ContentType,
		Tags:        tags,
		ResendDays:  row.ResendDays, ResendSubject: row.ResendSubject,
		SubjectB: row.SubjectB, SubjectTest: test, SubjectSettings: settings.Defaults(),
		DeliveryRules:     delivery,
		ActivityRules:     rules,
		Engagement:        row.Engagement,
		NonOpenerSource:   row.NonOpenerSource,
		IncludeTags:       includeTags,
		ExcludeTags:       excludeTags,
		Headers:           headers,
		Attribs:           attribs,
		TemplateID:        templateID,
		Messenger:         row.Messenger,
		Archive:           row.Archive,
		ArchiveSlug:       archiveSlug,
		ArchiveTemplateID: archiveTemplateID,
		ArchiveMeta:       archiveMeta,
		TemplateBody:      row.TemplateBody,
		TemplateType:      row.TemplateType,
		Total:             row.Total,
	}
}

func (c *Core) ResolveCampaignIDs(campaignIDs []int, campaignRecordIDs []string) ([]int, error) {
	if len(campaignRecordIDs) == 0 {
		return appendUniqueInts([]int{}, campaignIDs), nil
	}

	query := `SELECT rowid FROM campaigns WHERE id IN (` + sqlitePlaceholders(len(campaignRecordIDs)) + `)`
	args := make([]any, 0, len(campaignRecordIDs))
	for _, id := range campaignRecordIDs {
		args = append(args, id)
	}

	var resolved []int
	if err := c.db.Select(&resolved, query, args...); err != nil {
		return nil, err
	}

	return appendUniqueInts(append([]int{}, campaignIDs...), resolved), nil
}

func (c *Core) ResolveCampaignRecordIDs(campaignIDs []int) ([]string, error) {
	if len(campaignIDs) == 0 {
		return nil, nil
	}

	query := `SELECT rowid AS row_id, id FROM campaigns WHERE rowid IN (` + sqlitePlaceholders(len(campaignIDs)) + `)`
	args := make([]any, 0, len(campaignIDs))
	for _, id := range campaignIDs {
		args = append(args, id)
	}

	var rows []struct {
		RowID int    `db:"row_id"`
		ID    string `db:"id"`
	}
	if err := c.db.Select(&rows, query, args...); err != nil {
		return nil, err
	}

	idMap := make(map[int]string, len(rows))
	for _, row := range rows {
		idMap[row.RowID] = row.ID
	}

	resolved := make([]string, 0, len(campaignIDs))
	for _, id := range campaignIDs {
		if recordID := idMap[id]; recordID != "" {
			resolved = append(resolved, recordID)
		}
	}

	return resolved, nil
}

func sqliteCampaignRowsToModels(rows []sqliteCampaignRow) models.Campaigns {
	out := make(models.Campaigns, 0, len(rows))
	for _, row := range rows {
		out = append(out, sqliteCampaignRowToModel(row))
	}
	return out
}

func (c *Core) attachCampaignStats(camps models.Campaigns) error {
	if len(camps) == 0 {
		return nil
	}
	ids := make([]string, 0, len(camps))
	idx := make(map[string]int, len(camps))
	for i, camp := range camps {
		if camp.RecordID == "" {
			continue
		}
		idx[camp.RecordID] = i
		ids = append(ids, camp.RecordID)
	}
	if len(ids) == 0 {
		return nil
	}
	ph := sqlitePlaceholders(len(ids))
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}

	type viewRow struct {
		CampaignID     string `db:"campaign_id"`
		Views          int    `db:"views"`
		RawViews       int    `db:"raw_views"`
		SuspectedViews int    `db:"suspected_views"`
	}
	var views []viewRow
	if err := c.db.Select(&views, `
		SELECT cv.campaign_id,
			`+sqliteUniqueCampaignViewsExpr("cv", "COALESCE(cv.is_suspected_privacy_open, 0) = 0")+` AS views,
			`+sqliteUniqueCampaignViewsExpr("cv", "")+` AS raw_views,
			`+sqliteUniqueCampaignViewsExpr("cv", "COALESCE(cv.is_suspected_privacy_open, 0) = 1")+` AS suspected_views
		FROM campaign_views cv
		WHERE cv.campaign_id IN (`+ph+`)
		GROUP BY cv.campaign_id
	`, args...); err != nil {
		return err
	}
	for _, row := range views {
		i, ok := idx[row.CampaignID]
		if !ok {
			continue
		}
		camps[i].Views = row.Views
		camps[i].RawViews = row.RawViews
		camps[i].SuspectedViews = row.SuspectedViews
	}

	type countRow struct {
		CampaignID string `db:"campaign_id"`
		Count      int    `db:"count"`
	}
	var clicks []countRow
	if err := c.db.Select(&clicks, `
		SELECT campaign_id, COUNT(*) AS count
		FROM link_clicks
		WHERE campaign_id IN (`+ph+`)
		GROUP BY campaign_id
	`, args...); err != nil {
		return err
	}
	for _, row := range clicks {
		if i, ok := idx[row.CampaignID]; ok {
			camps[i].Clicks = row.Count
		}
	}
	var bounces []countRow
	if err := c.db.Select(&bounces, `
		SELECT campaign_id, COUNT(*) AS count
		FROM bounces
		WHERE campaign_id IN (`+ph+`)
		GROUP BY campaign_id
	`, args...); err != nil {
		return err
	}
	for _, row := range bounces {
		if i, ok := idx[row.CampaignID]; ok {
			camps[i].Bounces = row.Count
		}
	}
	return nil
}

func sqliteCampaignStatsRowsToModels(rows []sqliteCampaignStatsRow) []models.CampaignStats {
	out := make([]models.CampaignStats, 0, len(rows))
	for _, row := range rows {
		out = append(out, models.CampaignStats{
			ID:        row.ID,
			Status:    row.Status,
			ToSend:    row.ToSend,
			Sent:      row.Sent,
			Started:   parseNullTime(row.StartedAt),
			UpdatedAt: parseNullTime(row.UpdatedAt),
		})
	}
	return out
}

func (c *Core) sqliteCampaignListRecordRows(listIDs []int) ([]sqliteCampaignListRecordRow, error) {
	if len(listIDs) == 0 {
		return nil, nil
	}

	rows := []sqliteCampaignListRecordRow{}
	query := `SELECT id, name FROM lists WHERE rowid IN (` + sqlitePlaceholders(len(listIDs)) + `)`
	args := make([]any, 0, len(listIDs))
	for _, id := range listIDs {
		args = append(args, id)
	}
	if err := c.db.Select(&rows, query, args...); err != nil {
		return nil, err
	}
	return rows, nil
}

func (c *Core) sqliteCampaignMediaRecordRows(mediaRecordIDs []string) ([]sqliteCampaignMediaRecordRow, error) {
	if len(mediaRecordIDs) == 0 {
		return nil, nil
	}

	rows := []sqliteCampaignMediaRecordRow{}
	query := `SELECT id, filename FROM media WHERE id IN (` + sqlitePlaceholders(len(mediaRecordIDs)) + `)`
	args := make([]any, 0, len(mediaRecordIDs))
	for _, id := range mediaRecordIDs {
		args = append(args, id)
	}
	if err := c.db.Select(&rows, query, args...); err != nil {
		return nil, err
	}
	return rows, nil
}

func (c *Core) sqliteCampaignDeleteRelationRecords(txApp pbcore.App, collectionName, campaignID string) error {
	records, err := txApp.FindAllRecords(
		collectionName,
		dbx.NewExp("campaign_id = {:campaign_id}", dbx.Params{"campaign_id": campaignID}),
	)
	if err != nil {
		return err
	}

	for _, rec := range records {
		if err := txApp.Delete(rec); err != nil {
			return err
		}
	}

	return nil
}

const (
	CampaignAnalyticsViews   = "views"
	CampaignAnalyticsClicks  = "clicks"
	CampaignAnalyticsBounces = "bounces"

	campaignTplDefault = "default"
	campaignTplArchive = "archive"
)

// QueryCampaigns retrieves paginated campaigns optionally filtering them by the given arbitrary
// query expression. It also returns the total number of records in the DB.
func (c *Core) QueryCampaigns(searchStr string, statuses, tags []string, orderBy, order string, getAll bool, permittedLists []int, offset, limit int, library ...CampaignLibraryFilter) (models.Campaigns, int, error) {
	return c.queryCampaignsSQLite(searchStr, statuses, tags, orderBy, order, getAll, permittedLists, offset, limit, library...)
}

// GetCampaign retrieves a campaign.
func (c *Core) GetCampaign(recordID, uuid, archiveSlug string) (models.Campaign, error) {
	return c.getCampaign(recordID, uuid, archiveSlug, campaignTplDefault)
}

// GetArchivedCampaign retrieves a campaign with the archive template body.
func (c *Core) GetArchivedCampaign(recordID, uuid, archiveSlug string) (models.Campaign, error) {
	out, err := c.getCampaign(recordID, uuid, archiveSlug, campaignTplArchive)
	if err != nil {
		return out, err
	}

	if !out.Archive {
		return models.Campaign{}, apperr.BadRequest(c.i18n.Ts("globals.messages.notFound", "name", "{globals.terms.campaign}"))
	}

	return out, nil
}

// getCampaign retrieves a campaign. If typlType=default, then the campaign's
// template body is returned as "template_body". If tplType="archive",
// the archive template is returned.
func (c *Core) getCampaign(recordID, uuid, archiveSlug string, tplType string) (models.Campaign, error) {
	return c.getCampaignSQLite(recordID, uuid, archiveSlug, tplType)
}

// GetCampaignForPreview retrieves a campaign with a template body. If the optional tplID is > 0
// that particular template is used, otherwise, the template saved on the campaign is.
func (c *Core) GetCampaignForPreview(recordID string, tplID string) (models.Campaign, error) {
	return c.getCampaignForPreviewSQLite(recordID, tplID)
}

// GetArchivedCampaigns retrieves archived campaigns. With full set, bodies,
// template bodies and stats are loaded for rendering; otherwise only the
// listing fields (subject, dates, slug, archive meta) are.
func (c *Core) GetArchivedCampaigns(offset, limit int, full bool) (models.Campaigns, int, error) {
	return c.getArchivedCampaignsSQLite(offset, limit, full)
}

// CreateCampaign creates a new campaign.
func (c *Core) CreateCampaign(o models.Campaign, listIDs []int, mediaRecordIDs []string) (models.Campaign, error) {
	c.log.Printf("core create campaign: name=%q content_type=%q list_ids=%v media_record_ids=%v sqlite=%v", o.Name, o.ContentType, listIDs, mediaRecordIDs, c.isSQLite())
	return c.createCampaignSQLite(o, listIDs, mediaRecordIDs)
}

// UpdateCampaign updates a campaign.
func (c *Core) UpdateCampaign(recordID string, o models.Campaign, listIDs []int, mediaRecordIDs []string) (models.Campaign, error) {
	return c.updateCampaignSQLite(recordID, o, listIDs, mediaRecordIDs)
}

var errLockedApproval = errors.New("Approved delivery is locked. Return scheduled campaigns to draft before editing.")

// UpdateCampaignStatus updates a campaign's status, eg: draft to running.
func (c *Core) UpdateCampaignStatus(recordID string, status string) (models.Campaign, error) {
	cm, err := c.GetCampaign(recordID, "", "")
	if err != nil {
		return models.Campaign{}, err
	}

	if cm.SubjectTest != nil && cm.SubjectTest.Awaiting && status != models.CampaignStatusCancelled {
		return models.Campaign{}, apperr.BadRequest("Choose a subject winner in Review to continue.")
	}
	errMsg := ""
	betweenBatches := cm.BetweenBatches()
	switch status {
	case models.CampaignStatusDraft:
		if cm.Status != models.CampaignStatusScheduled || cm.SubjectTest != nil {
			errMsg = c.i18n.T("campaigns.onlyScheduledAsDraft")
		} else if betweenBatches {
			// Part of the audience already has it; a draft would invite edits.
			errMsg = "This campaign is sending in batches. Pause or cancel it instead."
		}
	case models.CampaignStatusScheduled:
		if cm.Status != models.CampaignStatusDraft && cm.Status != models.CampaignStatusPaused {
			errMsg = c.i18n.T("campaigns.onlyDraftAsScheduled")
		}
		if !cm.SendAt.Valid {
			errMsg = c.i18n.T("campaigns.needsSendAt")
		}

	case models.CampaignStatusRunning:
		if cm.Status != models.CampaignStatusPaused && cm.Status != models.CampaignStatusDraft {
			errMsg = c.i18n.T("campaigns.onlyPausedDraft")
		}
	case models.CampaignStatusPaused:
		if cm.Status != models.CampaignStatusRunning && !betweenBatches &&
			!(cm.Status == models.CampaignStatusScheduled && cm.SubjectTest != nil) {
			errMsg = c.i18n.T("campaigns.onlyActivePause")
		}
	case models.CampaignStatusCancelled:
		if cm.Status != models.CampaignStatusRunning && cm.Status != models.CampaignStatusPaused && !betweenBatches {
			errMsg = c.i18n.T("campaigns.onlyActiveCancel")
		}
	default:
		return models.Campaign{}, apperr.BadRequest(c.i18n.T("globals.messages.invalidValue"))
	}

	if len(errMsg) > 0 {
		return models.Campaign{}, apperr.BadRequest(errMsg)
	}

	res, err := c.db.Exec(`UPDATE campaigns SET
		status=(CASE WHEN send_at IS NOT NULL AND send_at != '' AND ? = 'running' THEN 'scheduled' ELSE ? END),
		updated=(strftime('%Y-%m-%d %H:%M:%fZ'))
		WHERE id = ? AND status = ?
 AND (? NOT IN ('running','scheduled') OR NOT EXISTS (
 SELECT 1 FROM campaign_reviews WHERE campaign_id=campaigns.id AND required=1 AND state!='approved'))`, status, status, cm.RecordID, cm.Status, status)
	if err != nil {
		c.log.Printf("error updating campaign status: %v", err)

		return models.Campaign{}, apperr.Internal(c.i18n.Ts("globals.messages.errorUpdating", "name", "{globals.terms.campaign}", "error", dbErr(err)))
	}

	if n, _ := res.RowsAffected(); n == 0 {
		return models.Campaign{}, apperr.BadRequest("The campaign changed or still needs approval. Refresh Review before continuing.")
	}

	cm.Status = status
	if status == models.CampaignStatusRunning && cm.SendAt.Valid {
		cm.Status = models.CampaignStatusScheduled
	}
	return cm, nil
}

// CampaignLedgerInflightResult describes the outcome of a ResolveCampaignLedgerInflight
// call: how many ledger rows were transitioned and what the campaign counters look like
// after the operation.
type CampaignLedgerInflightResult struct {
	Action   string `json:"action"`
	Affected int64  `json:"affected"`
	ToSend   int    `json:"to_send"`
	Sent     int    `json:"sent"`
}

// CampaignRecoverResult describes the current or applied campaign recovery state.
type CampaignRecoverResult struct {
	campaignledger.RecoverStats
	Status string `json:"status,omitempty"`
	ToSend int    `json:"to_send,omitempty"`
}

// Valid actions for ResolveCampaignLedgerInflight.
const (
	CampaignLedgerInflightActionMarkSent     = "mark_sent"
	CampaignLedgerInflightActionResetPending = "reset_pending"
)

// ResolveCampaignLedgerInflight cleans up `campaign_send_ledger` rows that got stranded
// in status='inflight' (for example, because the pipe was paused/cancelled mid-batch
// before the row could be transitioned back to 'pending' or forward to 'sent').
//
// It refuses to run while the campaign is actively scheduled or running - those states
// are owned by the manager pipe, which already resets stranded rows at pipe start and
// cleanup. The admin endpoint is only useful for campaigns that have already exited the
// pipe (finished, cancelled, paused, draft).
//
// action:
//   - "mark_sent":     inflight → sent, then recompute campaign counters from the ledger.
//     Use when the messages were in fact delivered upstream (e.g. Quo accepted them) but
//     MarkSent never ran to close the ledger loop.
//   - "reset_pending": inflight → pending.
//     Use when you want the rows to be retried; pair with a resume/re-run of the campaign.
func (c *Core) ResolveCampaignLedgerInflight(recordID, action string) (CampaignLedgerInflightResult, error) {
	res := CampaignLedgerInflightResult{Action: action}

	cm, err := c.GetCampaign(recordID, "", "")
	if err != nil {
		return res, err
	}

	if cm.Status == models.CampaignStatusRunning || cm.Status == models.CampaignStatusScheduled {
		return res, apperr.BadRequest("cannot resolve stranded inflight rows while the campaign is scheduled or running; pause or cancel it first")
	}

	var n int64
	switch action {
	case CampaignLedgerInflightActionMarkSent:
		n, err = campaignledger.MarkInflightSent(c.db, recordID)
		if err != nil {
			c.log.Printf("error marking campaign ledger inflight as sent (%s): %v", recordID, err)
			return res, apperr.Internal(c.i18n.Ts("globals.messages.errorUpdating", "name", "{globals.terms.campaign}", "error", dbErr(err)))
		}
		if err := campaignledger.FinalizeCampaignStats(c.db, cm.ID, recordID); err != nil {
			c.log.Printf("error finalizing campaign stats after mark-sent (%s): %v", recordID, err)
			return res, apperr.Internal(c.i18n.Ts("globals.messages.errorUpdating", "name", "{globals.terms.campaign}", "error", dbErr(err)))
		}
	case CampaignLedgerInflightActionResetPending:
		n, err = campaignledger.ResetInflight(c.db, recordID)
		if err != nil {
			c.log.Printf("error resetting campaign ledger inflight (%s): %v", recordID, err)
			return res, apperr.Internal(c.i18n.Ts("globals.messages.errorUpdating", "name", "{globals.terms.campaign}", "error", dbErr(err)))
		}
	default:
		return res, apperr.BadRequest("invalid action; expected 'mark_sent' or 'reset_pending'")
	}
	res.Affected = n

	updated, err := c.GetCampaign(recordID, "", "")
	if err == nil {
		res.ToSend = updated.ToSend
		res.Sent = updated.Sent
	}
	return res, nil
}

func (c *Core) campaignRecoverCandidate(recordID string) (models.Campaign, error) {
	cm, err := c.GetCampaign(recordID, "", "")
	if err != nil {
		return models.Campaign{}, err
	}
	if cm.SubjectTest != nil && cm.SubjectTest.Awaiting {
		return models.Campaign{}, apperr.BadRequest("Choose a subject winner in Review to continue.")
	}
	if cm.Status != models.CampaignStatusPaused && cm.Status != models.CampaignStatusFinished {
		return models.Campaign{}, apperr.BadRequest("only paused or finished campaigns can be recovered")
	}
	return cm, nil
}

// PreviewCampaignRecover reports how many eligible recipients are missing from
// the ledger before an operator recovers a paused or finished campaign.
func (c *Core) PreviewCampaignRecover(recordID string) (CampaignRecoverResult, error) {
	cm, err := c.campaignRecoverCandidate(recordID)
	if err != nil {
		return CampaignRecoverResult{}, err
	}
	stats, err := campaignledger.RecoveryStats(c.db, recordID)
	if err != nil {
		c.log.Printf("error previewing campaign recovery (%s): %v", recordID, err)
		return CampaignRecoverResult{}, apperr.Internal(c.i18n.Ts("globals.messages.errorFetching", "name", "{globals.terms.campaign}", "error", dbErr(err)))
	}
	return CampaignRecoverResult{
		RecoverStats: stats,
		Status:       cm.Status,
		ToSend:       cm.ToSend,
	}, nil
}

// RecoverCampaign fills missing ledger rows for a paused or finished campaign,
// resets stranded inflight rows, reconciles counters, and starts it immediately.
func (c *Core) RecoverCampaign(recordID string) (CampaignRecoverResult, error) {
	cm, err := c.campaignRecoverCandidate(recordID)
	if err != nil {
		return CampaignRecoverResult{}, err
	}

	errUpdating := func(err error) error {
		c.log.Printf("error recovering campaign ledger (%s): %v", recordID, err)
		return apperr.Internal(c.i18n.Ts("globals.messages.errorUpdating", "name", "{globals.terms.campaign}", "error", dbErr(err)))
	}

	// The read-only stats and the chunked pending inserts run outside the write
	// transaction (like BackfillIfEmpty) so a large recovery doesn't hold the
	// SQLite writer for its whole duration. The campaign is still paused or
	// finished here, so nothing claims the new pending rows yet.
	stats, err := campaignledger.RecoveryStats(c.db, recordID)
	if err != nil {
		return CampaignRecoverResult{}, errUpdating(err)
	}
	inserted, err := campaignledger.InsertEligiblePending(c.db, recordID)
	if err != nil {
		return CampaignRecoverResult{}, errUpdating(err)
	}

	ctx := context.Background()
	tx, err := c.db.BeginTxx(ctx, nil)
	if err != nil {
		return CampaignRecoverResult{}, apperr.Internal(c.i18n.Ts("globals.messages.errorUpdating", "name", "{globals.terms.campaign}", "error", dbErr(err)))
	}
	defer tx.Rollback()

	reset, err := campaignledger.ResetInflight(tx, recordID)
	if err != nil {
		return CampaignRecoverResult{}, errUpdating(err)
	}
	if err := campaignledger.FinalizeCampaignStats(tx, cm.ID, recordID); err != nil {
		return CampaignRecoverResult{}, errUpdating(err)
	}

	if _, err := tx.ExecContext(ctx, `
UPDATE campaigns SET
  status = 'running',
  send_at = '',
  started_at = (CASE WHEN started_at IS NULL OR started_at='' THEN (strftime('%Y-%m-%d %H:%M:%fZ')) ELSE started_at END),
  updated = (strftime('%Y-%m-%d %H:%M:%fZ'))
WHERE id = ?`, recordID); err != nil {
		c.log.Printf("error starting recovered campaign (%s): %v", recordID, err)
		return CampaignRecoverResult{}, apperr.Internal(c.i18n.Ts("globals.messages.errorUpdating", "name", "{globals.terms.campaign}", "error", dbErr(err)))
	}

	if err := tx.Commit(); err != nil {
		return CampaignRecoverResult{}, apperr.Internal(c.i18n.Ts("globals.messages.errorUpdating", "name", "{globals.terms.campaign}", "error", dbErr(err)))
	}

	if after, err := campaignledger.RecoveryStats(c.db, recordID); err == nil {
		stats = after
	} else {
		c.log.Printf("error re-reading campaign recovery stats (%s): %v", recordID, err)
	}
	stats.Inserted = inserted
	stats.ResetInflight = reset

	updated, err := c.GetCampaign(recordID, "", "")
	if err != nil {
		return CampaignRecoverResult{}, err
	}
	return CampaignRecoverResult{
		RecoverStats: stats,
		Status:       updated.Status,
		ToSend:       updated.ToSend,
	}, nil
}

// UpdateCampaignArchive updates a campaign's archive properties.
func (c *Core) UpdateCampaignArchive(recordID string, enabled bool, tplID string, meta models.JSON, archiveSlug string) error {
	metaJSON, _ := json.Marshal(meta)
	if _, err := c.db.Exec(`UPDATE campaigns SET
		archive=?,
		archive_slug=(CASE WHEN ? = '' THEN NULL ELSE ? END),
		archive_template_id=(CASE WHEN ? != '' THEN ? ELSE archive_template_id END),
		archive_meta=(CASE WHEN ? != '' THEN ? ELSE archive_meta END),
		updated=(strftime('%Y-%m-%d %H:%M:%fZ'))
		WHERE id=?`,
		enabled, archiveSlug, archiveSlug, tplID, tplID, string(metaJSON), string(metaJSON), recordID); err != nil {
		c.log.Printf("error updating campaign: %v", err)
		return apperr.Internal(c.i18n.Ts("globals.messages.errorUpdating", "name", "{globals.terms.campaign}", "error", dbErr(err)))
	}
	return nil
}

// DeleteCampaign deletes a campaign.
func (c *Core) DeleteCampaign(recordID string) error {
	if strings.TrimSpace(recordID) == "" {
		return apperr.BadRequest(c.i18n.Ts("globals.messages.notFound", "name", "{globals.terms.campaign}"))
	}

	deleteErr := func(err error) error {
		c.log.Printf("error deleting campaign: %v", err)
		return apperr.Internal(c.i18n.Ts("globals.messages.errorDeleting", "name", "{globals.terms.campaign}", "error", dbErr(err)))
	}

	// The tables that grow with audience size are trimmed first in short
	// chunked transactions so a large campaign doesn't hold the writer lock
	// for one huge delete. Whatever is left (including rows written in the
	// meantime) goes with the campaign in a single transaction below.
	for _, table := range campaignBulkChildTables {
		if _, err := c.deleteInChunks(table, `campaign_id = ?`, recordID); err != nil {
			return deleteErr(err)
		}
	}

	tx, err := c.db.Beginx()
	if err != nil {
		return deleteErr(err)
	}
	defer tx.Rollback()
	for _, table := range campaignChildTables {
		if _, err := tx.Exec(`DELETE FROM `+table+` WHERE campaign_id = ?`, recordID); err != nil {
			return deleteErr(err)
		}
	}
	res, err := tx.Exec(`DELETE FROM campaigns WHERE id = ?`, recordID)
	if err != nil {
		return deleteErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return apperr.BadRequest(c.i18n.Ts("globals.messages.notFound", "name", "{globals.terms.campaign}"))
	}
	if err := tx.Commit(); err != nil {
		return deleteErr(err)
	}

	return nil
}

// campaignChildTables are the tables keyed by campaign_id that DeleteCampaign
// clears; campaignBulkChildTables is the subset that can hold one row per
// recipient and is pre-trimmed in chunks.
var (
	campaignChildTables     = []string{"campaign_lists", "campaign_media", "campaign_views", "link_clicks", "bounces", "campaign_unsubscribes", "campaign_send_ledger"}
	campaignBulkChildTables = []string{"campaign_views", "link_clicks", "bounces", "campaign_send_ledger"}
)

// DeleteCampaigns deletes multiple campaigns by IDs or by query.
func (c *Core) DeleteCampaigns(recordIDs []string, query string, hasAllPerm bool, permittedLists []int) error {
	targetRecordIDs := append([]string{}, recordIDs...)
	if len(targetRecordIDs) == 0 {
		searchStr := strings.TrimSpace(query)
		q := `SELECT DISTINCT c.id
			FROM campaigns c
			WHERE 1=1`
		args := []any{}

		if searchStr != "" {
			q += ` AND (c.name LIKE ?` + likeEsc + ` OR c.subject LIKE ?` + likeEsc + `)`
			s := likeContains(searchStr)
			args = append(args, s, s)
		}

		if !hasAllPerm {
			if len(permittedLists) == 0 {
				return nil
			}
			q += ` AND EXISTS (
				SELECT 1
				FROM campaign_lists cl
				LEFT JOIN lists l ON l.id = cl.list_id
				WHERE cl.campaign_id = c.id
				  AND l.rowid IN (` + sqlitePlaceholders(len(permittedLists)) + `)
			)`
			for _, listID := range permittedLists {
				args = append(args, listID)
			}
		}

		if err := c.db.Select(&targetRecordIDs, q, args...); err != nil {
			c.log.Printf("error deleting campaigns: %v", err)
			return apperr.Internal(c.i18n.Ts("globals.messages.errorDeleting", "name", "{globals.terms.campaigns}", "error", dbErr(err)))
		}
	}

	for _, recordID := range targetRecordIDs {
		if err := c.DeleteCampaign(recordID); err != nil {
			return err
		}
	}

	return nil
}

// CampaignHasLists checks if a campaign has any of the given list IDs.
func (c *Core) CampaignHasLists(recordID string, listIDs []int) (bool, error) {
	if len(listIDs) == 0 {
		return false, nil
	}

	q := `SELECT EXISTS (
		SELECT 1 FROM campaign_lists cl JOIN lists l ON l.id=cl.list_id WHERE cl.campaign_id = ? AND l.rowid IN (` + sqlitePlaceholders(len(listIDs)) + `)
	);`
	args := []any{recordID}
	for _, lid := range listIDs {
		args = append(args, lid)
	}

	has := false
	if err := c.db.Get(&has, q, args...); err != nil {
		c.log.Printf("error checking campaign lists: %v", err)
		return false, apperr.Internal(c.i18n.Ts("globals.messages.errorFetching", "name", "{globals.terms.campaign}", "error", dbErr(err)))
	}
	return has, nil
}

func (c *Core) queryCampaignsSQLite(searchStr string, statuses, tags []string, orderBy, order string, getAll bool, permittedLists []int, offset, limit int, library ...CampaignLibraryFilter) (models.Campaigns, int, error) {
	query := `
	SELECT c.rowid AS id, c.id AS record_id, c.created AS created_at, c.updated AS updated_at, c.uuid, c.type, c.name,
 COALESCE((SELECT state FROM campaign_reviews WHERE campaign_id=c.id),'') AS review_state,
 COALESCE((SELECT required FROM campaign_reviews WHERE campaign_id=c.id),0) AS approval_required,
		c.subject, c.from_email, '' AS body, '' AS body_source, '' AS altbody, c.send_at, c.status, c.content_type,
		c.tags, c.resend_days, c.resend_subject, c.subject_b, c.subject_settings, c.subject_test, c.delivery_rules, c.activity_rules, c.engagement, c.non_opener_source, c.include_tags, c.exclude_tags, c.headers, c.attribs, tpl.id AS template_id, c.messenger, c.archive, c.archive_slug,
		atpl.id AS archive_template_id, c.archive_meta, c.started_at, c.to_send, c.sent,
		'' AS template_body,
		'' AS template_type,
		0 AS total,
		COALESCE((
			SELECT json_group_array(json_object('id', COALESCE(l.id, cl.list_id), 'name', cl.list_name))
			FROM campaign_lists cl
			LEFT JOIN lists l ON l.id = cl.list_id
			WHERE cl.campaign_id = c.id
		), '[]') AS lists,
		COALESCE((
			SELECT json_group_array(json_object('id', m.id, 'filename', cm.filename))
			FROM campaign_media cm
			LEFT JOIN media m ON m.id = cm.media_id
			WHERE cm.campaign_id = c.id
		), '[]') AS media,
		0 AS views,
		0 AS raw_views,
		0 AS suspected_views,
		0 AS clicks,
		0 AS bounces
	FROM campaigns c
	LEFT JOIN templates tpl ON tpl.id = c.template_id
	LEFT JOIN templates atpl ON atpl.id = c.archive_template_id
	WHERE 1=1
	`

	args := []any{}
	if len(statuses) > 0 {
		query += ` AND c.status IN (` + sqlitePlaceholders(len(statuses)) + `)`
		for _, s := range statuses {
			args = append(args, s)
		}
	}

	for _, t := range tags {
		t = strings.TrimSpace(t)
		if t == "" {
			continue
		}
		query += ` AND INSTR(c.tags, ?) > 0`
		args = append(args, t)
	}

	if searchStr != "" {
		query += ` AND (c.name LIKE ?` + likeEsc + ` OR c.subject LIKE ?` + likeEsc + `)`
		s := likeContains(searchStr)
		args = append(args, s, s)
	}

	if !getAll {
		if len(permittedLists) == 0 {
			return models.Campaigns{}, 0, nil
		}
		query += ` AND EXISTS (
			SELECT 1
			FROM campaign_lists cl
			LEFT JOIN lists l ON l.id = cl.list_id
			WHERE cl.campaign_id = c.id
			  AND l.rowid IN (` + sqlitePlaceholders(len(permittedLists)) + `)
		)`
		for _, id := range permittedLists {
			args = append(args, id)
		}
	}

	if len(library) > 0 && (library[0].Folder != "" || library[0].Favorites) {
		f := library[0]
		query += " AND EXISTS (SELECT 1 FROM campaign_organizers o WHERE o.campaign_id=c.id AND o.owner=?"
		args = append(args, f.Owner)
		if f.Favorites {
			query += " AND o.favorite=1"
		}
		if f.Folder != "" {
			query += " AND o.folder=?"
			args = append(args, f.Folder)
		}
		query += ")"
	}
	whereSQL := query[strings.Index(query, "WHERE 1=1"):]
	countArgs := append([]any{}, args...)

	orderMap := map[string]string{
		"id":         "c.rowid",
		"name":       "c.name",
		"subject":    "c.subject",
		"status":     "c.status",
		"created_at": "c.created",
		"updated_at": "c.updated",
	}
	sortCol, ok := orderMap[orderBy]
	if !ok {
		sortCol = "c.created"
	}
	if order != SortAsc && order != SortDesc {
		order = SortDesc
	}
	query += ` ORDER BY ` + sortCol + ` ` + strings.ToUpper(order)
	if limit > 0 {
		query += ` LIMIT ? OFFSET ?`
		args = append(args, limit, offset)
	}

	rows := []sqliteCampaignRow{}
	if err := c.db.Select(&rows, query, args...); err != nil {
		c.log.Printf("error fetching campaigns: %v", err)
		return nil, 0, apperr.Internal(c.i18n.Ts("globals.messages.errorFetching", "name", "{globals.terms.campaign}", "error", dbErr(err)))
	}

	out := sqliteCampaignRowsToModels(rows)
	if err := c.attachCampaignStats(out); err != nil {
		c.log.Printf("error fetching campaign stats: %v", err)
		return nil, 0, apperr.Internal(c.i18n.Ts("globals.messages.errorFetching", "name", "{globals.terms.campaign}", "error", dbErr(err)))
	}

	total := 0
	if err := c.db.Get(&total, `SELECT COUNT(*) FROM campaigns c `+whereSQL, countArgs...); err != nil {
		c.log.Printf("error counting campaigns: %v", err)
		return nil, 0, apperr.Internal(c.i18n.Ts("globals.messages.errorFetching", "name", "{globals.terms.campaign}", "error", dbErr(err)))
	}
	return out, total, nil
}

func (c *Core) getCampaignSQLite(recordID, uuid, archiveSlug string, tplType string) (models.Campaign, error) {
	q := `
	SELECT c.rowid AS id, c.id AS record_id, c.created AS created_at, c.updated AS updated_at, c.uuid, c.type, c.name,
 COALESCE((SELECT state FROM campaign_reviews WHERE campaign_id=c.id),'') AS review_state,
 COALESCE((SELECT required FROM campaign_reviews WHERE campaign_id=c.id),0) AS approval_required,
		c.subject, c.from_email, c.body, c.body_source, c.altbody, c.send_at, c.status, c.content_type,
		c.tags, c.resend_days, c.resend_subject, c.subject_b, c.subject_settings, c.subject_test, c.delivery_rules, c.activity_rules, c.engagement, c.non_opener_source, c.include_tags, c.exclude_tags, c.headers, c.attribs, tpl.id AS template_id, c.messenger, c.archive, c.archive_slug,
		atpl.id AS archive_template_id, c.archive_meta, c.started_at, c.to_send, c.sent,
		COALESCE(
			t.body,
			CASE
				WHEN c.messenger = 'quo' OR c.messenger LIKE 'ch:%' THEN (SELECT body FROM templates WHERE is_default = 1 AND type = 'campaign_sms' LIMIT 1)
				ELSE (SELECT body FROM templates WHERE is_default = 1 AND type = 'campaign' LIMIT 1)
			END,
			''
		) AS template_body,
		COALESCE(
			t.type,
			CASE
				WHEN c.messenger = 'quo' OR c.messenger LIKE 'ch:%' THEN (SELECT type FROM templates WHERE is_default = 1 AND type = 'campaign_sms' LIMIT 1)
				ELSE (SELECT type FROM templates WHERE is_default = 1 AND type = 'campaign' LIMIT 1)
			END,
			''
		) AS template_type,
		COALESCE((
			SELECT json_group_array(json_object('id', COALESCE(l.id, cl.list_id), 'name', cl.list_name))
			FROM campaign_lists cl
			LEFT JOIN lists l ON l.id = cl.list_id
			WHERE cl.campaign_id = c.id
		), '[]') AS lists,
		COALESCE((
			SELECT json_group_array(json_object('id', m.id, 'filename', cm.filename))
			FROM campaign_media cm
			LEFT JOIN media m ON m.id = cm.media_id
			WHERE cm.campaign_id = c.id
		), '[]') AS media,
		(SELECT ` + sqliteUniqueCampaignViewsExpr("cv", "COALESCE(cv.is_suspected_privacy_open, 0) = 0") + ` FROM campaign_views cv WHERE cv.campaign_id = c.id) AS views,
		(SELECT ` + sqliteUniqueCampaignViewsExpr("cv", "") + ` FROM campaign_views cv WHERE cv.campaign_id = c.id) AS raw_views,
		(SELECT ` + sqliteUniqueCampaignViewsExpr("cv", "COALESCE(cv.is_suspected_privacy_open, 0) = 1") + ` FROM campaign_views cv WHERE cv.campaign_id = c.id) AS suspected_views,
		(SELECT COUNT(*) FROM link_clicks lc WHERE lc.campaign_id = c.id) AS clicks,
		(SELECT COUNT(*) FROM bounces b WHERE b.campaign_id = c.id) AS bounces
	FROM campaigns c
	LEFT JOIN templates tpl ON tpl.id = c.template_id
	LEFT JOIN templates atpl ON atpl.id = c.archive_template_id
	LEFT JOIN templates t ON t.id = (CASE WHEN ? = 'default' THEN c.template_id ELSE c.archive_template_id END)
	WHERE `

	args := []any{tplType}
	switch {
	case strings.TrimSpace(recordID) != "":
		q += "c.id = ?"
		args = append(args, recordID)
	case archiveSlug != "":
		q += "c.archive_slug = ?"
		args = append(args, archiveSlug)
	default:
		q += "c.uuid = ?"
		args = append(args, uuid)
	}
	q += " LIMIT 1"

	var row sqliteCampaignRow
	if err := c.db.Get(&row, q, args...); err != nil {
		if err == sql.ErrNoRows {
			return models.Campaign{}, apperr.BadRequest(c.i18n.Ts("globals.messages.notFound", "name", "{globals.terms.campaign}"))
		}
		c.log.Printf("error fetching campaign: %v", err)
		return models.Campaign{}, apperr.Internal(c.i18n.Ts("globals.messages.errorFetching", "name", "{globals.terms.campaign}", "error", dbErr(err)))
	}

	return sqliteCampaignRowToModel(row), nil
}

func (c *Core) getCampaignForPreviewSQLite(recordID string, tplID string) (models.Campaign, error) {
	var row sqliteCampaignRow
	if err := c.db.Get(&row, `
		SELECT c.rowid AS id, c.id AS record_id, c.created AS created_at, c.updated AS updated_at, c.uuid, c.type, c.name,
			c.subject, c.from_email, c.body, c.body_source, c.altbody, c.send_at, c.status, c.content_type,
			c.tags, c.resend_days, c.resend_subject, c.subject_b, c.subject_settings, c.subject_test, c.delivery_rules, c.activity_rules, c.engagement, c.non_opener_source, c.include_tags, c.exclude_tags, c.headers, c.attribs, tpl.id AS template_id, c.messenger, c.archive, c.archive_slug,
			atpl.id AS archive_template_id, c.archive_meta, c.started_at, c.to_send, c.sent,
			COALESCE(t.body, '') AS template_body,
			COALESCE(t.type, '') AS template_type,
			COALESCE((
				SELECT json_group_array(json_object('id', COALESCE(l.id, cl.list_id), 'name', cl.list_name))
				FROM campaign_lists cl
				LEFT JOIN lists l ON l.id = cl.list_id
				WHERE cl.campaign_id = c.id
			), '[]') AS lists,
			'[]' AS media,
			-- Previews only render content; live stats aren't needed.
			0 AS views, 0 AS raw_views, 0 AS suspected_views, 0 AS clicks, 0 AS bounces,
			0 AS total
		FROM campaigns c
		LEFT JOIN templates tpl ON tpl.id = c.template_id
		LEFT JOIN templates atpl ON atpl.id = c.archive_template_id
		LEFT JOIN templates t ON t.id = (CASE WHEN ? = '' THEN c.template_id ELSE ? END)
		WHERE c.id = ?
	`, tplID, tplID, recordID); err != nil {
		if err == sql.ErrNoRows {
			return models.Campaign{}, apperr.BadRequest(c.i18n.Ts("globals.messages.notFound", "name", "{globals.terms.campaign}"))
		}
		c.log.Printf("error fetching campaign: %v", err)
		return models.Campaign{}, apperr.Internal(c.i18n.Ts("globals.messages.errorFetching", "name", "{globals.terms.campaign}", "error", dbErr(err)))
	}

	return sqliteCampaignRowToModel(row), nil
}

func (c *Core) getArchivedCampaignsSQLite(offset, limit int, full bool) (models.Campaigns, int, error) {
	rows := []sqliteCampaignRow{}
	content := `c.body, c.body_source, c.altbody,`
	templateCols := `
			COALESCE(
				t.body,
				CASE
					WHEN c.messenger = 'quo' OR c.messenger LIKE 'ch:%' THEN (SELECT body FROM templates WHERE is_default = 1 AND type = 'campaign_sms' LIMIT 1)
					ELSE (SELECT body FROM templates WHERE is_default = 1 AND type = 'campaign' LIMIT 1)
				END,
				''
			) AS template_body,
			COALESCE(
				t.type,
				CASE
					WHEN c.messenger = 'quo' OR c.messenger LIKE 'ch:%' THEN (SELECT type FROM templates WHERE is_default = 1 AND type = 'campaign_sms' LIMIT 1)
					ELSE (SELECT type FROM templates WHERE is_default = 1 AND type = 'campaign' LIMIT 1)
				END,
				''
			) AS template_type,`
	if !full {
		content = `'' AS body, '' AS body_source, '' AS altbody,`
		templateCols = `
			'' AS template_body,
			'' AS template_type,`
	}
	if err := c.db.Select(&rows, `
		SELECT 0 AS total, c.rowid AS id, c.id AS record_id, c.created AS created_at, c.updated AS updated_at, c.uuid, c.type, c.name,
			c.subject, c.from_email, `+content+` c.send_at, c.status, c.content_type,
			c.tags, c.resend_days, c.resend_subject, c.subject_b, c.subject_settings, c.subject_test, c.delivery_rules, c.activity_rules, c.engagement, c.non_opener_source, c.include_tags, c.exclude_tags, c.headers, c.attribs, tpl.id AS template_id, c.messenger, c.archive, c.archive_slug,
			atpl.id AS archive_template_id, c.archive_meta, c.started_at, c.to_send, c.sent,`+templateCols+`
			'[]' AS lists,
			'[]' AS media,
			0 AS views,
			0 AS raw_views,
			0 AS suspected_views,
			0 AS clicks,
			0 AS bounces
		FROM campaigns c
		LEFT JOIN templates tpl ON tpl.id = c.template_id
		LEFT JOIN templates atpl ON atpl.id = c.archive_template_id
		LEFT JOIN templates t ON t.id = c.archive_template_id
		WHERE c.archive = 1 AND c.type = 'regular' AND c.status IN ('running', 'paused', 'finished')
		ORDER BY c.created DESC
		LIMIT ? OFFSET ?
	`, limit, offset); err != nil {
		c.log.Printf("error fetching public campaigns: %v", err)
		return nil, 0, apperr.Internal(c.i18n.Ts("globals.messages.errorFetching", "name", "{globals.terms.campaign}", "error", dbErr(err)))
	}

	out := sqliteCampaignRowsToModels(rows)
	if full {
		if err := c.attachCampaignStats(out); err != nil {
			c.log.Printf("error fetching campaign stats: %v", err)
			return nil, 0, apperr.Internal(c.i18n.Ts("globals.messages.errorFetching", "name", "{globals.terms.campaign}", "error", dbErr(err)))
		}
	}
	total := 0
	if err := c.db.Get(&total, `
		SELECT COUNT(*) FROM campaigns c
		WHERE c.archive = 1 AND c.type = 'regular' AND c.status IN ('running', 'paused', 'finished')
	`); err != nil {
		c.log.Printf("error counting public campaigns: %v", err)
		return nil, 0, apperr.Internal(c.i18n.Ts("globals.messages.errorFetching", "name", "{globals.terms.campaign}", "error", dbErr(err)))
	}
	return out, total, nil
}

func (c *Core) createCampaignSQLite(o models.Campaign, listIDs []int, mediaRecordIDs []string) (models.Campaign, error) {
	c.log.Printf("create campaign sqlite: begin name=%q content_type=%q archive=%v altbody_valid=%v archive_slug_valid=%v send_at_valid=%v template_id_valid=%v archive_template_id_valid=%v",
		o.Name, o.ContentType, o.Archive, o.AltBody.Valid, o.ArchiveSlug.Valid, o.SendAt.Valid, o.TemplateID.Valid, o.ArchiveTemplateID.Valid)
	uu, err := uuid.NewV4()
	if err != nil {
		c.log.Printf("error generating UUID: %v", err)
		return models.Campaign{}, apperr.Internal(c.i18n.Ts("globals.messages.errorUUID", "error", err.Error()))
	}

	type tplInfo struct {
		ID         sql.NullInt64  `db:"id"`
		Type       string         `db:"type"`
		Body       string         `db:"body"`
		BodySource sql.NullString `db:"body_source"`
	}

	campaignType := o.Type
	if campaignType == "" {
		campaignType = models.CampaignTypeRegular
	}
	messenger := strings.TrimSpace(o.Messenger)
	if messenger == "" {
		messenger = "email"
	}

	var tpl tplInfo
	if o.TemplateID.Valid && strings.TrimSpace(o.TemplateID.String) != "" {
		_ = c.db.Get(&tpl, `SELECT id, type, body, body_source FROM templates WHERE id = ? LIMIT 1`, o.TemplateID.String)
	} else if models.ChannelFor(messenger).TextPipeline {
		_ = c.db.Get(&tpl, `SELECT id, type, body, body_source FROM templates WHERE is_default = 1 AND type = ? LIMIT 1`, models.TemplateTypeCampaignSMS)
	} else if o.ContentType != models.CampaignContentTypeVisual {
		_ = c.db.Get(&tpl, `SELECT id, type, body, body_source FROM templates WHERE is_default = 1 AND type = ? LIMIT 1`, models.TemplateTypeCampaign)
	}
	c.log.Printf("create campaign sqlite: template resolved name=%q tpl_type=%q tpl_id_valid=%v", o.Name, tpl.Type, tpl.ID.Valid)

	contentType := o.ContentType
	if models.ChannelFor(messenger).TextPipeline {
		contentType = models.CampaignContentTypePlain
	} else if contentType == "" {
		contentType = models.CampaignContentTypeRichtext
	}
	body := o.Body
	bodySource := o.BodySource
	templateID := o.TemplateID

	// Visual designs with a content slot can wrap a text editor's message.
	// Only import the design as the message when it isn't being used as a wrapper.
	wrap := models.HasContentSlot(tpl.Body) && contentType != models.CampaignContentTypeVisual && contentType != models.CampaignContentTypeGrapes
	if tpl.Type == models.TemplateTypeCampaignVisual && !models.ChannelFor(messenger).TextPipeline && !wrap {
		contentType = models.CampaignContentTypeVisual
		templateID.Valid = false
		templateID.String = ""
		if body == "" {
			body = tpl.Body
		}
		if !bodySource.Valid && tpl.BodySource.Valid {
			bodySource.Valid = true
			bodySource.String = tpl.BodySource.String
		}
	} else if body == "" && tpl.Body != "" && !wrap {
		body = tpl.Body
		if !bodySource.Valid && tpl.BodySource.Valid {
			bodySource.Valid = true
			bodySource.String = tpl.BodySource.String
		}
	}

	templateRecordID, err := c.sqliteTemplateRecordID(templateID)
	if err != nil {
		c.log.Printf("create campaign sqlite: template record id lookup failed name=%q error=%v", o.Name, err)
		return models.Campaign{}, err
	}
	archiveTemplateRecordID, err := c.sqliteTemplateRecordID(o.ArchiveTemplateID)
	if err != nil {
		c.log.Printf("create campaign sqlite: archive template record id lookup failed name=%q error=%v", o.Name, err)
		return models.Campaign{}, err
	}
	c.log.Printf("create campaign sqlite: normalized fields name=%q send_at=%q template_record_id=%q archive_template_record_id=%q archive_slug=%q body_source_len=%d",
		o.Name, sqliteCampaignTimeValue(o.SendAt), templateRecordID, archiveTemplateRecordID, sqliteCampaignStringValue(o.ArchiveSlug), len(sqliteCampaignStringValue(bodySource)))

	listRows, err := c.sqliteCampaignListRecordRows(listIDs)
	if err != nil {
		return models.Campaign{}, err
	}
	mediaRows, err := c.sqliteCampaignMediaRecordRows(mediaRecordIDs)
	if err != nil {
		return models.Campaign{}, err
	}
	c.log.Printf("create campaign sqlite: resolved %d list records and %d media records for name=%q", len(listRows), len(mediaRows), o.Name)

	if err := validateQuoCampaign(messenger, campaignType, contentType); err != nil {
		return models.Campaign{}, apperr.BadRequest(err.Error())
	}
	if err := validateCampaignTemplateType(messenger, tpl.Type); err != nil {
		return models.Campaign{}, apperr.BadRequest(err.Error())
	}

	pb := c.db.PocketBase()
	if pb == nil {
		return models.Campaign{}, apperr.Internal(c.i18n.Ts("globals.messages.errorCreating", "name", "{globals.terms.campaign}", "error", "pocketbase is not initialized"))
	}

	if err := pb.RunInTransaction(func(txApp pbcore.App) error {
		campaignsCol, err := txApp.FindCollectionByNameOrId("campaigns")
		if err != nil {
			return err
		}

		campaignRec := pbcore.NewRecord(campaignsCol)
		status := o.Status
		if status == "" {
			status = models.CampaignStatusDraft
		}

		campaignRec.Set("uuid", uu.String())
		campaignRec.Set("type", campaignType)
		campaignRec.Set("name", o.Name)
		campaignRec.Set("subject", o.Subject)
		campaignRec.Set("from_email", o.FromEmail)
		campaignRec.Set("body", body)
		campaignRec.Set("body_source", sqliteCampaignStringValue(bodySource))
		campaignRec.Set("altbody", sqliteCampaignAltBodyValue(o.AltBody))
		campaignRec.Set("content_type", contentType)
		campaignRec.Set("send_at", sqliteCampaignTimeValue(o.SendAt))
		campaignRec.Set("headers", o.Headers)
		campaignRec.Set("attribs", o.Attribs)
		campaignRec.Set("status", status)
		campaignRec.Set("tags", normalizeTags(o.Tags))
		campaignRec.Set("resend_days", o.ResendDays)
		campaignRec.Set("resend_subject", o.ResendSubject)
		campaignRec.Set("subject_settings", o.SubjectSettings.Defaults())
		campaignRec.Set("subject_b", o.SubjectB)
		campaignRec.Set("delivery_rules", o.DeliveryRules)
		campaignRec.Set("activity_rules", o.ActivityRules)
		campaignRec.Set("engagement", o.Engagement)
		campaignRec.Set("non_opener_source", o.NonOpenerSource)
		campaignRec.Set("include_tags", NormalizeCampaignTags(o.IncludeTags))
		campaignRec.Set("exclude_tags", NormalizeCampaignTags(o.ExcludeTags))
		campaignRec.Set("messenger", messenger)
		campaignRec.Set("template_id", templateRecordID)
		campaignRec.Set("to_send", 0)
		campaignRec.Set("sent", 0)
		campaignRec.Set("archive", o.Archive)
		campaignRec.Set("archive_slug", sqliteCampaignStringValue(o.ArchiveSlug))
		campaignRec.Set("archive_template_id", archiveTemplateRecordID)
		campaignRec.Set("archive_meta", o.ArchiveMeta)
		if err := txApp.Save(campaignRec); err != nil {
			return err
		}
		c.log.Printf("create campaign sqlite: saved campaign record name=%q record_id=%q", o.Name, campaignRec.Id)

		if len(listRows) > 0 {
			campaignListsCol, err := txApp.FindCollectionByNameOrId("campaign_lists")
			if err != nil {
				return err
			}
			for _, row := range listRows {
				rec := pbcore.NewRecord(campaignListsCol)
				rec.Set("campaign_id", campaignRec.Id)
				rec.Set("list_id", row.ID)
				rec.Set("list_name", row.Name)
				if err := txApp.Save(rec); err != nil {
					return err
				}
			}
		}

		if len(mediaRows) > 0 {
			campaignMediaCol, err := txApp.FindCollectionByNameOrId("campaign_media")
			if err != nil {
				return err
			}
			for _, row := range mediaRows {
				rec := pbcore.NewRecord(campaignMediaCol)
				rec.Set("campaign_id", campaignRec.Id)
				rec.Set("media_id", row.ID)
				rec.Set("filename", row.Filename)
				if err := txApp.Save(rec); err != nil {
					return err
				}
			}
		}

		return nil
	}); err != nil {
		c.log.Printf("error creating campaign: %v", err)
		return models.Campaign{}, apperr.Internal(c.i18n.Ts("globals.messages.errorCreating", "name", "{globals.terms.campaign}", "error", dbErr(err)))
	}
	c.log.Printf("create campaign sqlite: committed name=%q uuid=%q", o.Name, uu.String())

	out, err := c.GetCampaign("", uu.String(), "")
	if err != nil {
		return models.Campaign{}, err
	}
	if err := c.sqliteUpdateCampaignToSendEstimate(out.RecordID, campaignType); err != nil {
		return models.Campaign{}, err
	}

	return c.GetCampaign("", uu.String(), "")
}

func (c *Core) updateCampaignSQLite(recordID string, o models.Campaign, listIDs []int, mediaRecordIDs []string) (models.Campaign, error) {
	campaignRecID := recordID

	templateRecordID, err := c.sqliteTemplateRecordID(o.TemplateID)
	if err != nil {
		return models.Campaign{}, err
	}
	archiveTemplateRecordID, err := c.sqliteTemplateRecordID(o.ArchiveTemplateID)
	if err != nil {
		return models.Campaign{}, err
	}
	listRows, err := c.sqliteCampaignListRecordRows(listIDs)
	if err != nil {
		return models.Campaign{}, err
	}
	mediaRows, err := c.sqliteCampaignMediaRecordRows(mediaRecordIDs)
	if err != nil {
		return models.Campaign{}, err
	}

	recPreview, err := c.db.PocketBase().FindRecordById("campaigns", campaignRecID)
	if err != nil {
		return models.Campaign{}, err
	}
	campType := recPreview.GetString("type")
	if strings.TrimSpace(o.Type) != "" {
		campType = o.Type
	}
	msgr := strings.TrimSpace(o.Messenger)
	if msgr == "" {
		msgr = recPreview.GetString("messenger")
	}
	if msgr == "" {
		msgr = "email"
	}
	contentType := o.ContentType
	if models.ChannelFor(msgr).TextPipeline {
		contentType = models.CampaignContentTypePlain
	}
	if err := validateQuoCampaign(msgr, campType, contentType); err != nil {
		return models.Campaign{}, apperr.BadRequest(err.Error())
	}
	if o.TemplateID.Valid && strings.TrimSpace(o.TemplateID.String) != "" {
		var tplType string
		_ = c.db.Get(&tplType, `SELECT type FROM templates WHERE id = ? LIMIT 1`, o.TemplateID.String)
		if err := validateCampaignTemplateType(msgr, tplType); err != nil {
			return models.Campaign{}, apperr.BadRequest(err.Error())
		}
	}

	pb := c.db.PocketBase()
	if pb == nil {
		return models.Campaign{}, apperr.Internal(c.i18n.Ts("globals.messages.errorUpdating", "name", "{globals.terms.campaign}", "error", "pocketbase is not initialized"))
	}

	if err := pb.RunInTransaction(func(txApp pbcore.App) error {
		rec, err := txApp.FindRecordById("campaigns", campaignRecID)
		if err != nil {
			return err
		}

		// Fail closed if a draft was scheduled or started while the edit was in flight.
		if state := rec.GetString("subject_test"); rec.GetString("status") != o.Status || (state != "" && state != "null") {
			return apperr.BadRequest(c.i18n.T("campaigns.cantUpdate"))
		}
		if rec.GetString("status") != "draft" {
			var locked bool
			if err := txApp.DB().NewQuery("SELECT EXISTS(SELECT 1 FROM campaign_reviews WHERE campaign_id={:id} AND required=1)").Bind(dbx.Params{"id": campaignRecID}).Row(&locked); err != nil {
				return err
			}
			if locked {
				return errLockedApproval
			}
		}
		if _, err := txApp.DB().NewQuery("UPDATE campaign_reviews SET state='revised',revision=revision+1 WHERE campaign_id={:id} AND state IN ('approved','pending')").Bind(dbx.Params{"id": campaignRecID}).Execute(); err != nil {
			return err
		}
		before := SavedMessage(rec)
		track := rec.GetString("messenger") == "email" && rec.GetString("type") == "regular"
		rec.Set("name", o.Name)
		rec.Set("subject", o.Subject)
		rec.Set("from_email", o.FromEmail)
		rec.Set("body", o.Body)
		rec.Set("altbody", sqliteCampaignAltBodyValue(o.AltBody))
		rec.Set("content_type", contentType)
		rec.Set("send_at", sqliteCampaignTimeValue(o.SendAt))
		rec.Set("headers", o.Headers)
		rec.Set("attribs", o.Attribs)
		rec.Set("tags", normalizeTags(o.Tags))
		rec.Set("resend_days", o.ResendDays)
		rec.Set("resend_subject", o.ResendSubject)
		rec.Set("subject_settings", o.SubjectSettings.Defaults())
		rec.Set("subject_b", o.SubjectB)
		rec.Set("delivery_rules", o.DeliveryRules)
		rec.Set("activity_rules", o.ActivityRules)
		rec.Set("engagement", o.Engagement)
		rec.Set("non_opener_source", o.NonOpenerSource)
		rec.Set("include_tags", NormalizeCampaignTags(o.IncludeTags))
		rec.Set("exclude_tags", NormalizeCampaignTags(o.ExcludeTags))
		rec.Set("messenger", msgr)
		rec.Set("template_id", templateRecordID)
		rec.Set("archive", o.Archive)
		rec.Set("archive_slug", sqliteCampaignStringValue(o.ArchiveSlug))
		rec.Set("archive_template_id", archiveTemplateRecordID)
		rec.Set("archive_meta", o.ArchiveMeta)
		rec.Set("body_source", sqliteCampaignStringValue(o.BodySource))
		if err := txApp.Save(rec); err != nil {
			return err
		}

		if track && before != SavedMessage(rec) {
			if err := archiveMessage(txApp, campaignRecID, before); err != nil {
				return err
			}
		}
		if err := c.sqliteCampaignDeleteRelationRecords(txApp, "campaign_lists", campaignRecID); err != nil {
			return err
		}
		if len(listRows) > 0 {
			campaignListsCol, err := txApp.FindCollectionByNameOrId("campaign_lists")
			if err != nil {
				return err
			}
			for _, row := range listRows {
				link := pbcore.NewRecord(campaignListsCol)
				link.Set("campaign_id", campaignRecID)
				link.Set("list_id", row.ID)
				link.Set("list_name", row.Name)
				if err := txApp.Save(link); err != nil {
					return err
				}
			}
		}
		if err := c.sqliteCampaignDeleteRelationRecords(txApp, "campaign_media", campaignRecID); err != nil {
			return err
		}
		if len(mediaRows) > 0 {
			campaignMediaCol, err := txApp.FindCollectionByNameOrId("campaign_media")
			if err != nil {
				return err
			}
			for _, row := range mediaRows {
				link := pbcore.NewRecord(campaignMediaCol)
				link.Set("campaign_id", campaignRecID)
				link.Set("media_id", row.ID)
				link.Set("filename", row.Filename)
				if err := txApp.Save(link); err != nil {
					return err
				}
			}
		}
		return nil
	}); err != nil {
		c.log.Printf("error updating campaign: %v", err)
		if errors.Is(err, errLockedApproval) {
			return models.Campaign{}, apperr.BadRequest(err.Error())
		}
		return models.Campaign{}, apperr.Internal(c.i18n.Ts("globals.messages.errorUpdating", "name", "{globals.terms.campaign}", "error", dbErr(err)))
	}
	if err := c.sqliteUpdateCampaignToSendEstimate(recordID, o.Type); err != nil {
		return models.Campaign{}, err
	}
	return c.GetCampaign(recordID, "", "")
}

func (c *Core) sqliteUpdateCampaignToSendEstimate(recordID, campaignType string) error {
	if strings.TrimSpace(recordID) == "" {
		return nil
	}
	if strings.TrimSpace(campaignType) == "" {
		campaignType = models.CampaignTypeRegular
	}

	var toSend int
	if err := c.db.Get(&toSend, `
		SELECT
			COUNT(DISTINCT s.rowid) AS to_send
		FROM campaigns c
		JOIN campaign_lists cl ON cl.campaign_id = c.id
		JOIN lists l ON l.id = cl.list_id
		JOIN subscriber_lists sl ON sl.list_id = cl.list_id
		JOIN subscribers s ON s.id = sl.subscriber_id
		WHERE c.id = ?
		  AND s.status != 'blocklisted'
		  `+campaignledger.RecipientMembershipSQL()+`
		  AND (
		    COALESCE(json_array_length(c.include_tags), 0) = 0 OR
		    EXISTS (
		      SELECT 1
		      FROM json_each(COALESCE(json_extract(s.attribs, '$.tags'), '[]')) jt
		      JOIN json_each(COALESCE(c.include_tags, '[]')) it
		        ON lower(trim(CAST(jt.value AS TEXT))) = lower(trim(CAST(it.value AS TEXT)))
		    )
		  )
		  AND NOT EXISTS (
		    SELECT 1
		    FROM json_each(COALESCE(json_extract(s.attribs, '$.tags'), '[]')) jt
		    JOIN json_each(COALESCE(c.exclude_tags, '[]')) et
		      ON lower(trim(CAST(jt.value AS TEXT))) = lower(trim(CAST(et.value AS TEXT)))
		  )
	`, recordID); err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "no such column: c.include_tags") {
			if err2 := c.db.Get(&toSend, `
				SELECT
					COUNT(DISTINCT s.rowid) AS to_send
				FROM campaigns c
				JOIN campaign_lists cl ON cl.campaign_id = c.id
				JOIN lists l ON l.id = cl.list_id
				JOIN subscriber_lists sl ON sl.list_id = cl.list_id
				JOIN subscribers s ON s.id = sl.subscriber_id
				WHERE c.id = ?
				  AND s.status != 'blocklisted'
				  `+campaignledger.RecipientMembershipSQL()+`
			`, recordID); err2 != nil {
				return err2
			}
		} else {
			return err
		}
	}

	_, err := c.db.Exec(`UPDATE campaigns SET to_send = ?, updated=(strftime('%Y-%m-%d %H:%M:%fZ')) WHERE id = ?`, toSend, recordID)
	return err
}

func (c *Core) isSQLite() bool {
	return c.db != nil && strings.Contains(strings.ToLower(c.db.DriverName()), "sqlite")
}

func sqlitePlaceholders(n int) string {
	if n < 1 {
		return ""
	}
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}

// GetRunningCampaignStats returns the progress stats of running campaigns.
func (c *Core) GetRunningCampaignStats() ([]models.CampaignStats, error) {
	rows := []sqliteCampaignStatsRow{}
	if err := c.db.Select(&rows, `SELECT
		rowid AS id,
		status,
		to_send,
		sent,
		started_at,
		updated AS updated_at
	FROM campaigns
	WHERE status = ?`, models.CampaignStatusRunning); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}

		c.log.Printf("error fetching campaign stats: %v", err)
		return nil, apperr.Internal(c.i18n.Ts("globals.messages.errorFetching", "name", "{globals.terms.campaign}", "error", dbErr(err)))
	} else if len(rows) == 0 {
		return nil, nil
	}

	return sqliteCampaignStatsRowsToModels(rows), nil
}

func (c *Core) GetCampaignAnalyticsCounts(campRecordIDs []string, typ, fromDate, toDate, timeZone string) ([]models.CampaignAnalyticsCount, error) {
	return c.getCampaignAnalyticsCountsSQLite(campRecordIDs, typ, fromDate, toDate, timeZone)
}

// GetCampaignAnalyticsLinks returns link click analytics for the given campaign record IDs.
func (c *Core) GetCampaignAnalyticsLinks(campRecordIDs []string, typ, fromDate, toDate, timeZone string) ([]models.CampaignAnalyticsLink, error) {
	return c.getCampaignAnalyticsLinksSQLite(campRecordIDs, fromDate, toDate, timeZone)
}

// RegisterCampaignView registers a subscriber's view on a campaign.
func (c *Core) RegisterCampaignView(campUUID, subUUID string, event models.OpenEvent) error {
	w, err := c.PrepareCampaignView(campUUID, subUUID, event)
	if err != nil || w == nil {
		return err
	}
	if err := c.ExecPendingWrites([]PendingWrite{*w}); err != nil {
		c.log.Printf("error registering campaign view: %s", err)
		return apperr.Internal(c.i18n.Ts("globals.messages.errorUpdating", "name", "{globals.terms.campaign}", "error", dbErr(err)))
	}
	return nil
}

// PrepareCampaignView resolves an open-pixel hit into the campaign_views
// insert it needs (nil when the campaign is unknown) without writing, so
// callers can commit many views in one transaction.
func (c *Core) PrepareCampaignView(campUUID, subUUID string, event models.OpenEvent) (*PendingWrite, error) {
	event = normalizeOpenEvent(event)

	var row struct {
		CampaignID   string         `db:"campaign_id"`
		SubscriberID sql.NullString `db:"subscriber_id"`
		StartedAt    string         `db:"started_at"`
		SendAt       string         `db:"send_at"`
		LedgerSentAt string         `db:"ledger_sent_at"`
	}
	if err := c.db.Get(&row, `
		SELECT
			c.id AS campaign_id,
			s.id AS subscriber_id,
			COALESCE(c.started_at, '') AS started_at,
			COALESCE(c.send_at, '') AS send_at,
			COALESCE(csl.updated, '') AS ledger_sent_at
		FROM campaigns c
		LEFT JOIN subscribers s ON (
			length(trim(?)) > 0 AND (s.uuid = ? OR s.id = ?)
		)
		LEFT JOIN campaign_send_ledger csl
			ON csl.campaign_id = c.id
			AND csl.subscriber_id = s.id
			AND csl.status = 'sent'
		WHERE (c.uuid = ? OR c.id = ?)
		LIMIT 1
	`, subUUID, subUUID, subUUID, campUUID, campUUID); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		c.log.Printf("error resolving campaign view target: %s", err)
		return nil, apperr.Internal(c.i18n.Ts("globals.messages.errorUpdating", "name", "{globals.terms.campaign}", "error", dbErr(err)))
	}

	startedAt := time.Time{}
	if parsed := parseNullTime(row.StartedAt); parsed.Valid {
		startedAt = parsed.Time
	}
	sendAt := time.Time{}
	if parsed := parseNullTime(row.SendAt); parsed.Valid {
		sendAt = parsed.Time
	}
	ledgerSentAt := time.Time{}
	if parsed := parseNullTime(row.LedgerSentAt); parsed.Valid {
		ledgerSentAt = parsed.Time
	}

	referenceAt, referenceType := campaignPrivacyReferenceWithLedger(ledgerSentAt, sendAt, startedAt)
	suspected, meta, err := classifyPrivacyOpen(event, referenceAt, referenceType)
	if err != nil {
		c.log.Printf("error marshaling campaign view metadata: %s", err)
		meta = "{}"
	}

	return &PendingWrite{
		Query: `INSERT INTO campaign_views (campaign_id, subscriber_id, meta, is_suspected_privacy_open, created)
		VALUES (?, ?, ?, ?, ?)`,
		Args: []any{row.CampaignID, row.SubscriberID, meta, suspected, sqliteTimestampValue(event.OpenedAt)},
	}, nil
}

// GetLinkURL returns the original URL for a link record id or legacy link UUID without recording a click.
func (c *Core) GetLinkURL(linkKey string) (string, error) {
	var url string
	if err := c.db.Get(&url, `SELECT url FROM links WHERE id = ? OR uuid = ?`, linkKey, linkKey); err != nil {
		c.log.Printf("error getting link URL: %s", err)
		return "", apperr.Internal(c.i18n.Ts("public.errorProcessingRequest"))
	}
	return url, nil
}

// RegisterCampaignLinkClick registers a subscriber's link click on a campaign.
// linkKey is links.id (record id) or links.uuid (legacy). campKey and subKey are campaign/subscriber
// record ids or legacy UUIDs; subKey may be empty when individual tracking is disabled.
func (c *Core) RegisterCampaignLinkClick(linkKey, campKey, subKey string) (string, error) {
	var out struct {
		ID  string `db:"id"`
		URL string `db:"url"`
	}

	if err := c.db.Get(&out, `SELECT id, url FROM links WHERE id = ? OR uuid = ?`, linkKey, linkKey); err != nil {
		if err == sql.ErrNoRows {
			return "", apperr.BadRequest(c.i18n.Ts("public.invalidLink"))
		}
		c.log.Printf("error registering link click: %s", err)
		return "", apperr.Internal(c.i18n.Ts("public.errorProcessingRequest"))
	}

	if _, err := c.db.Exec(`
		INSERT INTO link_clicks (campaign_id, subscriber_id, link_id, created)
		SELECT c.id, s.id, ?, (strftime('%Y-%m-%d %H:%M:%fZ'))
		FROM campaigns c
		LEFT JOIN subscribers s ON (
			length(trim(?)) > 0 AND (s.uuid = ? OR s.id = ?)
		)
		WHERE (c.uuid = ? OR c.id = ?)
		LIMIT 1
	`, out.ID, subKey, subKey, subKey, campKey, campKey); err != nil {
		c.log.Printf("error registering link click: %s", err)
		return "", apperr.Internal(c.i18n.Ts("public.errorProcessingRequest"))
	}

	return out.URL, nil
}

func (c *Core) getCampaignAnalyticsCountsSQLite(campRecordIDs []string, typ, fromDate, toDate, timeZone string) ([]models.CampaignAnalyticsCount, error) {
	if !strHasLen(fromDate, 10, 30) || !strHasLen(toDate, 10, 30) {
		return nil, apperr.BadRequest(c.i18n.T("analytics.invalidDates"))
	}
	recordIDs := make([]string, 0, len(campRecordIDs))
	for _, id := range campRecordIDs {
		id = strings.TrimSpace(id)
		if id != "" {
			recordIDs = append(recordIDs, id)
		}
	}
	if len(recordIDs) == 0 {
		return []models.CampaignAnalyticsCount{}, nil
	}

	tzName := strings.TrimSpace(timeZone)
	if tzName == "" {
		tzName = "UTC"
	}
	loc, err := time.LoadLocation(tzName)
	if err != nil {
		c.log.Printf("invalid analytics timezone %q; falling back to UTC", tzName)
		tzName = "UTC"
		loc = time.UTC
	}

	table := ""
	countExpr := "COUNT(*)"
	groupByPeriod := true
	switch typ {
	case "views":
		table = "campaign_views"
		countExpr = "COUNT(CASE WHEN COALESCE(" + table + ".is_suspected_privacy_open, 0) = 0 THEN 1 END)"
	case "views_total":
		table = "campaign_views"
		countExpr = "COUNT(CASE WHEN COALESCE(" + table + ".is_suspected_privacy_open, 0) = 0 THEN 1 END)"
		groupByPeriod = false
	case "views_unique":
		table = "campaign_views"
		countExpr = sqliteUniqueCampaignViewsExpr(table, "COALESCE("+table+".is_suspected_privacy_open, 0) = 0")
	case "views_unique_total":
		table = "campaign_views"
		countExpr = sqliteUniqueCampaignViewsExpr(table, "COALESCE("+table+".is_suspected_privacy_open, 0) = 0")
		groupByPeriod = false
	case "views_raw":
		table = "campaign_views"
	case "views_raw_total":
		table = "campaign_views"
		groupByPeriod = false
	case "views_unique_raw":
		table = "campaign_views"
		countExpr = sqliteUniqueCampaignViewsExpr(table, "")
	case "views_unique_raw_total":
		table = "campaign_views"
		countExpr = sqliteUniqueCampaignViewsExpr(table, "")
		groupByPeriod = false
	case "views_suspected":
		table = "campaign_views"
		countExpr = "COUNT(CASE WHEN COALESCE(" + table + ".is_suspected_privacy_open, 0) = 1 THEN 1 END)"
	case "views_suspected_total":
		table = "campaign_views"
		countExpr = "COUNT(CASE WHEN COALESCE(" + table + ".is_suspected_privacy_open, 0) = 1 THEN 1 END)"
		groupByPeriod = false
	case "views_unique_suspected":
		table = "campaign_views"
		countExpr = sqliteUniqueCampaignViewsExpr(table, "COALESCE("+table+".is_suspected_privacy_open, 0) = 1")
	case "views_unique_suspected_total":
		table = "campaign_views"
		countExpr = sqliteUniqueCampaignViewsExpr(table, "COALESCE("+table+".is_suspected_privacy_open, 0) = 1")
		groupByPeriod = false
	case "clicks":
		table = "link_clicks"
	case "bounces":
		table = "bounces"
	case "unsubscribes":
		table = "campaign_unsubscribes"
	default:
		return nil, apperr.BadRequest(c.i18n.T("globals.messages.invalidData"))
	}

	fromSQL, err := normalizeAnalyticsDateInput(fromDate, false)
	if err != nil {
		return nil, apperr.BadRequest(c.i18n.T("analytics.invalidDates"))
	}
	toSQL, err := normalizeAnalyticsDateInput(toDate, true)
	if err != nil {
		return nil, apperr.BadRequest(c.i18n.T("analytics.invalidDates"))
	}
	fromTime, _ := time.Parse("2006-01-02 15:04:05", fromSQL)
	toTime, _ := time.Parse("2006-01-02 15:04:05", toSQL)

	// Bucket the selected end date by hour in the requested timezone,
	// and all previous dates by day in that same timezone.
	toLocal := toTime.In(loc)
	splitTimeLocal := time.Date(toLocal.Year(), toLocal.Month(), toLocal.Day(), 0, 0, 0, 0, loc)
	splitTime := splitTimeLocal.UTC()
	if splitTime.Before(fromTime) {
		splitTime = fromTime
	}
	splitSQL := splitTime.Format("2006-01-02 15:04:05")

	q := ""
	args := []any{}
	if groupByPeriod {
		q = `
			SELECT
				campaign_id,
				` + countExpr + ` AS count,
				CASE
					WHEN created >= ? THEN 'hour'
					ELSE 'day'
				END AS bucket,
				CASE
					WHEN created >= ? THEN strftime('%Y-%m-%d %H:00:00', created)
					ELSE strftime('%Y-%m-%d 00:00:00', created)
				END AS ts
			FROM ` + table + `
			WHERE campaign_id IN (` + sqlitePlaceholders(len(recordIDs)) + `)
			  AND created >= ?
			  AND created <= ?
			GROUP BY campaign_id, bucket, ts
			ORDER BY ts ASC`
		args = []any{splitSQL, splitSQL}
	} else {
		q = `
			SELECT
				campaign_id,
				` + countExpr + ` AS count,
				'day' AS bucket,
				? AS ts
			FROM ` + table + `
			WHERE campaign_id IN (` + sqlitePlaceholders(len(recordIDs)) + `)
			  AND created >= ?
			  AND created <= ?
			GROUP BY campaign_id
			ORDER BY campaign_id ASC`
		args = []any{fromSQL}
	}
	for _, id := range recordIDs {
		args = append(args, id)
	}
	args = append(args, fromSQL, toSQL)

	var rows []struct {
		CampaignID string `db:"campaign_id"`
		Bucket     string `db:"bucket"`
		Count      int    `db:"count"`
		TS         string `db:"ts"`
	}
	if err := c.db.Select(&rows, q, args...); err != nil {
		c.log.Printf("error fetching campaign %s: %v", typ, err)
		return nil, apperr.Internal(c.i18n.Ts("globals.messages.errorFetching", "name", "{globals.terms.analytics}", "error", dbErr(err)))
	}

	type groupedKey struct {
		CampaignID string
		Bucket     string
		TS         string
	}
	grouped := make(map[groupedKey]int, len(rows))

	for _, r := range rows {
		t, err := time.Parse("2006-01-02 15:04:05", r.TS)
		if err != nil {
			continue
		}

		// Re-bucket SQL UTC timestamps into the requested timezone so labels align
		// with user-local day/hour boundaries.
		local := t.In(loc)
		var bucketLocal time.Time
		if r.Bucket == "hour" {
			bucketLocal = time.Date(local.Year(), local.Month(), local.Day(), local.Hour(), 0, 0, 0, loc)
		} else {
			bucketLocal = time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, loc)
		}
		bucketUTC := bucketLocal.UTC()
		key := groupedKey{
			CampaignID: r.CampaignID,
			Bucket:     r.Bucket,
			TS:         bucketUTC.Format("2006-01-02 15:04:05"),
		}
		grouped[key] += r.Count
	}

	out := make([]models.CampaignAnalyticsCount, 0, len(grouped))
	for k, count := range grouped {
		ts, err := time.Parse("2006-01-02 15:04:05", k.TS)
		if err != nil {
			continue
		}
		out = append(out, models.CampaignAnalyticsCount{
			CampaignID: k.CampaignID,
			Bucket:     k.Bucket,
			Count:      count,
			Timestamp:  ts,
		})
	}

	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Timestamp.Equal(out[j].Timestamp) {
			return out[i].CampaignID < out[j].CampaignID
		}
		return out[i].Timestamp.Before(out[j].Timestamp)
	})

	return out, nil
}

func (c *Core) getCampaignAnalyticsLinksSQLite(campRecordIDs []string, fromDate, toDate, timeZone string) ([]models.CampaignAnalyticsLink, error) {
	recordIDs := make([]string, 0, len(campRecordIDs))
	for _, id := range campRecordIDs {
		id = strings.TrimSpace(id)
		if id != "" {
			recordIDs = append(recordIDs, id)
		}
	}
	if len(recordIDs) == 0 {
		return []models.CampaignAnalyticsLink{}, nil
	}

	tzName := strings.TrimSpace(timeZone)
	if tzName == "" {
		tzName = "UTC"
	}
	if _, err := time.LoadLocation(tzName); err != nil {
		c.log.Printf("invalid analytics timezone %q; falling back to UTC", tzName)
	}

	fromSQL, err := normalizeAnalyticsDateInput(fromDate, false)
	if err != nil {
		return nil, apperr.BadRequest(c.i18n.T("analytics.invalidDates"))
	}
	toSQL, err := normalizeAnalyticsDateInput(toDate, true)
	if err != nil {
		return nil, apperr.BadRequest(c.i18n.T("analytics.invalidDates"))
	}

	q := `
		SELECT COUNT(*) AS count, links.url
		FROM link_clicks
		LEFT JOIN links ON link_clicks.link_id = links.id
		WHERE campaign_id IN (` + sqlitePlaceholders(len(recordIDs)) + `)
		  AND link_clicks.created >= ?
		  AND link_clicks.created <= ?
		GROUP BY links.url
		ORDER BY count DESC
		LIMIT 50`

	args := make([]any, 0, len(recordIDs)+2)
	for _, id := range recordIDs {
		args = append(args, id)
	}
	args = append(args, fromSQL, toSQL)

	out := []models.CampaignAnalyticsLink{}
	if err := c.db.Select(&out, q, args...); err != nil {
		c.log.Printf("error fetching campaign links: %v", err)
		return nil, apperr.Internal(c.i18n.Ts("globals.messages.errorFetching", "name", "{globals.terms.analytics}", "error", dbErr(err)))
	}
	return out, nil
}

// DeleteCampaignViews deletes campaign views older than a given date.
func (c *Core) DeleteCampaignViews(before time.Time) error {
	if _, err := c.deleteInChunks("campaign_views", `created < ?`, before.UTC().Format("2006-01-02 15:04:05")); err != nil {
		c.log.Printf("error deleting campaign views: %s", err)
		return apperr.Internal(c.i18n.Ts("public.errorProcessingRequest"))
	}

	return nil
}

func (c *Core) DeleteCampaignConversions(before time.Time) error {
	_, err := c.deleteInChunks("campaign_conversions", "created < ?", before.UTC().Format("2006-01-02T15:04:05.000Z"))
	return err
}

// DeleteCampaignLinkClicks deletes campaign clicks older than a given date.
func (c *Core) DeleteCampaignLinkClicks(before time.Time) error {
	if _, err := c.deleteInChunks("link_clicks", `created < ?`, before.UTC().Format("2006-01-02 15:04:05")); err != nil {
		c.log.Printf("error deleting campaign link clicks: %s", err)
		return apperr.Internal(c.i18n.Ts("public.errorProcessingRequest"))
	}

	return nil
}

// HasNonOpenerSource checks for a completed email with retained recipient history.
func (c *Core) HasNonOpenerSource(source string) (bool, error) {
	var available bool
	if err := c.db.Get(&available, `SELECT EXISTS(SELECT 1 FROM campaigns c
  JOIN campaign_send_ledger l ON l.campaign_id=c.id
  WHERE c.id=? AND c.type='regular' AND c.messenger='email' AND c.status='finished'
  AND l.status='sent')`, source); err != nil {
		return false, err
	}
	return available, nil
}

// ChooseSubjectWinner releases the remaining audience once. A cancelled,
// already decided or still sampling campaign cannot be resumed by a stale vote.
func (c *Core) ChooseSubjectWinner(id, winner string) (models.Campaign, error) {
	if winner != "A" && winner != "B" {
		return models.Campaign{}, apperr.BadRequest("Choose subject A or B.")
	}
	result, err := c.db.Exec(`UPDATE campaigns SET status='running',send_at='',
 subject_test=json_set(subject_test,'$.winner',?,'$.awaiting',json('false')),
 updated=strftime('%Y-%m-%d %H:%M:%fZ','now')
 WHERE id=? AND status='paused' AND json_extract(subject_settings,'$.metric')='manual'
 AND json_extract(subject_test,'$.awaiting')=1 AND json_extract(subject_test,'$.winner')=''`, winner, id)
	if err != nil {
		return models.Campaign{}, err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return models.Campaign{}, err
	}
	if n != 1 {
		return models.Campaign{}, apperr.BadRequest("This campaign is no longer waiting for a winner. Refresh to see its current status.")
	}
	return c.GetCampaign(id, "", "")
}
