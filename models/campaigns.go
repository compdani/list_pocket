package models

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"strings"
	txttpl "text/template"

	"github.com/jmoiron/sqlx/types"
	null "gopkg.in/volatiletech/null.v6"
)

const (
	CampaignStatusDraft         = "draft"
	CampaignStatusScheduled     = "scheduled"
	CampaignStatusRunning       = "running"
	CampaignStatusPaused        = "paused"
	CampaignStatusFinished      = "finished"
	CampaignStatusCancelled     = "cancelled"
	CampaignTypeRegular         = "regular"
	CampaignTypeOptin           = "optin"
	CampaignContentTypeRichtext = "richtext"
	CampaignContentTypeHTML     = "html"
	CampaignContentTypeMarkdown = "markdown"
	CampaignContentTypePlain    = "plain"
	CampaignContentTypeVisual   = "visual"
	CampaignContentTypeGrapes   = "grapes_mjml"

	CampaignMessengerQuo = "quo"
)

// Campaigns represents a slice of Campaigns.
type Campaigns []Campaign

// Campaign represents an e-mail campaign.
type Campaign struct {
	ReviewState      string `db:"-" json:"review_state,omitempty"`
	ApprovalRequired bool   `db:"-" json:"approval_required,omitempty"`
	Base
	CampaignMeta

	UUID              string          `db:"uuid" json:"uuid"`
	Type              string          `db:"type" json:"type"`
	Name              string          `db:"name" json:"name"`
	Subject           string          `db:"subject" json:"subject"`
	FromEmail         string          `db:"from_email" json:"from_email"`
	Body              string          `db:"body" json:"body"`
	BodySource        null.String     `db:"body_source" json:"body_source"`
	AltBody           null.String     `db:"altbody" json:"altbody"`
	SendAt            null.Time       `db:"send_at" json:"send_at"`
	Status            string          `db:"status" json:"status"`
	ContentType       string          `db:"content_type" json:"content_type"`
	Tags              []string        `db:"tags" json:"tags"`
	ResendDays        int             `db:"resend_days" json:"resend_days"`
	ResendSubject     string          `db:"resend_subject" json:"resend_subject"`
	SubjectB          string          `json:"subject_b" db:"-"`
	SubjectSettings   SubjectSettings `db:"-" json:"subject_settings"`
	SubjectTest       *SubjectTest    `json:"subject_test" db:"-"`
	DeliveryRules     DeliveryRules   `json:"delivery_rules" db:"-"`
	ActivityRules     ActivityRules   `json:"activity_rules" db:"-"`
	Engagement        string          `db:"engagement" json:"engagement"`
	NonOpenerSource   string          `db:"non_opener_source" json:"non_opener_source"`
	IncludeTags       []string        `db:"include_tags" json:"include_tags"`
	ExcludeTags       []string        `db:"exclude_tags" json:"exclude_tags"`
	Headers           Headers         `db:"headers" json:"headers"`
	Attribs           JSON            `db:"attribs" json:"attribs"`
	TemplateID        null.String     `db:"template_id" json:"template_id"`
	Messenger         string          `db:"messenger" json:"messenger"`
	Archive           bool            `db:"archive" json:"archive"`
	ArchiveSlug       null.String     `db:"archive_slug" json:"archive_slug"`
	ArchiveTemplateID null.String     `db:"archive_template_id" json:"archive_template_id"`
	ArchiveMeta       json.RawMessage `db:"archive_meta" json:"archive_meta"`

	// TemplateBody is joined in from templates by the next-campaigns query.
	TemplateBody        string             `db:"template_body" json:"-"`
	TemplateType        string             `db:"template_type" json:"-"`
	ArchiveTemplateBody string             `db:"archive_template_body" json:"-"`
	Tpl                 *template.Template `json:"-"`
	TextTpl             *txttpl.Template   `json:"-"` // SMS / plain text campaigns (Quo)
	FromTpl             *txttpl.Template   `json:"-"`
	SubjectTpl          *txttpl.Template   `json:"-"`
	AltBodyTpl          *template.Template `json:"-"`

	// List of media (attachment) IDs obtained from the next-campaign query
	// while sending a campaign.
	MediaIDs []int64 `json:"-" db:"media_id"`

	// Fetched bodies of the attachments.
	Attachments []Attachment `json:"-" db:"-"`

	// Pseudofield for getting the total number of subscribers
	// in searches and queries.
	Total int `db:"total" json:"-"`
}

// CampaignMeta contains fields tracking a campaign's progress.
type CampaignMeta struct {
	CampaignID     int `db:"campaign_id" json:"-"`
	Views          int `db:"views" json:"views"`
	RawViews       int `db:"raw_views" json:"raw_views"`
	SuspectedViews int `db:"suspected_views" json:"suspected_views"`
	Clicks         int `db:"clicks" json:"clicks"`
	Bounces        int `db:"bounces" json:"bounces"`

	// This is a list of {list_id, name} pairs unlike Subscriber.Lists[]
	// because lists can be deleted after a campaign is finished, resulting
	// in null lists data to be returned. For that reason, campaign_lists maintains
	// campaign-list associations with a historical record of id + name that persist
	// even after a list is deleted.
	Lists types.JSONText `db:"lists" json:"lists"`
	Media types.JSONText `db:"media" json:"media"`

	StartedAt null.Time `db:"started_at" json:"started_at"`
	ToSend    int       `db:"to_send" json:"to_send"`
	Sent      int       `db:"sent" json:"sent"`
}

// GetIDs returns the list of campaign IDs.
func (camps Campaigns) GetIDs() []int {
	IDs := make([]int, len(camps))
	for i, c := range camps {
		IDs[i] = c.ID
	}

	return IDs
}

// CompileTemplate compiles a campaign body template into its base
// template and sets the resultant template to Campaign.Tpl.
// CompileSubjectTemplate compiles only the subject line (when it has template
// tags). Listings that never render the body use it instead of CompileTemplate.
func (c *Campaign) CompileSubjectTemplate(f template.FuncMap) error {
	if !strings.Contains(c.Subject, "{{") {
		return nil
	}
	subj := expandTemplateShorthand(c.Subject)
	subjTpl, err := txttpl.New(ContentTpl).Funcs(txttpl.FuncMap(f)).Parse(subj)
	if err != nil {
		return fmt.Errorf("error compiling subject: %v", err)
	}
	c.SubjectTpl = subjTpl
	return nil
}

func (c *Campaign) CompileTemplate(f template.FuncMap) error {
	if ChannelFor(c.Messenger).TextPipeline {
		return c.compileTextTemplate(f)
	}
	c.FromTpl = nil
	if strings.Contains(c.FromEmail, "{{") {
		tpl, err := txttpl.New("from").Funcs(txttpl.FuncMap(f)).Parse(c.FromEmail)
		if err != nil {
			return fmt.Errorf("error compiling From address: %w", err)
		}
		c.FromTpl = tpl
	}
	// If the subject line has a template string, compile it.
	if strings.Contains(c.Subject, "{{") {
		subj := expandTemplateShorthand(c.Subject)

		var txtFuncs map[string]any = f
		subjTpl, err := txttpl.New(ContentTpl).Funcs(txtFuncs).Parse(subj)
		if err != nil {
			return fmt.Errorf("error compiling subject: %v", err)
		}
		c.SubjectTpl = subjTpl
	}

	// Compile the base template.
	body := c.TemplateBody

	if body == "" || c.ContentType == CampaignContentTypeVisual {
		body = `{{ template "content" . }}`
	}

	body = expandTemplateShorthand(body)

	baseTPL, err := template.New(BaseTpl).Funcs(f).Parse(body)
	if err != nil {
		return fmt.Errorf("error compiling base template: %v", err)
	}

	// If the format is markdown, convert Markdown to HTML.
	if c.ContentType == CampaignContentTypeMarkdown {
		var b bytes.Buffer
		if err := markdown.Convert([]byte(c.Body), &b); err != nil {
			return err
		}
		body = b.String()
	} else {
		body = c.Body
	}

	// Compile the campaign message.
	body = expandTemplateShorthand(body)

	msgTpl, err := template.New(ContentTpl).Funcs(f).Parse(body)
	if err != nil {
		return fmt.Errorf("error compiling message: %v", err)
	}

	out, err := baseTPL.AddParseTree(ContentTpl, msgTpl.Tree)
	if err != nil {
		return fmt.Errorf("error inserting child template: %v", err)
	}
	c.Tpl = out

	if strings.Contains(c.AltBody.String, "{{") {
		b := expandTemplateShorthand(c.AltBody.String)
		bTpl, err := template.New(ContentTpl).Funcs(f).Parse(b)
		if err != nil {
			return fmt.Errorf("error compiling alt plaintext message: %v", err)
		}
		c.AltBodyTpl = bTpl
	}

	return nil
}

func (c *Campaign) compileTextTemplate(f template.FuncMap) error {
	txtFuncs := txttpl.FuncMap{}
	for k, v := range f {
		txtFuncs[k] = v
	}
	if strings.Contains(c.Subject, "{{") {
		subj := expandTemplateShorthand(c.Subject)
		subjTpl, err := txttpl.New(ContentTpl).Funcs(txtFuncs).Parse(subj)
		if err != nil {
			return fmt.Errorf("error compiling subject: %v", err)
		}
		c.SubjectTpl = subjTpl
	}
	// SMS only honors TemplateBody when it's an explicit campaign_sms template
	// (plain-text wrapper). Any other template type (e.g. HTML email templates
	// accidentally joined via the default-template fallback) is ignored to keep
	// HTML markup from leaking into the outbound SMS payload.
	body := `{{ template "content" . }}`
	if c.TemplateType == TemplateTypeCampaignSMS && strings.Contains(c.TemplateBody, `template "content"`) {
		body = c.TemplateBody
		body = expandTemplateShorthand(body)
	}
	baseTPL, err := txttpl.New(BaseTpl).Funcs(txtFuncs).Parse(body)
	if err != nil {
		return fmt.Errorf("error compiling base template: %v", err)
	}
	msgBody := expandTemplateShorthand(c.Body)
	msgTpl, err := txttpl.New(ContentTpl).Funcs(txtFuncs).Parse(msgBody)
	if err != nil {
		return fmt.Errorf("error compiling message: %v", err)
	}
	out, err := baseTPL.AddParseTree(ContentTpl, msgTpl.Tree)
	if err != nil {
		return fmt.Errorf("error inserting child template: %v", err)
	}
	c.TextTpl = out
	c.Tpl = nil
	c.AltBodyTpl = nil
	return nil
}

// ConvertContent converts a campaign's body from one format to another,
// for example, Markdown to HTML.
func (c *Campaign) ConvertContent(from, to string) (string, error) {

	// If the format is markdown, convert Markdown to HTML.
	var out string
	if from == CampaignContentTypeMarkdown &&
		(to == CampaignContentTypeHTML || to == CampaignContentTypeRichtext) {
		var b bytes.Buffer
		if err := markdown.Convert([]byte(c.Body), &b); err != nil {
			return out, err
		}
		out = b.String()
	} else {
		return out, errors.New("unknown formats to convert")
	}

	return out, nil
}

func (c *Campaign) Preheader() string {
	if c == nil || c.Attribs == nil {
		return ""
	}

	v, ok := c.Attribs["preheader"]
	if !ok {
		return ""
	}

	s, ok := v.(string)
	if !ok {
		return ""
	}

	return strings.TrimSpace(s)
}

// ActivityRules extends the original campaign and engagement fields without
// changing the source link used for automatic resends or linked reporting.
type ActivityRules struct {
	Days  int                 `json:"days"`
	Any   bool                `json:"any"`
	Extra []ActivityCondition `json:"extra"`
}

type ActivityCondition struct {
	Source   string `json:"source"`
	Activity string `json:"activity"`
	Days     int    `json:"days"`
}

func (c Campaign) NeedsTracking() bool {
	if c.SubjectB != "" || c.ResendDays > 0 || (c.NonOpenerSource != "" && c.Engagement != "sent") {
		return true
	}
	for _, r := range c.ActivityRules.Extra {
		if r.Activity != "sent" {
			return true
		}
	}
	return false
}

// SubjectTest is managed by the sender. The final counts are frozen at decision time.
type SubjectTest struct {
	Awaiting       bool   `json:"awaiting"`
	ClicksA        int64  `json:"clicks_a"`
	ClicksB        int64  `json:"clicks_b"`
	ClicksMeasured bool   `json:"clicks_measured"`
	DecideAt       string `json:"decide_at"`
	Winner         string `json:"winner"`
	SentA          int64  `json:"sent_a"`
	SentB          int64  `json:"sent_b"`
	OpensA         int64  `json:"opens_a"`
	OpensB         int64  `json:"opens_b"`
}

// DeliveryRules keeps the next subject in the original resend fields for
// compatibility. Prior contains the sender-assigned path back to the original.
type DeliveryRules struct {
	Stop  string         `json:"stop,omitempty"`
	Gap   int            `json:"gap"`
	Mode  string         `json:"mode"`
	Steps []FollowUpStep `json:"steps"`
	Prior []string       `json:"prior,omitempty"`
}

type FollowUpStep struct {
	Days    int    `json:"days"`
	Subject string `json:"subject"`
}

// SubjectSettings.Percent is the share of the audience assigned to each arm.
type SubjectSettings struct {
	Percent int    `json:"percent"`
	Hours   int    `json:"hours"`
	Metric  string `json:"metric"`
}

// Existing tests have no saved settings. Keep their original split and timing.
func (s SubjectSettings) Defaults() SubjectSettings {
	if s.Percent == 0 {
		s.Percent = 10
	}
	if s.Hours == 0 {
		s.Hours = 24
	}
	if s.Metric == "" {
		s.Metric = "opens"
	}
	return s
}

func (s SubjectSettings) Valid() bool {
	s = s.Defaults()
	return s.Percent >= 1 && s.Percent <= 45 && s.Hours >= 1 && s.Hours <= 168 && (s.Metric == "opens" || s.Metric == "clicks" || s.Metric == "manual")
}
