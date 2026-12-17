package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	pbcore "ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/compdani/list_pocket/internal/apperr"
	"html/template"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/compdani/list_pocket/internal/auth"
	"github.com/compdani/list_pocket/internal/campaignledger"
	"github.com/compdani/list_pocket/internal/core"
	"github.com/compdani/list_pocket/internal/manager"
	"github.com/compdani/list_pocket/internal/notifs"
	"github.com/compdani/list_pocket/internal/phoneutil"
	"github.com/compdani/list_pocket/models"
	"gopkg.in/volatiletech/null.v6"
)

// campReq is a wrapper over the Campaign model for receiving
// campaign creation and update data from APIs.
type campReq struct {
	models.Campaign

	// This overrides Campaign.Lists to receive and
	// write a list of int IDs during creation and updation.
	// Campaign.Lists is JSONText for sending lists children
	// to the outside world.
	ListIDs       []int    `json:"lists"`
	ListRecordIDs []string `json:"list_record_ids"`

	// MediaIDs are deprecated integer rowids. Prefer MediaRecordIDs.
	MediaIDs       []int    `json:"media"`
	MediaRecordIDs []string `json:"media_record_ids"`

	Batching campaignBatchingReq `json:"batching"`

	// This is only relevant to campaign test requests.
	SubscriberEmails []string `json:"subscribers"`
}

// campContentReq wraps params coming from API requests for converting
// campaign content formats.
type campContentReq struct {
	models.Campaign
	From string `json:"from"`
	To   string `json:"to"`
}

var (
	reFromAddress = regexp.MustCompile(`((.+?)\s)?<(.+?)@(.+?)>`)
	reSlug        = regexp.MustCompile(`[^\p{L}\p{M}\p{N}]`)
)

func (a *App) resolveCampaignRouteID(re *pbcore.RequestEvent) (string, error) {
	recordID := strings.TrimSpace(pathParam(re, "id"))
	if recordID == "" {
		return "", apperr.BadRequest("invalid ID")
	}

	return recordID, nil
}

func bindCampaignReq(re *pbcore.RequestEvent, out *campReq) error {
	body, err := io.ReadAll(re.Request.Body)
	if err != nil {
		return err
	}

	// Malformed input is the caller's mistake, so it's a 400: nothing was written, and
	// callers such as the assistant can correct it and try again.
	normalized, err := normalizeCampaignReqBody(body)
	if err != nil {
		return apperr.BadRequest("invalid campaign data: " + err.Error())
	}
	if err := json.Unmarshal(normalized, out); err != nil {
		return apperr.BadRequest("invalid campaign data: " + err.Error())
	}
	return nil
}

func normalizeCampaignReqBody(body []byte) ([]byte, error) {
	if len(bytes.TrimSpace(body)) == 0 {
		return body, nil
	}

	payload := map[string]json.RawMessage{}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, err
	}

	if raw, ok := payload["body_source"]; ok {
		raw = bytes.TrimSpace(raw)
		if len(raw) > 0 && raw[0] != '"' && string(raw) != "null" {
			encoded, err := json.Marshal(string(raw))
			if err != nil {
				return nil, err
			}
			payload["body_source"] = encoded
		}
	}

	// "lists" takes int IDs, but a campaign read back lists them as {"id", "name"}
	// objects with record IDs. Accept those (and bare record ID strings) too.
	if raw, ok := payload["lists"]; ok && string(bytes.TrimSpace(raw)) != "null" {
		var vals []any
		if err := json.Unmarshal(raw, &vals); err != nil {
			return nil, fmt.Errorf("lists must be an array: %w", err)
		}
		listIDs := make([]int, 0, len(vals))
		listRecordIDs := []string{}
		if raw, ok := payload["list_record_ids"]; ok {
			_ = json.Unmarshal(raw, &listRecordIDs)
		}
		seen := map[string]bool{}
		for _, id := range listRecordIDs {
			seen[id] = true
		}
		addRecordID := func(id string) {
			if id = strings.TrimSpace(id); id != "" && !seen[id] {
				seen[id] = true
				listRecordIDs = append(listRecordIDs, id)
			}
		}
		for _, v := range vals {
			if obj, ok := v.(map[string]any); ok {
				v = obj["id"]
			}
			switch n := v.(type) {
			case float64:
				listIDs = append(listIDs, int(n))
			case string:
				if id, err := strconv.Atoi(strings.TrimSpace(n)); err == nil {
					listIDs = append(listIDs, id)
				} else {
					if strings.TrimSpace(n) == "" {
						return nil, errors.New("empty list ID")
					}
					addRecordID(n)
				}
			default:
				return nil, errors.New("invalid list ID")
			}
		}
		encoded, err := json.Marshal(listIDs)
		if err != nil {
			return nil, err
		}
		payload["lists"] = encoded
		if len(listRecordIDs) > 0 {
			if encoded, err = json.Marshal(listRecordIDs); err != nil {
				return nil, err
			}
			payload["list_record_ids"] = encoded
		}
	}

	mediaRecordIDs := []string{}
	if raw, ok := payload["media_record_ids"]; ok {
		_ = json.Unmarshal(raw, &mediaRecordIDs)
	}

	if raw, ok := payload["media"]; ok {
		var vals []any
		if err := json.Unmarshal(raw, &vals); err != nil {
			return nil, err
		}

		mediaIDs := make([]int, 0, len(vals))
		for _, v := range vals {
			switch n := v.(type) {
			case float64:
				mediaIDs = append(mediaIDs, int(n))
			case string:
				s := strings.TrimSpace(n)
				if s == "" {
					continue
				}
				if id, err := strconv.Atoi(s); err == nil {
					mediaIDs = append(mediaIDs, id)
				} else {
					mediaRecordIDs = append(mediaRecordIDs, s)
				}
			}
		}

		encoded, err := json.Marshal(mediaIDs)
		if err != nil {
			return nil, err
		}
		payload["media"] = encoded
	}

	if len(mediaRecordIDs) > 0 {
		encoded, err := json.Marshal(mediaRecordIDs)
		if err != nil {
			return nil, err
		}
		payload["media_record_ids"] = encoded
	}

	return json.Marshal(payload)
}

func campaignListRecordIDs(raw any) []string {
	if raw == nil {
		return nil
	}

	type campaignListRef struct {
		ID string `json:"id"`
	}

	var lists []campaignListRef
	switch v := raw.(type) {
	case []byte:
		_ = json.Unmarshal(v, &lists)
	case string:
		_ = json.Unmarshal([]byte(v), &lists)
	}

	out := make([]string, 0, len(lists))
	for _, item := range lists {
		if id := strings.TrimSpace(item.ID); id != "" {
			out = append(out, id)
		}
	}

	return out
}

// GetCampaigns handles retrieval of campaigns.
func (a *App) GetCampaigns(re *pbcore.RequestEvent) error {
	// Get the authenticated user.
	user := auth.GetUserRE(re)

	var (
		hasAllPerm     = user.HasPerm(auth.PermCampaignsGetAll)
		permittedLists []int
		err            error
	)

	if !hasAllPerm {
		// Either the user has campaigns:get_all permissions and can view all campaigns,
		// or the campaigns are filtered by the lists the user has get|manage access to.
		permittedRecordIDs := []string{}
		hasAllPerm, permittedRecordIDs = user.GetPermittedLists(auth.PermTypeGet | auth.PermTypeManage)
		permittedLists, err = a.core.ResolveListIDs(nil, permittedRecordIDs)
		if err != nil {
			return apperr.BadRequest(a.i18n.Ts("globals.messages.errorInvalidIDs", "error", err.Error()))
		}
	}

	var (
		pg = a.pg.NewFromURL(re.Request.URL.Query())

		status    = re.Request.URL.Query()["status"]
		tags      = re.Request.URL.Query()["tag"]
		query     = strings.TrimSpace(re.Request.FormValue("query"))
		orderBy   = re.Request.FormValue("order_by")
		order     = re.Request.FormValue("order")
		noBody, _ = strconv.ParseBool(queryParam(re, "no_body"))
	)

	// Query and retrieve campaigns from the DB.
	res, total, err := a.core.QueryCampaigns(query, status, tags, orderBy, order, hasAllPerm, permittedLists, pg.Offset, pg.Limit, core.CampaignLibraryFilter{Owner: user.RecordID, Folder: queryParam(re, "folder"), Favorites: queryParam(re, "favorites") == "true"})
	if err != nil {
		return err
	}

	// Remove the body from the response if requested.
	if noBody {
		for i := range res {
			res[i].Body = ""
			res[i].BodySource.Valid = false
		}
	}

	// Paginate the response.
	if len(res) == 0 {
		return okJSON(re, models.PageResults{Results: []models.Campaign{}})
	}

	out := models.PageResults{
		Query:   query,
		Results: res,
		Total:   total,
		Page:    pg.Page,
		PerPage: pg.PerPage,
	}

	return okJSON(re, out)
}

// GetCampaign handles retrieval of campaigns.
func (a *App) GetCampaign(re *pbcore.RequestEvent) error {
	// Get the campaign ID.
	recordID, err := a.resolveCampaignRouteID(re)
	if err != nil {
		return err
	}

	// Check if the user has access to the campaign.
	if err := a.checkCampaignPerm(auth.PermTypeGet, recordID, re); err != nil {
		return err
	}

	// Get the campaign from the DB.
	out, err := a.core.GetCampaign(recordID, "", "")
	if err != nil {
		return err
	}

	// Blank out the body if requested.
	noBody, _ := strconv.ParseBool(queryParam(re, "no_body"))
	if noBody {
		out.Body = ""
	}

	return okJSON(re, out)
}

// PreviewCampaign renders the HTML preview of a campaign body.
func (a *App) PreviewCampaign(re *pbcore.RequestEvent) error {
	// Get the campaign ID.
	recordID, err := a.resolveCampaignRouteID(re)
	if err != nil {
		return err
	}

	// Check if the user has access to the campaign.
	if err := a.checkCampaignPerm(auth.PermTypeGet, recordID, re); err != nil {
		return err
	}

	var (
		isPost      = re.Request.Method == http.MethodPost
		contentType = re.Request.FormValue("content_type")
		tplID       = strings.TrimSpace(re.Request.FormValue("template_id"))
	)
	// For visual content, template ID for previewing is irrelevant.
	if contentType == models.CampaignContentTypeVisual {
		tplID = ""
	}

	// Get the campaign from the DB for previewing with the `template_body` field.
	camp, err := a.core.GetCampaignForPreview(recordID, tplID)
	if err != nil {
		return err
	}

	// There's a body in the request to preview instead of the body in the DB.
	if isPost {
		camp.ContentType = contentType
		camp.Body = re.Request.FormValue("body")
		preheader := re.Request.FormValue("preheader")
		if camp.Attribs == nil {
			camp.Attribs = models.JSON{}
		}
		if strings.TrimSpace(preheader) == "" {
			delete(camp.Attribs, "preheader")
		} else {
			camp.Attribs["preheader"] = preheader
		}

		// For visual campaigns, template body from the DB shouldn't be used.
		if contentType == models.CampaignContentTypeVisual {
			camp.TemplateBody = ""
		}
	}

	return a.renderCampaignPreview(re, camp, false)
}

// PreviewCampaignDraft renders an unsaved email without creating a campaign.
func (a *App) PreviewCampaignDraft(re *pbcore.RequestEvent) error {
	var draft struct {
		Subject     string `json:"subject"`
		Body        string `json:"body"`
		ContentType string `json:"content_type"`
		TemplateID  string `json:"template_id"`
		Preheader   string `json:"preheader"`
	}
	if err := bindJSON(re, &draft); err != nil {
		return err
	}
	camp := models.Campaign{Type: models.CampaignTypeRegular, Messenger: "email", Body: draft.Body,
		Subject: draft.Subject, ContentType: draft.ContentType, Attribs: models.JSON{"preheader": draft.Preheader}}
	if draft.TemplateID != "" {
		tpl, err := a.core.GetTemplate(draft.TemplateID, false)
		if err != nil {
			return err
		}
		if !tpl.IsEmailWrapper() {
			return apperr.BadRequest("This template cannot wrap an email message.")
		}
		camp.TemplateBody, camp.TemplateType = tpl.Body, tpl.Type
	}
	return a.renderCampaignPreview(re, camp, true)
}

func (a *App) renderCampaignPreview(re *pbcore.RequestEvent, camp models.Campaign, asJSON bool) error {
	// Use dummy identifiers so {{ TrackView }} / {{ TrackLink }} in previews never resolve to real analytics.
	camp.UUID = dummySubscriber.UUID
	camp.RecordID = models.PreviewTrackingRecordID
	if err := camp.CompileTemplate(a.manager.TemplateFuncs(&camp)); err != nil {
		a.log.Printf("error compiling template: %v", err)
		return apperr.BadRequest(a.i18n.Ts("templates.errorCompiling", "error", err.Error()))
	}

	// Render the message body.
	msg, err := a.manager.NewCampaignMessage(&camp, dummySubscriber)
	if err != nil {
		a.log.Printf("error rendering message: %v", err)
		return apperr.BadRequest(a.i18n.Ts("templates.errorRendering", "error", err.Error()))
	}

	if asJSON {
		return okJSON(re, map[string]string{"html": string(msg.Body())})
	}
	// Plaintext headers for plain body.
	if camp.ContentType == models.CampaignContentTypePlain {
		return writeBlob(re, http.StatusOK, "text/plain; charset=utf-8", msg.Body())
	}

	return writeBlob(re, http.StatusOK, "text/html; charset=utf-8", msg.Body())
}

// PreviewCampaignArchive renders the public campaign archives page.
func (a *App) PreviewCampaignArchive(re *pbcore.RequestEvent) error {
	// Get the campaign ID.
	recordID, err := a.resolveCampaignRouteID(re)
	if err != nil {
		return err
	}

	// Check if the user has access to the campaign.
	if err := a.checkCampaignPerm(auth.PermTypeGet, recordID, re); err != nil {
		return err
	}

	// Fetch the campaign body from the DB.
	tplID := strings.TrimSpace(re.Request.FormValue("template_id"))
	camp, err := a.core.GetCampaignForPreview(recordID, tplID)
	if err != nil {
		return err
	}

	camp.ArchiveMeta = json.RawMessage([]byte(re.Request.FormValue("archive_meta")))

	// "Compile" the campaign template with appropriate data.
	res, err := a.compileArchiveCampaigns([]models.Campaign{camp}, true)
	if err != nil {
		return renderTpl(re, http.StatusInternalServerError, tplMessage,
			makeMsgTpl(a.i18n.T("public.errorTitle"), "", a.i18n.Ts("public.errorFetchingCampaign")))
	}

	// Render the campaign body.
	out := res[0].Campaign
	msg, err := a.manager.NewCampaignMessage(out, res[0].Subscriber)
	if err != nil {
		a.log.Printf("error rendering campaign: %v", err)
		return renderTpl(re, http.StatusInternalServerError, tplMessage,
			makeMsgTpl(a.i18n.T("public.errorTitle"), "", a.i18n.Ts("public.errorFetchingCampaign")))
	}

	return writeBlob(re, http.StatusOK, "text/html; charset=utf-8", msg.Body())
}

// CampaignContent handles campaign content (body) format conversions.
func (a *App) CampaignContent(re *pbcore.RequestEvent) error {
	var camp campContentReq
	if err := bindJSON(re, &camp); err != nil {
		return err
	}

	// Convert formats, eg: markdown to HTML.
	out, err := camp.ConvertContent(camp.From, camp.To)
	if err != nil {
		return apperr.BadRequest(err.Error())
	}

	return okJSON(re, out)
}

func (a *App) validateNonOpenerSource(re *pbcore.RequestEvent, id string, campaign models.Campaign) error {
	if !campaign.SubjectSettings.Valid() {
		return apperr.BadRequest("Choose 1–45% per subject, 1–168 hours and a valid winner selection method.")
	}
	if campaign.SubjectB != "" {
		if campaign.Type != "regular" || campaign.Messenger != "email" || campaign.Batching().Enabled || a.cfg.Privacy.DisableTracking || !a.cfg.Privacy.IndividualTracking {
			return apperr.BadRequest("Subject tests require a regular email with individual tracking and batching turned off.")
		}
		b := strings.TrimSpace(campaign.SubjectB)
		if !strHasLen(b, 1, 5000) || strings.ContainsAny(campaign.SubjectB, "\r\n") || b == strings.TrimSpace(campaign.Subject) {
			return apperr.BadRequest("Enter two different, valid subjects.")
		}
		alt := models.Campaign{Subject: b}
		if err := alt.CompileSubjectTemplate(a.manager.TemplateFuncs(&alt)); err != nil {
			return apperr.BadRequest(err.Error())
		}
	}
	delivery := campaign.DeliveryRules
	if delivery.Gap < 0 || delivery.Gap > 168 || (delivery.Gap > 0 && (campaign.Type != "regular" || campaign.Messenger != "email")) {
		return apperr.BadRequest("Choose a frequency limit of up to 168 hours for regular email.")
	}
	if len(delivery.Stop) > 500 {
		return apperr.BadRequest("Choose a shorter completion tag.")
	}
	if delivery.Mode != "" && delivery.Mode != "opened_no_click" {
		return apperr.BadRequest("Unknown follow-up audience.")
	}
	if len(delivery.Prior) > 0 && (campaign.NonOpenerSource != delivery.Prior[0] || campaign.Engagement != delivery.Mode || len(campaign.ActivityRules.Extra) > 0 || campaign.ActivityRules.Days != 0) {
		return apperr.BadRequest("The audience of a generated follow-up cannot be replaced.")
	}
	if campaign.ResendDays == 0 && len(delivery.Steps) > 0 {
		return apperr.BadRequest("Enable the first follow-up before adding another.")
	}
	if campaign.ResendDays != 0 {
		if campaign.Type != "regular" || campaign.Messenger != "email" || (campaign.NonOpenerSource != "" && len(delivery.Prior) == 0) || len(delivery.Prior)+len(delivery.Steps) >= 3 {
			return apperr.BadRequest("Choose an original email and up to three follow-ups.")
		}
		if a.cfg.Privacy.DisableTracking || !a.cfg.Privacy.IndividualTracking {
			return apperr.BadRequest("Automatic follow-ups require individual tracking.")
		}
		for _, step := range append([]models.FollowUpStep{{Days: campaign.ResendDays, Subject: campaign.ResendSubject}}, delivery.Steps...) {
			if step.Days < 1 || step.Days > 30 || step.Days*24 < delivery.Gap {
				return apperr.BadRequest("Each delay must be 1–30 days and at least as long as the frequency limit.")
			}
			if !strHasLen(strings.TrimSpace(step.Subject), 1, 5000) || strings.ContainsAny(step.Subject, "\r\n") {
				return apperr.BadRequest("Enter a valid subject for every follow-up.")
			}
			follow := models.Campaign{Subject: step.Subject}
			if err := follow.CompileSubjectTemplate(a.manager.TemplateFuncs(&follow)); err != nil {
				return apperr.BadRequest(err.Error())
			}
		}
	}
	rules := campaign.ActivityRules
	if campaign.NonOpenerSource == "" && (len(rules.Extra) > 0 || rules.Days != 0 || campaign.Engagement != "") {
		return apperr.BadRequest("Select the first campaign before adding activity filters.")
	}
	if campaign.NonOpenerSource == "" {
		return nil
	}
	conditions := append([]models.ActivityCondition{{Source: campaign.NonOpenerSource, Activity: campaign.Engagement, Days: rules.Days}}, rules.Extra...)
	for _, rule := range conditions {
		if rule.Source == "" || rule.Days < 0 || rule.Days > 365 {
			return apperr.BadRequest("Choose a campaign and a valid time range of up to 365 days.")
		}
		if err := a.validateActivityCondition(re, id, campaign, rule); err != nil {
			return err
		}
	}
	return nil
}

func (a *App) validateActivityCondition(re *pbcore.RequestEvent, id string, campaign models.Campaign, rule models.ActivityCondition) error {
	source := rule.Source
	switch rule.Activity {
	case "", "opened", "clicked", "not_clicked", "opened_no_click", "sent":
	default:
		return apperr.BadRequest("Unknown campaign activity filter.")
	}
	if rule.Activity != "sent" && (a.cfg.Privacy.DisableTracking || !a.cfg.Privacy.IndividualTracking) {
		return apperr.BadRequest("Individual email tracking is required for this activity filter.")
	}
	if id == source || campaign.Type != models.CampaignTypeRegular || campaign.Messenger != "email" {
		return apperr.BadRequest("Choose a different completed email campaign.")
	}
	if err := a.checkCampaignPerm(auth.PermTypeGet, source, re); err != nil {
		return err
	}
	available, err := a.core.HasNonOpenerSource(source)
	if err != nil {
		return err
	}
	if !available {
		return apperr.BadRequest("Choose a completed email campaign with retained send history.")
	}
	return nil
}

func (a *App) checkFollowUpDelivery(re *pbcore.RequestEvent, id string) error {
	campaign, err := a.core.GetCampaign(id, "", "")
	if err != nil {
		return err
	}
	return a.validateNonOpenerSource(re, id, campaign)
}

// Resolve tag-only drafts to a fixed set of authorized lists. This keeps
// consent, unsubscribe, send permissions and delivery rechecks list-based.
// Never expand an explicit selection after filtering inaccessible IDs.
func (a *App) campaignAudienceLists(user auth.User, o *campReq) ([]string, error) {
	const access = auth.PermTypeGet | auth.PermTypeManage
	o.IncludeTags = core.NormalizeCampaignTags(o.IncludeTags)
	o.ExcludeTags = core.NormalizeCampaignTags(o.ExcludeTags)
	if len(o.ListRecordIDs) != 0 || len(o.ListIDs) != 0 || len(o.IncludeTags) == 0 ||
		(o.Type != "" && o.Type != models.CampaignTypeRegular) {
		return user.FilterListsByPerm(access, o.ListRecordIDs), nil
	}
	all, permitted := user.GetPermittedLists(access)
	ids, err := a.core.ResolveListIDs(nil, permitted)
	if err != nil {
		return nil, err
	}
	lists, err := a.core.GetListsMinimal("", models.ListStatusActive, all, ids)
	if err != nil {
		return nil, err
	}
	if len(lists) == 0 {
		return nil, apperr.BadRequest("Tag targeting requires access to an active list.")
	}
	refs := make([]string, len(lists))
	for i, list := range lists {
		refs[i] = list.RecordID
	}
	return refs, nil
}

// CreateCampaign always creates a draft.
func (a *App) CreateCampaign(re *pbcore.RequestEvent) error {
	var o campReq
	if err := bindCampaignReq(re, &o); err != nil {
		return err
	}
	a.log.Printf("create campaign: received name=%q type=%q content_type=%q list_ids=%v media_ids=%v media_record_ids=%v messenger=%q archive=%v template_id_valid=%v archive_template_id_valid=%v",
		o.Name, o.Type, o.ContentType, o.ListIDs, o.MediaIDs, o.MediaRecordIDs, o.Messenger, o.Archive, o.TemplateID.Valid, o.ArchiveTemplateID.Valid)

	// Filter lists against the current user's permitted lists.
	user := auth.GetUserRE(re)
	filteredListRecordIDs, err := a.campaignAudienceLists(user, &o)
	if err != nil {
		return err
	}
	resolvedListIDs, err := a.core.ResolveListIDs(nil, filteredListRecordIDs)
	if err != nil {
		return apperr.BadRequest(a.i18n.Ts("globals.messages.errorInvalidIDs", "error", err.Error()))
	}
	o.ListIDs = resolvedListIDs
	a.log.Printf("create campaign: filtered lists username=%q role_id=%d permitted_list_ids=%v", user.Username, user.UserRoleID, o.ListIDs)

	mediaRecordIDs, err := a.core.ResolveMediaRecordIDs(o.MediaIDs, o.MediaRecordIDs)
	if err != nil {
		return apperr.BadRequest(a.i18n.Ts("globals.messages.errorInvalidIDs", "error", err.Error()))
	}

	// If the campaign's 'opt-in', prepare a default message.
	switch o.Type {
	case models.CampaignTypeOptin:
		op, err := a.makeOptinCampaignMessage(o)
		if err != nil {
			return err
		}
		o = op
	case "":
		o.Type = models.CampaignTypeRegular
	}

	if o.Messenger == "" {
		o.Messenger = "email"
	}

	// Validate.
	if c, err := a.validateCampaignFields(o); err != nil {
		a.log.Printf("create campaign: validation failed name=%q error=%v", o.Name, err)
		return apperr.BadRequest(err.Error())
	} else {
		o = c
	}
	a.log.Printf("create campaign: validated name=%q type=%q content_type=%q archive=%v altbody_valid=%v archive_slug_valid=%v send_at_valid=%v",
		o.Name, o.Type, o.ContentType, o.Archive, o.AltBody.Valid, o.ArchiveSlug.Valid, o.SendAt.Valid)

	if o.ArchiveTemplateID.Valid && strings.TrimSpace(o.ArchiveTemplateID.String) != "" {
		o.ArchiveTemplateID = o.TemplateID
	}

	if len(o.DeliveryRules.Prior) > 0 {
		return apperr.BadRequest("Only the sender can assign a sequence history.")
	}
	if err := a.validateNonOpenerSource(re, "", o.Campaign); err != nil {
		return err
	}
	o.Status = models.CampaignStatusDraft
	out, err := a.core.CreateCampaign(o.Campaign, o.ListIDs, mediaRecordIDs)
	if err != nil {
		a.log.Printf("create campaign: core create failed name=%q error=%v", o.Name, err)
		return err
	}
	a.log.Printf("create campaign: success name=%q campaign_record_id=%q uuid=%q", out.Name, out.RecordID, out.UUID)

	return okJSON(re, out)
}

// UpdateCampaign handles campaign modification.
// Campaigns that are done cannot be modified.
func (a *App) UpdateCampaign(re *pbcore.RequestEvent) error {
	// Get the campaign ID.
	recordID, err := a.resolveCampaignRouteID(re)
	if err != nil {
		return err
	}

	// Check if the user has access to the campaign.
	if err := a.checkCampaignPerm(auth.PermTypeManage, recordID, re); err != nil {
		return err
	}

	// Retrieve the campaign from the DB.
	cm, err := a.core.GetCampaign(recordID, "", "")
	if err != nil {
		return err
	}
	user := auth.GetUserRE(re)

	if cm.Status == models.CampaignStatusScheduled {
		if err := a.checkCampaignSend(user, recordID); err != nil {
			return err
		}
	}
	if !canEditCampaign(cm.Status) {
		return apperr.BadRequest(a.i18n.T("campaigns.cantUpdate"))
	}

	// Clear attribs to avoid merging old and new values as json.Unmarshal in JSON.scan() merges maps,
	// merging values already in the DB and incoming values. If this is nil, then DB values remain
	// unchanged.
	cm.Attribs = nil

	// Read the incoming params into the existing campaign fields from the DB.
	// This allows updating of values that have been sent whereas fields
	// that are not in the request retain the old values.
	o := campReq{Campaign: cm}
	o.DeliveryRules.Prior = slices.Clone(cm.DeliveryRules.Prior)
	o.DeliveryRules.Steps = slices.Clone(cm.DeliveryRules.Steps)
	if err := bindCampaignReq(re, &o); err != nil {
		return err
	}
	if cm.SubjectTest != nil || (cm.Status != models.CampaignStatusDraft && (cm.SubjectB != o.SubjectB || cm.SubjectSettings.Defaults() != o.SubjectSettings.Defaults())) {
		return apperr.BadRequest("Subject tests can only be edited before delivery begins in a draft.")
	}
	if !slices.Equal(cm.DeliveryRules.Prior, o.DeliveryRules.Prior) {
		return apperr.BadRequest("The sequence history cannot be changed.")
	}
	if cm.Status != models.CampaignStatusDraft && (cm.ResendDays != o.ResendDays || cm.ResendSubject != o.ResendSubject || cm.DeliveryRules.Gap != o.DeliveryRules.Gap || cm.DeliveryRules.Mode != o.DeliveryRules.Mode || cm.DeliveryRules.Stop != o.DeliveryRules.Stop || !slices.Equal(cm.DeliveryRules.Steps, o.DeliveryRules.Steps)) {
		if err := a.checkCampaignSend(user, recordID); err != nil {
			return err
		}
	}
	if cm.Status != models.CampaignStatusDraft && (cm.NonOpenerSource != o.NonOpenerSource || cm.Engagement != o.Engagement || cm.ActivityRules.Any != o.ActivityRules.Any || cm.ActivityRules.Days != o.ActivityRules.Days || !slices.Equal(cm.ActivityRules.Extra, o.ActivityRules.Extra)) {
		return apperr.BadRequest("Only drafts can change the source campaign.")
	}
	if err := a.validateNonOpenerSource(re, recordID, o.Campaign); err != nil {
		return err
	}
	a.log.Printf("update campaign: received record_id=%q name=%q status=%q content_type=%q list_ids=%v media_ids=%v media_record_ids=%v archive=%v",
		recordID, o.Name, cm.Status, o.ContentType, o.ListIDs, o.MediaIDs, o.MediaRecordIDs, o.Archive)

	filteredListRecordIDs, err := a.campaignAudienceLists(user, &o)
	if err != nil {
		return err
	}
	o.ListIDs, err = a.core.ResolveListIDs(nil, filteredListRecordIDs)
	if err != nil {
		return apperr.BadRequest(a.i18n.Ts("globals.messages.errorInvalidIDs", "error", err.Error()))
	}

	mediaRecordIDs, err := a.core.ResolveMediaRecordIDs(o.MediaIDs, o.MediaRecordIDs)
	if err != nil {
		return apperr.BadRequest(a.i18n.Ts("globals.messages.errorInvalidIDs", "error", err.Error()))
	}

	if c, err := a.validateCampaignFields(o); err != nil {
		return apperr.BadRequest(err.Error())
	} else {
		o = c
	}

	o.Status = cm.Status // The status endpoint exclusively owns transitions.
	out, err := a.core.UpdateCampaign(recordID, o.Campaign, o.ListIDs, mediaRecordIDs)
	if err != nil {
		return err
	}

	return okJSON(re, out)
}

// UpdateCampaignStatus handles campaign status modification.
func (a *App) UpdateCampaignStatus(re *pbcore.RequestEvent) error {
	// Get the campaign ID.
	recordID, err := a.resolveCampaignRouteID(re)
	if err != nil {
		return err
	}

	// Check if the user has access to the campaign.
	if err := a.checkCampaignPerm(auth.PermTypeManage, recordID, re); err != nil {
		return err
	}

	req := struct {
		Status string `json:"status"`
		Winner string `json:"winner"`
	}{}
	if err := bindJSON(re, &req); err != nil {
		return err
	}

	if startsDelivery(req.Status) {
		if err := a.checkCampaignSend(auth.GetUserRE(re), recordID); err != nil {
			return err
		}
		if err := a.checkFollowUpDelivery(re, recordID); err != nil {
			return err
		}
	}
	if req.Winner != "" {
		if req.Status != models.CampaignStatusRunning {
			return apperr.BadRequest("Winner selection requires a delivery request.")
		}
		out, err := a.core.ChooseSubjectWinner(recordID, req.Winner)
		if err != nil {
			return err
		}
		return okJSON(re, out)
	}
	// Update the campaign status in the DB.
	a.log.Printf("change campaign status: request record_id=%q target_status=%q", recordID, req.Status)
	out, err := a.core.UpdateCampaignStatus(recordID, req.Status)
	if err != nil {
		a.log.Printf("change campaign status: failed record_id=%q target_status=%q error=%v", recordID, req.Status, err)
		return err
	}
	a.log.Printf("change campaign status: success record_id=%q new_status=%q", recordID, out.Status)

	// If the campaign is being stopped, send the signal to the manager to stop it in flight.
	if req.Status == models.CampaignStatusPaused || req.Status == models.CampaignStatusCancelled {
		a.log.Printf("change campaign status: stop signal record_id=%q rowid=%d target_status=%q", recordID, out.ID, req.Status)
		a.manager.StopCampaign(out.ID)
	}

	return okJSON(re, out)
}

// ResolveCampaignLedgerInflight handles admin cleanup of `campaign_send_ledger` rows that
// got stuck in status='inflight'. Requires campaigns:manage permission.
//
// Body: {"action":"mark_sent"} or {"action":"reset_pending"}
//   - mark_sent:     flip inflight → sent (counter reconciled from ledger).
//   - reset_pending: flip inflight → pending (pair with a resume to retry the sends).
//
// Rejects while the campaign is scheduled or running since the manager pipe owns the
// ledger lifecycle in those states.
func (a *App) ResolveCampaignLedgerInflight(re *pbcore.RequestEvent) error {
	recordID, err := a.resolveCampaignRouteID(re)
	if err != nil {
		return err
	}

	if err := a.checkCampaignPerm(auth.PermTypeManage, recordID, re); err != nil {
		return err
	}

	req := struct {
		Action string `json:"action"`
	}{}
	if err := bindJSON(re, &req); err != nil {
		return err
	}
	req.Action = strings.TrimSpace(req.Action)

	a.log.Printf("resolve campaign ledger inflight: request record_id=%q action=%q", recordID, req.Action)
	out, err := a.core.ResolveCampaignLedgerInflight(recordID, req.Action)
	if err != nil {
		a.log.Printf("resolve campaign ledger inflight: failed record_id=%q action=%q error=%v", recordID, req.Action, err)
		return err
	}
	a.log.Printf("resolve campaign ledger inflight: success record_id=%q action=%q affected=%d to_send=%d sent=%d",
		recordID, out.Action, out.Affected, out.ToSend, out.Sent)

	return okJSON(re, out)
}

// GetCampaignRecover previews how many currently eligible recipients are missing
// from the send ledger before recovering a paused or finished campaign.
func (a *App) GetCampaignRecover(re *pbcore.RequestEvent) error {
	recordID, err := a.resolveCampaignRouteID(re)
	if err != nil {
		return err
	}

	if err := a.checkCampaignPerm(auth.PermTypeManage, recordID, re); err != nil {
		return err
	}

	out, err := a.core.PreviewCampaignRecover(recordID)
	if err != nil {
		return err
	}
	return okJSON(re, out)
}

// RecoverCampaign fills missing campaign_send_ledger rows and starts the campaign.
func (a *App) RecoverCampaign(re *pbcore.RequestEvent) error {
	recordID, err := a.resolveCampaignRouteID(re)
	if err != nil {
		return err
	}

	if err := a.checkCampaignSend(auth.GetUserRE(re), recordID); err != nil {
		return err
	}

	if err := a.checkFollowUpDelivery(re, recordID); err != nil {
		return err
	}
	a.log.Printf("recover campaign: request record_id=%q", recordID)
	out, err := a.core.RecoverCampaign(recordID)
	if err != nil {
		a.log.Printf("recover campaign: failed record_id=%q error=%v", recordID, err)
		return err
	}
	a.log.Printf("recover campaign: success record_id=%q inserted=%d reset_inflight=%d missing=%d status=%q",
		recordID, out.Inserted, out.ResetInflight, out.Missing, out.Status)

	return okJSON(re, out)
}

// UpdateCampaignArchive handles campaign status modification.
func (a *App) UpdateCampaignArchive(re *pbcore.RequestEvent) error {
	recordID, err := a.resolveCampaignRouteID(re)
	if err != nil {
		return err
	}

	// Check if the user has access to the campaign.
	if err := a.checkCampaignPerm(auth.PermTypeManage, recordID, re); err != nil {
		return err
	}

	req := struct {
		Archive     bool        `json:"archive"`
		TemplateID  string      `json:"archive_template_id"`
		Meta        models.JSON `json:"archive_meta"`
		ArchiveSlug string      `json:"archive_slug"`
	}{}
	if err := bindJSON(re, &req); err != nil {
		return err
	}

	if req.ArchiveSlug != "" {
		// Format the slug to be alpha-numeric-dash.
		s := strings.ToLower(req.ArchiveSlug)
		s = strings.TrimSpace(reSlug.ReplaceAllString(s, " "))
		s = regexpSpaces.ReplaceAllString(s, "-")
		req.ArchiveSlug = s
	}

	if err := a.core.UpdateCampaignArchive(recordID, req.Archive, req.TemplateID, req.Meta, req.ArchiveSlug); err != nil {
		return err
	}

	return okJSON(re, req)
}

// DeleteCampaign handles campaign deletion.
// Only scheduled campaigns that have not started yet can be deleted.
func (a *App) DeleteCampaign(re *pbcore.RequestEvent) error {
	// Get the campaign ID.
	recordID, err := a.resolveCampaignRouteID(re)
	if err != nil {
		return err
	}

	// Check if the user has access to the campaign.
	if err := a.checkCampaignPerm(auth.PermTypeManage, recordID, re); err != nil {
		return err
	}

	// Delete the campaign from the DB.
	if err := a.core.DeleteCampaign(recordID); err != nil {
		return err
	}

	return okJSON(re, true)
}

// DeleteCampaigns deletes multiple campaigns by IDs or by query.
func (a *App) DeleteCampaigns(re *pbcore.RequestEvent) error {
	// Get the authenticated user.
	user := auth.GetUserRE(re)

	var (
		hasAllPerm     = user.HasPerm(auth.PermCampaignsManageAll)
		permittedLists []int
		err            error
	)

	if !hasAllPerm {
		// Either the user has campaigns:manage_all permissions and can manage all campaigns,
		// or the campaigns are filtered by the lists the user has get|manage access to.
		permittedRecordIDs := []string{}
		hasAllPerm, permittedRecordIDs = user.GetPermittedLists(auth.PermTypeGet | auth.PermTypeManage)
		permittedLists, err = a.core.ResolveListIDs(nil, permittedRecordIDs)
		if err != nil {
			return apperr.BadRequest(a.i18n.Ts("globals.messages.errorInvalidIDs", "error", err.Error()))
		}
	}

	var (
		recordIDs []string
		query     string
		all       bool
	)

	// Check for IDs in query params.
	if len(re.Request.URL.Query()["record_id"]) > 0 {
		recordIDs = getQueryStrings("record_id", re.Request.URL.Query())
	} else {
		// Check for query param.
		query = strings.TrimSpace(re.Request.FormValue("query"))
		all = re.Request.FormValue("all") == "true"
	}

	// Validate that either IDs or query is provided.
	if len(recordIDs) == 0 && (query == "" && !all) {
		return apperr.BadRequest(a.i18n.Ts("globals.messages.errorInvalidIDs", "error", "record_id or query required"))
	}

	// Delete the campaigns from the DB.
	if err := a.core.DeleteCampaigns(recordIDs, query, hasAllPerm, permittedLists); err != nil {
		return err
	}

	return okJSON(re, true)
}

// GetRunningCampaignStats returns stats of a given set of campaign IDs.
func (a *App) GetRunningCampaignStats(re *pbcore.RequestEvent) error {
	// Get the running campaign stats from the DB.
	out, err := a.core.GetRunningCampaignStats()
	if err != nil {
		return err
	}

	if len(out) == 0 {
		return okJSON(re, []struct{}{})
	}

	// Compute rate.
	for i, c := range out {
		if c.Started.Valid && c.UpdatedAt.Valid {
			diff := max(int(c.UpdatedAt.Time.Sub(c.Started.Time).Minutes()), 1)

			rate := c.Sent / diff
			if rate > c.Sent || rate > c.ToSend {
				rate = c.Sent
			}

			// Rate since the starting of the campaign.
			out[i].NetRate = rate

			// Realtime running rate over the last minute.
			out[i].Rate = a.manager.GetCampaignStats(c.ID).SendRate
		}
	}

	return okJSON(re, out)
}

// TestCampaign handles the sending of a campaign message to
// arbitrary subscribers for testing.
func (a *App) TestCampaign(re *pbcore.RequestEvent) error {
	// Get the campaign ID.
	recordID, err := a.resolveCampaignRouteID(re)
	if err != nil {
		return err
	}

	// Check if the user has access to the campaign.
	if err := a.checkCampaignSend(auth.GetUserRE(re), recordID); err != nil {
		return err
	}

	// Get and validate fields.
	var req campReq
	if err := bindCampaignReq(re, &req); err != nil {
		return err
	}

	// Test requests from the UI don't post list IDs. Reuse the campaign's
	// saved list associations so regular validation and template rendering
	// continue to work for test sends.
	if len(req.ListIDs) == 0 && len(req.ListRecordIDs) == 0 {
		camp, err := a.core.GetCampaign(recordID, "", "")
		if err != nil {
			return err
		}

		req.ListRecordIDs = campaignListRecordIDs(camp.Lists)
		req.ListIDs, err = a.core.ResolveListIDs(nil, req.ListRecordIDs)
		if err != nil {
			return apperr.BadRequest(a.i18n.Ts("globals.messages.errorInvalidIDs", "error", err.Error()))
		}
	}

	// Validate.
	if c, err := a.validateCampaignFieldsForTest(req); err != nil {
		return apperr.BadRequest(err.Error())
	} else {
		req = c
	}
	if len(req.SubscriberEmails) == 0 {
		return apperr.BadRequest(a.i18n.T("campaigns.noSubsToTest"))
	}

	var subs models.Subscribers
	if models.ChannelFor(req.Messenger).Address == models.AddressSourceChannel {
		// A test send goes to the addresses typed in, which must belong to subscribers.
		for _, raw := range req.SubscriberEmails {
			address := strings.TrimSpace(string(raw))
			sub, ok, findErr := a.core.FindSubscriberByChannelAddress(req.Messenger, address)
			if findErr != nil {
				return findErr
			}
			if ok {
				sub.Addresses = []string{address}
				subs = append(subs, sub)
			}
		}
	} else if models.ChannelFor(req.Messenger).Address == models.AddressSourcePhone {
		digits := make([]string, 0, len(req.SubscriberEmails))
		for _, raw := range req.SubscriberEmails {
			d := phoneutil.NormalizeDigits(string(raw))
			if d != "" {
				digits = append(digits, d)
			}
		}
		subs, err = a.core.GetSubscribersByNormalizedPhones(digits)
	} else {
		for i := range req.SubscriberEmails {
			req.SubscriberEmails[i] = strings.ToLower(strings.TrimSpace(req.SubscriberEmails[i]))
		}
		subs, err = a.core.GetSubscribersByEmail(req.SubscriberEmails)
	}
	if err != nil {
		return err
	}

	// Get the campaign from the DB for previewing.
	tplID := strings.TrimSpace(re.Request.FormValue("template_id"))
	camp, err := a.core.GetCampaignForPreview(recordID, tplID)
	if err != nil {
		return err
	}

	// Override certain values from the DB with incoming values.
	// Prefix the subject for test sends so recipients can easily identify
	// that these are non-production campaign messages.
	testSubject := strings.TrimSpace(req.Subject)
	if !strings.HasPrefix(strings.ToUpper(testSubject), "TEST:") {
		testSubject = "TEST: " + testSubject
	}
	camp.Name = req.Name
	camp.Subject = testSubject
	camp.FromEmail = req.FromEmail
	camp.Body = req.Body
	camp.AltBody = req.AltBody
	camp.Messenger = req.Messenger
	camp.ContentType = req.ContentType
	camp.Headers = req.Headers
	if req.Attribs != nil {
		camp.Attribs = req.Attribs
	}
	camp.TemplateID = req.TemplateID
	mediaRecordIDs, err := a.core.ResolveMediaRecordIDs(req.MediaIDs, req.MediaRecordIDs)
	if err != nil {
		return apperr.BadRequest(a.i18n.Ts("globals.messages.errorInvalidIDs", "error", err.Error()))
	}
	mediaRowIDs, err := a.core.ResolveMediaRowIDs(mediaRecordIDs)
	if err != nil {
		return apperr.BadRequest(a.i18n.Ts("globals.messages.errorInvalidIDs", "error", err.Error()))
	}
	camp.MediaIDs = mediaRowIDs

	if err := camp.CompileTemplate(a.manager.TestCampaignTemplateFuncs(&camp)); err != nil {
		return apperr.Internal(a.i18n.Ts("templates.errorCompiling", "error", err.Error()))
	}
	var images manager.InlineImages
	for _, sub := range subs {
		msg, err := a.manager.NewCampaignMessage(&camp, sub)
		if err != nil {
			return apperr.NotFound(a.i18n.Ts("templates.errorRendering", "error", err.Error()))
		}
		a.manager.EmbedImages(&msg, &images)
		if err := a.manager.PushCampaignMessage(msg); err != nil {
			a.log.Printf("error sending test message: %v", err)
			return apperr.Internal(a.i18n.Ts("campaigns.errorSendTest", "error", err.Error()))
		}
	}

	return okJSON(re, true)
}

// GetCampaignViewAnalytics retrieves view counts for a campaign.
func (a *App) GetCampaignViewAnalytics(re *pbcore.RequestEvent) error {
	rawIDs := getQueryStrings("id", re.Request.URL.Query())
	legacyIDs := make([]int, 0, len(rawIDs))
	recordIDs := make([]string, 0, len(rawIDs))
	for _, rawID := range rawIDs {
		rawID = strings.TrimSpace(rawID)
		if rawID == "" {
			continue
		}

		// Prefer record ids. Numeric values are treated as deprecated rowids.
		if id, err := strconv.Atoi(rawID); err == nil && strconv.Itoa(id) == rawID {
			legacyIDs = append(legacyIDs, id)
			continue
		}

		recordIDs = append(recordIDs, rawID)
	}

	if len(legacyIDs) > 0 {
		resolved, err := a.core.ResolveCampaignRecordIDs(legacyIDs)
		if err != nil {
			return apperr.BadRequest(a.i18n.Ts("globals.messages.errorInvalidIDs", "error", err.Error()))
		}
		recordIDs = append(recordIDs, resolved...)
	}

	if len(recordIDs) == 0 {
		return apperr.BadRequest(a.i18n.Ts("globals.messages.missingFields", "name", "`id`"))
	}

	var (
		typ  = pathParam(re, "type")
		from = re.Request.URL.Query().Get("from")
		to   = re.Request.URL.Query().Get("to")
		tz   = re.Request.URL.Query().Get("tz")
	)
	if typ == "" {
		path := strings.Trim(re.Request.URL.Path, "/")
		parts := strings.Split(path, "/")
		if len(parts) > 0 {
			typ = parts[len(parts)-1]
		}
	}
	if !strHasLen(from, 10, 30) || !strHasLen(to, 10, 30) {
		return apperr.BadRequest(a.i18n.T("analytics.invalidDates"))
	}

	// Campaign link stats.
	if typ == "links" {
		out, err := a.core.GetCampaignAnalyticsLinks(recordIDs, typ, from, to, tz)
		if err != nil {
			return err
		}

		return okJSON(re, out)
	}

	// Get the analytics numbers from the DB for the campaigns.
	out, err := a.core.GetCampaignAnalyticsCounts(recordIDs, typ, from, to, tz)
	if err != nil {
		return err
	}

	return okJSON(re, out)
}

// The answer is cached per messenger for a short time: transactional sends
// call this per message, and decoding the full settings each time is wasted.
func (a *App) defaultCampaignFromEmail(messenger string) string {
	a.fromEmails.mu.Lock()
	if e, ok := a.fromEmails.byMessenger[messenger]; ok && time.Now().Before(e.expires) {
		a.fromEmails.mu.Unlock()
		return e.email
	}
	a.fromEmails.mu.Unlock()

	email, cacheable := a.resolveDefaultFromEmail(messenger)
	if cacheable {
		a.fromEmails.mu.Lock()
		if a.fromEmails.byMessenger == nil {
			a.fromEmails.byMessenger = map[string]fromEmailEntry{}
		}
		a.fromEmails.byMessenger[messenger] = fromEmailEntry{email: email, expires: time.Now().Add(fromEmailCacheTTL)}
		a.fromEmails.mu.Unlock()
	}
	return email
}

const fromEmailCacheTTL = 30 * time.Second

type fromEmailCache struct {
	mu          sync.Mutex
	byMessenger map[string]fromEmailEntry
}

type fromEmailEntry struct {
	email   string
	expires time.Time
}

func (a *App) resolveDefaultFromEmail(messenger string) (string, bool) {
	settings, err := a.core.GetSettings()
	if err != nil {
		return a.cfg.FromEmail, false
	}
	return pickDefaultFromEmail(settings, messenger, a.cfg.FromEmail), true
}

func pickDefaultFromEmail(settings models.Settings, messenger, fallback string) string {

	enabled := make([]models.SMTPSettings, 0, len(settings.SMTP))
	for _, item := range settings.SMTP {
		if item.Enabled {
			enabled = append(enabled, item)
		}
	}

	if messenger != "" && messenger != emailMsgr {
		for _, item := range enabled {
			if item.Name == messenger && item.DefaultFromEmail != "" {
				return item.DefaultFromEmail
			}
		}
	}

	if (messenger == "" || messenger == emailMsgr) && len(enabled) == 1 && enabled[0].DefaultFromEmail != "" {
		return enabled[0].DefaultFromEmail
	}

	return fallback
}

// validateCampaignFields validates incoming campaign field values.
func (a *App) validateCampaignFields(c campReq) (campReq, error) {
	if models.ChannelFor(c.Messenger).TextPipeline {
		// SMS reuses from_email as an optional sender phone override.
		// Accept any non-empty trimmed value (leave real E.164 formatting
		// to the user / provider). Blank means fall back to the provider
		// default configured on the messaging settings.
		c.FromEmail = strings.TrimSpace(c.FromEmail)
	} else if strings.Contains(c.FromEmail, "{{") {
		c.FromEmail = strings.TrimSpace(c.FromEmail)
	} else if c.FromEmail == "" {
		c.FromEmail = a.defaultCampaignFromEmail(c.Messenger)
	} else {
		sanitized, err := a.sanitizeFromAddress(c.FromEmail)
		if err != nil {
			return c, err
		}
		c.FromEmail = sanitized
	}

	if !strHasLen(c.Name, 1, stdInputMaxLen) {
		return c, errors.New(a.i18n.T("campaigns.fieldInvalidName"))
	}

	// SMS campaigns don't use a subject line; clear it and skip the length check.
	if models.ChannelFor(c.Messenger).TextPipeline {
		c.Subject = ""
	} else if !strHasLen(c.Subject, 1, 5000) {
		// Larger char limit for subject as it can contain {{ go templating }} logic.
		return c, errors.New(a.i18n.T("campaigns.fieldInvalidSubject"))
	}

	// If no content-type is specified, default to richtext.
	if c.ContentType != models.CampaignContentTypeRichtext &&
		c.ContentType != models.CampaignContentTypeHTML &&
		c.ContentType != models.CampaignContentTypePlain &&
		c.ContentType != models.CampaignContentTypeVisual &&
		c.ContentType != models.CampaignContentTypeGrapes &&
		c.ContentType != models.CampaignContentTypeMarkdown {
		c.ContentType = models.CampaignContentTypeRichtext
	}

	if c.ContentType != models.CampaignContentTypeVisual && c.ContentType != models.CampaignContentTypeGrapes {
		c.BodySource.Valid = false
	}

	// If there's a "send_at" date, it should be in the future.
	if c.SendAt.Valid {
		if c.SendAt.Time.Before(time.Now()) {
			return c, errors.New(a.i18n.T("campaigns.fieldInvalidSendAt"))
		}
	}

	if len(c.ListIDs) == 0 {
		return c, errors.New(a.i18n.T("campaigns.fieldInvalidListIDs"))
	}

	if !a.manager.HasMessenger(c.Messenger) {
		// If it's a specific SMTP, but it's no longer available (removed/disabled), fall back to general email messenger.
		if strings.HasPrefix(c.Messenger, "email-") {
			c.Messenger = "email"
		} else {
			return c, errors.New(a.i18n.Ts("campaigns.fieldInvalidMessenger", "name", c.Messenger))
		}
	}

	camp := models.Campaign{Body: c.Body, TemplateBody: tplTag}
	if err := c.CompileTemplate(a.manager.TemplateFuncs(&camp)); err != nil {
		return c, errors.New(a.i18n.Ts("campaigns.fieldInvalidBody", "error", err.Error()))
	}

	if len(c.Headers) == 0 {
		c.Headers = make([]map[string]string, 0)
	}

	// Validate and initialize attribs.
	if c.Attribs != nil {
		if _, err := json.Marshal(c.Attribs); err != nil {
			return c, errors.New(a.i18n.T("subscribers.invalidJSON"))
		}
	}

	batching := c.Batching.toModel()
	if batching.Enabled && c.SubjectB != "" {
		return c, errors.New("Turn off batching to test subjects.")
	}
	if batching.Enabled {
		if batching.BatchSize < 1 {
			return c, errors.New("batch size must be greater than 0")
		}
		if batching.RepeatValue < 1 {
			return c, errors.New("batch repeat value must be greater than 0")
		}
		if batching.RepeatUnit != "quarter_hours" && batching.RepeatUnit != "hours" && batching.RepeatUnit != "days" {
			return c, errors.New("batch repeat unit must be 15 mins, hours, or days")
		}
	}

	c.Attribs = models.MergeCampaignBatching(c.Attribs, batching)

	if len(c.ArchiveMeta) == 0 {
		c.ArchiveMeta = json.RawMessage("{}")
	}

	if c.ArchiveSlug.String != "" {
		// Format the slug to be alpha-numeric-dash.
		s := strings.ToLower(c.ArchiveSlug.String)
		s = strings.TrimSpace(reSlug.ReplaceAllString(s, " "))
		s = regexpSpaces.ReplaceAllString(s, "-")

		c.ArchiveSlug = null.NewString(s, true)
	} else {
		// If there's no slug set, set it to NULL in the DB.
		c.ArchiveSlug.Valid = false
	}

	return c, nil
}

func (a *App) validateCampaignFieldsForTest(c campReq) (campReq, error) {
	if models.ChannelFor(c.Messenger).TextPipeline {
		c.FromEmail = strings.TrimSpace(c.FromEmail)
	} else if strings.Contains(c.FromEmail, "{{") {
		c.FromEmail = strings.TrimSpace(c.FromEmail)
	} else if c.FromEmail == "" {
		c.FromEmail = a.defaultCampaignFromEmail(c.Messenger)
	} else {
		sanitized, err := a.sanitizeFromAddress(c.FromEmail)
		if err != nil {
			return c, err
		}
		c.FromEmail = sanitized
	}

	if !strHasLen(c.Name, 1, stdInputMaxLen) {
		return c, errors.New(a.i18n.T("campaigns.fieldInvalidName"))
	}

	if models.ChannelFor(c.Messenger).TextPipeline {
		c.Subject = ""
	} else if !strHasLen(c.Subject, 1, 5000) {
		return c, errors.New(a.i18n.T("campaigns.fieldInvalidSubject"))
	}

	if c.ContentType != models.CampaignContentTypeRichtext &&
		c.ContentType != models.CampaignContentTypeHTML &&
		c.ContentType != models.CampaignContentTypePlain &&
		c.ContentType != models.CampaignContentTypeVisual &&
		c.ContentType != models.CampaignContentTypeGrapes &&
		c.ContentType != models.CampaignContentTypeMarkdown {
		c.ContentType = models.CampaignContentTypeRichtext
	}

	if c.ContentType != models.CampaignContentTypeVisual && c.ContentType != models.CampaignContentTypeGrapes {
		c.BodySource.Valid = false
	}

	if !a.manager.HasMessenger(c.Messenger) {
		if strings.HasPrefix(c.Messenger, "email-") {
			c.Messenger = "email"
		} else {
			return c, errors.New(a.i18n.Ts("campaigns.fieldInvalidMessenger", "name", c.Messenger))
		}
	}

	camp := models.Campaign{Body: c.Body, TemplateBody: tplTag}
	if err := c.CompileTemplate(a.manager.TemplateFuncs(&camp)); err != nil {
		return c, errors.New(a.i18n.Ts("campaigns.fieldInvalidBody", "error", err.Error()))
	}

	if len(c.Headers) == 0 {
		c.Headers = make([]map[string]string, 0)
	}

	if c.Attribs != nil {
		if _, err := json.Marshal(c.Attribs); err != nil {
			return c, errors.New(a.i18n.T("subscribers.invalidJSON"))
		}
	}

	c.Attribs = models.MergeCampaignBatching(c.Attribs, c.Batching.toModel())

	if len(c.ArchiveMeta) == 0 {
		c.ArchiveMeta = json.RawMessage("{}")
	}

	return c, nil
}

// makeOptinCampaignMessage makes a default opt-in campaign message body.
func (a *App) makeOptinCampaignMessage(o campReq) (campReq, error) {
	if len(o.ListIDs) == 0 {
		return o, apperr.BadRequest(a.i18n.T("campaigns.fieldInvalidListIDs"))
	}

	// Fetch double opt-in lists from the given list IDs from the DB.
	lists, err := a.core.GetListsByOptin(o.ListIDs, models.ListOptinDouble)
	if err != nil {
		return o, err
	}

	// There are no double opt-in lists.
	if len(lists) == 0 {
		return o, apperr.BadRequest(a.i18n.T("campaigns.noOptinLists"))
	}

	// Construct the opt-in URL with list IDs.
	listIDs := url.Values{}
	for _, l := range lists {
		listIDs.Add("l", l.UUID)
	}
	// optinURLFunc := template.URL("{{ OptinURL }}?" + listIDs.Encode())
	optinURLAttr := template.HTMLAttr(fmt.Sprintf(`href="{{ OptinURL }}%s"`, listIDs.Encode()))

	// Prepare sample opt-in message for the campaign.
	var b bytes.Buffer

	if err := notifs.Tpls.ExecuteTemplate(&b, "optin-campaign", struct {
		Lists        []models.List
		OptinURLAttr template.HTMLAttr
	}{lists, optinURLAttr}); err != nil {
		a.log.Printf("error compiling 'optin-campaign' template: %v", err)
		return o, apperr.BadRequest(a.i18n.Ts("templates.errorCompiling", "error", err.Error()))
	}

	o.Body = b.String()
	return o, nil
}

// checkCampaignPerm checks if the user has get or manage access to the given campaign.
// Either the user has blanket get_all/manage_all permissions, or the campaign
// belongs to lists that the user has access to.
func (a *App) checkCampaignPerm(types auth.PermType, recordID string, re *pbcore.RequestEvent) error {
	// Get the authenticated user.
	user := auth.GetUserRE(re)

	perm := auth.PermCampaignsGet
	if types&auth.PermTypeGet != 0 {
		// It's a get request and there's a blanket get all permission.
		if user.HasPerm(auth.PermCampaignsGetAll) {
			return nil
		}
	} else {
		// It's a manage request and there's a blanket manage_all permission.
		if user.HasPerm(auth.PermCampaignsManageAll) {
			return nil
		}

		perm = auth.PermCampaignsManage
	}

	// There are no *_all campaign permissions. Instead, check if the user access
	// blanket get_all/manage_all list permissions. If yes, then the user can access
	// all campaigns. If there are no *_all permissions, then ensure that the
	// campaign belongs to the lists that the user has access to.
	if hasAllPerm, permittedListRecordIDs := user.GetPermittedLists(auth.PermTypeGet | auth.PermTypeManage); !hasAllPerm {
		permittedListIDs, err := a.core.ResolveListIDs(nil, permittedListRecordIDs)
		if err != nil {
			return apperr.BadRequest(a.i18n.Ts("globals.messages.errorInvalidIDs", "error", err.Error()))
		}
		if ok, err := a.core.CampaignHasLists(recordID, permittedListIDs); err != nil {
			return err
		} else if !ok {
			return apperr.Forbidden(a.i18n.Ts("globals.messages.permissionDenied", "name", perm))
		}
	}

	return nil
}

// canEditCampaign returns true if a campaign is in a status where updating
// its properties is allowed.
func canEditCampaign(status string) bool {
	return status == models.CampaignStatusDraft ||
		status == models.CampaignStatusPaused ||
		status == models.CampaignStatusScheduled
}

func (a *App) EstimateCampaignAudience(re *pbcore.RequestEvent) error {
	var o struct {
		campReq
		Review  *campaignReviewRequest `json:"review"`
		Preview *struct {
			Fatigue bool   `json:"fatigue"`
			Search  string `json:"search"`
			Page    int    `json:"page"`
		} `json:"preview"`
	}
	if err := bindJSON(re, &o); err != nil {
		return err
	}
	if o.RecordID != "" {
		if err := a.checkCampaignPerm(auth.PermTypeManage, o.RecordID, re); err != nil {
			return err
		}
	}
	if len(o.DeliveryRules.Prior) > 0 {
		saved, err := a.core.GetCampaign(o.RecordID, "", "")
		if err != nil {
			return err
		}
		if !slices.Equal(saved.DeliveryRules.Prior, o.DeliveryRules.Prior) {
			return apperr.BadRequest("Invalid sequence history.")
		}
	}
	if err := a.validateNonOpenerSource(re, o.RecordID, o.Campaign); err != nil {
		return err
	}
	user := auth.GetUserRE(re)
	lists, err := a.campaignAudienceLists(user, &o.campReq)
	if err != nil {
		return err
	}
	if preview := o.Preview; preview != nil {
		if !user.HasPerm(auth.PermSubscribersGetAll) && !user.HasPerm(auth.PermSubscribersGet) {
			return apperr.Forbidden("Subscriber access is required to preview recipients.")
		}
		if o.Messenger != "email" && !strings.HasPrefix(o.Messenger, "email-") && o.Messenger != models.CampaignMessengerQuo {
			return apperr.BadRequest("Recipient preview is available for email and SMS.")
		}
		if preview.Page < 1 || preview.Page > 1000000 || len(preview.Search) > 500 {
			return apperr.BadRequest("Invalid recipient search or page.")
		}
		var scope []campaignledger.FatigueScope
		if preview.Fatigue && o.Messenger != models.CampaignMessengerQuo {
			scope = append(scope, fatigueScope(re))
		}
		rows, err := a.core.PreviewCampaignAudience(re.Request.Context(), o.Campaign, lists, preview.Search, preview.Page, scope...)
		if err != nil {
			return err
		}
		more := len(rows) > campaignledger.AudiencePageSize
		if more {
			rows = rows[:campaignledger.AudiencePageSize]
		}
		re.Response.Header().Set("Cache-Control", "no-store")
		return okJSON(re, map[string]any{"results": rows, "has_more": more})
	}
	if o.Review != nil {
		if o.RecordID == "" || (o.Messenger != "email" && !strings.HasPrefix(o.Messenger, "email-")) {
			return apperr.BadRequest("Choose a saved email campaign for review.")
		}
		checks, err := a.reviewCampaign(re, o.Campaign, lists, *o.Review, user.HasPerm(auth.PermSubscribersGetAll) || user.HasPerm(auth.PermSubscribersGet))
		if err != nil {
			return err
		}
		re.Response.Header().Set("Cache-Control", "no-store")
		return okJSON(re, map[string]any{"count": checks.Count, "checks": checks})
	}
	n, err := a.core.EstimateCampaignAudience(re.Request.Context(), o.Campaign, lists)
	if err != nil {
		return err
	}
	return okJSON(re, map[string]int{"count": n})
}

func (a *App) CampaignFollowUps(re *pbcore.RequestEvent) error {
	id, err := a.resolveCampaignRouteID(re)
	if err != nil {
		return err
	}
	if err := a.checkCampaignPerm(auth.PermTypeGet, id, re); err != nil {
		return err
	}
	ids, err := a.core.FollowUpIDs(id)
	if err != nil {
		return err
	}
	allowed := make([]string, 0, len(ids))
	for _, candidate := range ids {
		if err := a.checkCampaignPerm(auth.PermTypeGet, candidate, re); err != nil {
			if len(allowed) == 0 {
				break
			}
			continue
		}
		allowed = append(allowed, candidate)
	}
	if len(allowed) < 2 {
		return okJSON(re, map[string]any{"rows": []string{}})
	}
	report, err := a.core.FollowUpReport(allowed)
	if err != nil {
		return err
	}
	return okJSON(re, report)
}
