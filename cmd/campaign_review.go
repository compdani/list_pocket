package main

import (
	"bytes"
	"net/url"
	"strings"

	pbcore "ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/compdani/list_pocket/internal/auth"
	"github.com/compdani/list_pocket/internal/campaignledger"
	"github.com/compdani/list_pocket/models"
	"golang.org/x/net/html"
)

type campaignReviewRequest struct {
	Subject       string                `json:"subject"`
	SubjectB      string                `json:"subject_b"`
	ResendSubject string                `json:"resend_subject"`
	Steps         []models.FollowUpStep `json:"steps"`
	Body          string                `json:"body"`
	ContentType   string                `json:"content_type"`
	TemplateID    string                `json:"template_id"`
}

type campaignChecks struct {
	campaignledger.DeliveryRisks
	TrackedLink   bool `json:"tracked_link"`
	FieldsChecked bool `json:"fields_checked"`
	RenderFailed  bool `json:"render_failed"`
	InvalidLinks  int  `json:"invalid_links"`
	InvalidImages int  `json:"invalid_images"`
	MissingAlt    int  `json:"missing_alt"`
	Unsubscribe   bool `json:"unsubscribe"`
}

func (a *App) reviewCampaign(re *pbcore.RequestEvent, c models.Campaign, lists []string, draft campaignReviewRequest, fields bool) (campaignChecks, error) {
	var checks campaignChecks
	c.Body, c.ContentType, c.Subject, c.SubjectB, c.ResendSubject = draft.Body, draft.ContentType, draft.Subject, draft.SubjectB, draft.ResendSubject
	c.DeliveryRules.Steps = draft.Steps
	c.TemplateBody = ""
	if c.ContentType != models.CampaignContentTypeVisual {
		body, err := a.core.ReviewTemplate(draft.TemplateID)
		if err != nil {
			return checks, err
		}
		c.TemplateBody = body
	}
	risks, err := a.core.ReviewDelivery(re.Request.Context(), c, lists, fields, fatigueScope(re))
	if err != nil {
		return checks, err
	}
	checks.DeliveryRisks = risks
	checks.FieldsChecked = fields
	// Render with a sample subscriber, direct URLs and no tracking writes.
	c.RecordID = models.PreviewTrackingRecordID
	c.UUID = dummySubscriber.UUID
	funcs := a.manager.TestCampaignTemplateFuncs(&c)
	funcs["TrackLink"] = func(raw string, _ ...any) string {
		if validEmailTarget(raw, false) && (strings.HasPrefix(raw, "https://") || strings.HasPrefix(raw, "http://")) {
			checks.TrackedLink = true
		}
		return raw
	}
	funcs["UnsubscribeURL"] = func(...any) string { return unsubscribeMarker }
	if err := c.CompileTemplate(funcs); err != nil {
		checks.RenderFailed = true
		return checks, nil
	}
	msg, err := a.manager.NewCampaignMessage(&c, dummySubscriber)
	if err != nil {
		checks.RenderFailed = true
		return checks, nil
	}
	checks.inspect(msg.Body(), c.ContentType == models.CampaignContentTypePlain)
	return checks, nil
}

const unsubscribeMarker = "https://unsubscribe.invalid/preflight"

func validEmailTarget(raw string, image bool) bool {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "#" || strings.Contains(raw, "ZgotmplZ") {
		return false
	}
	if strings.HasPrefix(raw, "#") {
		return !image
	}
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	switch u.Scheme {
	case "https", "http":
		return u.Hostname() != ""
	case "tel", "mailto", "sms":
		return !image && u.Opaque != ""
	case "cid":
		return image && u.Opaque != ""
	case "data":
		return image && strings.HasPrefix(u.Opaque, "image/") && strings.Contains(u.Opaque, ",")
	}
	return false
}

func (c *campaignChecks) inspect(body []byte, plain bool) {
	if plain {
		c.Unsubscribe = bytes.Contains(body, []byte(unsubscribeMarker))
		return
	}
	z := html.NewTokenizer(bytes.NewReader(body))
	for {
		switch z.Next() {
		case html.ErrorToken:
			return
		case html.StartTagToken, html.SelfClosingTagToken:
			tag := z.Token()
			if tag.Data != "a" && tag.Data != "img" {
				continue
			}
			attrs := map[string]string{}
			for _, attr := range tag.Attr {
				attrs[attr.Key] = attr.Val
			}
			if tag.Data == "a" {
				href, linked := attrs["href"]
				if !linked && (attrs["name"] != "" || attrs["id"] != "") {
					continue
				}
				if !validEmailTarget(href, false) {
					c.InvalidLinks++
				}
				if strings.TrimSpace(href) == unsubscribeMarker {
					c.Unsubscribe = true
				}
			} else {
				if !validEmailTarget(attrs["src"], true) {
					c.InvalidImages++
				}
				// Empty alt text deliberately marks a decorative image.
				if _, ok := attrs["alt"]; !ok {
					c.MissingAlt++
				}
			}
		}
	}
}

func fatigueScope(re *pbcore.RequestEvent) campaignledger.FatigueScope {
	user, ok := auth.TryGetUserRE(re)
	if !ok {
		return campaignledger.FatigueScope{}
	}
	all, lists := user.GetPermittedLists(auth.PermTypeGet | auth.PermTypeManage)
	return campaignledger.FatigueScope{All: all || user.HasPerm(auth.PermCampaignsGetAll), Lists: lists}
}
