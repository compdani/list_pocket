package models

import (
	"bytes"
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer/html"
	null "gopkg.in/volatiletech/null.v6"
)

// Enum values for various statuses.
const (
	// Headers attached to e-mails for bounce tracking.
	EmailHeaderSubscriberUUID = "X-Listpocket-Subscriber"
	EmailHeaderCampaignUUID   = "X-Listpocket-Campaign"

	// DummyUUID is used as a placeholder in URLs and previews where no real entity exists.
	DummyUUID = "00000000-0000-0000-0000-000000000000"

	// TrackingURLNoSubscriberSegment is the subscriber segment in generated tracking URLs
	// when individual subscriber tracking is disabled; the HTTP handler clears it before DB writes.
	TrackingURLNoSubscriberSegment = "_______________"

	// PreviewTrackingRecordID is used in template previews so tracking URLs never resolve to a real campaign/subscriber.
	PreviewTrackingRecordID = "_______________"
)

var (
	reRFC4122UUID = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
	// RePublicTrackingID matches PocketBase-style record ids and fixed tracking sentinels (underscore-only).
	rePublicTrackingID = regexp.MustCompile(`^([a-z0-9]{5,30}|_{5,30})$`)
)

// IsRFC4122UUID reports whether s is a lowercase or uppercase RFC 4122 UUID string.
func IsRFC4122UUID(s string) bool {
	return reRFC4122UUID.MatchString(s)
}

// IsPublicTrackingPathID reports whether s is safe to use as a public tracking URL segment
// (PocketBase record id or a known sentinel).
func IsPublicTrackingPathID(s string) bool {
	if s == TrackingURLNoSubscriberSegment || s == PreviewTrackingRecordID {
		return true
	}
	return rePublicTrackingID.MatchString(s)
}

const (
	// Standard e-mail headers.
	EmailHeaderDate        = "Date"
	EmailHeaderFrom        = "From"
	EmailHeaderSubject     = "Subject"
	EmailHeaderMessageId   = "Message-Id"
	EmailHeaderDeliveredTo = "Delivered-To"
	EmailHeaderReceived    = "Received"

	// TwoFA types.
	TwofaTypeNone = "none"
	TwofaTypeTOTP = "totp"
)

// Expand personalized links before static shorthand. Only field lookups can
// become arguments to print. Never splice arbitrary template code into a call.
var (
	personalizedLink = regexp.MustCompile(`https?://(?:[^\s<>"'{}]|{{[^{}]*}})*?{{[^{}]*}}(?:[^\s<>"'{}]|{{[^{}]*}})*?@TrackLink`)
	linkField        = regexp.MustCompile(`{{\s*(\.Subscriber(?:\.[a-zA-Z_][a-zA-Z_0-9]*)+)\s*}}`)
)

func expandTemplateShorthand(s string) string {
	if strings.Contains(s, "@TrackLink") && strings.Contains(s, "{{") {
		s = personalizedLink.ReplaceAllStringFunc(s, func(match string) string {
			raw := strings.TrimSuffix(match, "@TrackLink")
			// Leave complex expressions as ordinary links, without a literal suffix.
			if strings.Contains(linkField.ReplaceAllString(raw, ""), "{{") {
				return raw
			}
			var args strings.Builder
			start := 0
			for _, field := range linkField.FindAllStringSubmatchIndex(raw, -1) {
				args.WriteString(strconv.Quote(raw[start:field[0]]))
				// Spaces must also round-trip in path segments, where + is literal.
				args.WriteString(" (urlquery " + raw[field[2]:field[3]] + ` | replace "+" "%20") `)
				start = field[1]
			}
			args.WriteString(strconv.Quote(raw[start:]))
			return "{{ TrackLink (print " + args.String() + ") . }}"
		})
	}
	for _, r := range regTplFuncs {
		s = r.regExp.ReplaceAllString(s, r.replace)
	}
	return s
}

// regTplFunc represents contains a regular expression for wrapping and
// substituting a Go template function from the user's shorthand to a full
// function call.
type regTplFunc struct {
	regExp  *regexp.Regexp
	replace string
}

var regTplFuncs = []regTplFunc{
	// Regular expression for matching {{ TrackLink "http://link.com" }} in the template
	// and substituting it with {{ TrackLink "http://link.com" . }} (the dot context)
	// before compilation. This is to make linking easier for users.
	{
		regExp:  regexp.MustCompile(`{{\s*TrackLink\s+"([^"]+)"\s*}}`),
		replace: `{{ TrackLink "$1" . }}`,
	},

	// Convert the shorthand https://google.com@TrackLink to {{ TrackLink ... }}.
	// This is for WYSIWYG editors that encode and break quotes {{ "" }} when inserted
	// inside <a href="{{ TrackLink "https://these-quotes-break" }}>.
	// The regex matches all characters that may occur in an URL
	// (see "2. Characters" in RFC3986: https://www.ietf.org/rfc/rfc3986.txt),
	// including percent-encoded octets (%20) and Unicode letters with their
	// combining marks (\p{M}) for IRIs in scripts such as Devanagari.
	{
		regExp:  regexp.MustCompile(`(https?://[\p{L}\p{M}\p{N}_\-\.~!#$%&'()*+,/:;=?@\[\]]*)@TrackLink`),
		replace: `{{ TrackLink "$1" . }}`,
	},

	// Older opt-in campaigns append their selection after the template tag.
	// Move it into the function before signing the rendered URL.
	{
		regExp:  regexp.MustCompile(`{{\s*OptinURL(?:\s+\.)?\s*}}\??(l=[a-zA-Z0-9-]+(?:(?:&amp;|&)l=[a-zA-Z0-9-]+)*)`),
		replace: `{{ OptinURL . "$1" }}`,
	},
	{
		regExp:  regexp.MustCompile(`{{\s*UnsubscribeURL(?:\s+\.)?\s*}}\?manage=true`),
		replace: `{{ ManageURL . }}`,
	},
	{
		regExp:  regexp.MustCompile(`{{(\s+)?(TrackView|UnsubscribeURL|ManageURL|OptinURL|MessageURL)(\s+)?}}`),
		replace: `{{ $2 . }}`,
	},

	// Compatibility shims for imported templates from other e-mail tools.
	{
		regExp:  regexp.MustCompile(`{{\s*unsubscribe\s*}}`),
		replace: `{{ UnsubscribeURL . }}`,
	},
	{
		regExp:  regexp.MustCompile(`{{\s*update_profile\s*}}`),
		replace: `{{ ManageURL . }}`,
	},
	{
		regExp:  regexp.MustCompile(`{{\s*contact\.EMAIL\s*}}`),
		replace: `{{ .Subscriber.Email }}`,
	},
	{
		regExp:  regexp.MustCompile(`{{\s*contact\.NAME\s*}}`),
		replace: `{{ .Subscriber.Name }}`,
	},
}

// MarkdownToHTML renders Markdown to HTML. Raw HTML in the source passes through,
// so callers handling untrusted text must sanitize the result.
func MarkdownToHTML(src []byte) ([]byte, error) {
	var b bytes.Buffer
	if err := markdown.Convert(src, &b); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// markdown is a global instance of Markdown parser and renderer.
var markdown = goldmark.New(
	goldmark.WithParserOptions(
		parser.WithAutoHeadingID(),
	),
	goldmark.WithRendererOptions(
		html.WithXHTML(),
		html.WithUnsafe(),
	),
	goldmark.WithExtensions(
		extension.Table,
		extension.Strikethrough,
		extension.TaskList,
		extension.NewTypographer(
			extension.WithTypographicSubstitutions(extension.TypographicSubstitutions{
				extension.LeftDoubleQuote:  []byte(`"`),
				extension.RightDoubleQuote: []byte(`"`),
			}),
		),
	),
)

// Headers represents an array of string maps used to represent SMTP, HTTP headers etc.
// similar to url.Values{}
type Headers []map[string]string

// PageResults is a generic HTTP response container for paginated results of list of items.
type PageResults struct {
	Results any `json:"results"`

	Search  string `json:"search"`
	Query   string `json:"query"`
	Total   int    `json:"total"`
	PerPage int    `json:"per_page"`
	Page    int    `json:"page"`
}

// Base holds common fields shared across models.
type Base struct {
	ID        int       `db:"id" json:"-"`
	RecordID  string    `db:"record_id" json:"id,omitempty"`
	CreatedAt null.Time `db:"created_at" json:"created_at"`
	UpdatedAt null.Time `db:"updated_at" json:"updated_at"`
}

// JSON is the wrapper for reading and writing arbitrary JSONB fields from the DB.
type JSON map[string]any

// OpenEvent captures request metadata for a tracking-pixel hit.
type OpenEvent struct {
	IPAddress string    `json:"ip_address,omitempty"`
	UserAgent string    `json:"user_agent,omitempty"`
	OpenedAt  time.Time `json:"opened_at,omitempty"`
}

// StringIntMap is used to define DB Scan()s.
type StringIntMap map[string]int

// Value returns the JSON marshalled SubscriberAttribs.
func (s JSON) Value() (driver.Value, error) {
	return json.Marshal(s)
}

// Scan unmarshals JSONB from the DB.
func (s JSON) Scan(b any) error {
	if b == nil {
		s = make(JSON)
		return nil
	}

	if data, ok := b.([]byte); ok {
		return json.Unmarshal(data, &s)
	}
	return fmt.Errorf("could not not decode type %T -> %T", b, s)
}

// Scan unmarshals JSONB from the DB.
func (s StringIntMap) Scan(src any) error {
	if src == nil {
		s = make(StringIntMap)
		return nil
	}

	if data, ok := src.([]byte); ok {
		return json.Unmarshal(data, &s)
	}
	if data, ok := src.(string); ok {
		return json.Unmarshal([]byte(data), &s)
	}
	return fmt.Errorf("could not not decode type %T -> %T", src, s)
}

// Scan implements the sql.Scanner interface.
func (h *Headers) Scan(src any) error {
	var b []byte
	switch src := src.(type) {
	case []byte:
		b = src
	case string:
		b = []byte(src)
	case nil:
		return nil
	}

	if err := json.Unmarshal(b, h); err != nil {
		return err
	}

	return nil
}

// Value implements the driver.Valuer interface.
func (h Headers) Value() (driver.Value, error) {
	if h == nil {
		return nil, nil
	}

	if n := len(h); n > 0 {
		b, err := json.Marshal(h)
		if err != nil {
			return nil, err
		}

		return b, nil
	}

	return "[]", nil
}
