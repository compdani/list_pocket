package quo

import (
	"context"
	"errors"
	"fmt"
	"html"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/compdani/list_pocket/models"
)

// Quo/OpenPhone rejects content > 1600 chars (`/content: Expected string length
// less or equal to 1600`). Quo handles GSM/UCS-2 segmentation internally under
// this cap; anything longer we split into multiple API calls.
const maxQuoContentLen = 1600

// Cap the number of parts a single campaign body can be split into so a
// pathological 50KB HTML body can't fan out into 30+ SMS per recipient.
const maxQuoParts = 6

// continuationPrefix is prepended to parts 2..N so the recipient can see the
// ordering. `%d` is the 1-based part index, `%d` is the total.
const continuationPrefix = "(%d/%d) "

var (
	reHTMLTag     = regexp.MustCompile(`(?s)<[^>]+>`)
	reHTMLComment = regexp.MustCompile(`(?s)<!--.*?-->`)
	reBlockBreak  = regexp.MustCompile(`(?i)</?(?:p|div|br|li|tr|h[1-6])\b[^>]*>`)
	// RE2 has no backrefs, so match each blocky element separately.
	reHTMLScript = regexp.MustCompile(`(?is)<script\b[^>]*>.*?</\s*script\s*>`)
	reHTMLStyle  = regexp.MustCompile(`(?is)<style\b[^>]*>.*?</\s*style\s*>`)
	reHTMLHead   = regexp.MustCompile(`(?is)<head\b[^>]*>.*?</\s*head\s*>`)
	reWS         = regexp.MustCompile(`[ \t]+`)
	reBlankLines = regexp.MustCompile(`\n{3,}`)
)

// sanitizeSMSBody strips any HTML and unescapes entities so only plain text is
// sent to Quo. Defends against stray templates or pasted HTML reaching the
// SMS path. Does NOT truncate — use splitSMSBody for that.
func sanitizeSMSBody(b []byte) string {
	s := string(b)
	if strings.ContainsAny(s, "<&") {
		s = reHTMLScript.ReplaceAllString(s, "")
		s = reHTMLStyle.ReplaceAllString(s, "")
		s = reHTMLHead.ReplaceAllString(s, "")
		s = reHTMLComment.ReplaceAllString(s, "")
		s = reBlockBreak.ReplaceAllString(s, "\n")
		s = reHTMLTag.ReplaceAllString(s, "")
		s = html.UnescapeString(s)
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	s = reWS.ReplaceAllString(s, " ")
	s = reBlankLines.ReplaceAllString(s, "\n\n")
	return strings.TrimSpace(s)
}

// splitSMSBody chunks a sanitized body into parts of ≤ maxQuoContentLen runes,
// prefixing parts 2..N with "(i/N) " to preserve reading order. It prefers
// breaking at whitespace within the last ~10% of each chunk so words aren't cut
// in the middle. Capped at maxQuoParts; any remainder is dropped.
func splitSMSBody(s string) []string {
	if s == "" {
		return nil
	}
	runes := []rune(s)
	if len(runes) <= maxQuoContentLen {
		return []string{s}
	}

	// First pass: cut into raw chunks ≤ maxQuoContentLen.
	var chunks []string
	i := 0
	for i < len(runes) && len(chunks) < maxQuoParts {
		end := i + maxQuoContentLen
		if end >= len(runes) {
			chunks = append(chunks, strings.TrimSpace(string(runes[i:])))
			i = len(runes)
			break
		}
		// Look for a whitespace break within the last 10% of the window.
		breakAt := end
		minBreak := i + (maxQuoContentLen * 9 / 10)
		for j := end; j > minBreak; j-- {
			if unicodeIsSpace(runes[j]) {
				breakAt = j
				break
			}
		}
		chunks = append(chunks, strings.TrimSpace(string(runes[i:breakAt])))
		i = breakAt
		for i < len(runes) && unicodeIsSpace(runes[i]) {
			i++
		}
	}

	if len(chunks) <= 1 {
		return chunks
	}

	// Second pass: prefix "(n/N) " so the prefix counts toward the chunk cap.
	// We re-split with a reduced window equal to maxQuoContentLen - len(prefix).
	total := len(chunks)
	prefixLen := len([]rune(fmt.Sprintf(continuationPrefix, total, total)))
	window := maxQuoContentLen - prefixLen
	if window < 100 {
		// Shouldn't happen for sane maxQuoContentLen, but guard anyway.
		window = maxQuoContentLen
	}

	out := make([]string, 0, total)
	i = 0
	for i < len(runes) && len(out) < maxQuoParts {
		end := i + window
		if end >= len(runes) {
			out = append(out, strings.TrimSpace(string(runes[i:])))
			i = len(runes)
			break
		}
		breakAt := end
		minBreak := i + (window * 9 / 10)
		for j := end; j > minBreak; j-- {
			if unicodeIsSpace(runes[j]) {
				breakAt = j
				break
			}
		}
		out = append(out, strings.TrimSpace(string(runes[i:breakAt])))
		i = breakAt
		for i < len(runes) && unicodeIsSpace(runes[i]) {
			i++
		}
	}

	if len(out) <= 1 {
		return out
	}
	for idx := range out {
		out[idx] = fmt.Sprintf(continuationPrefix, idx+1, len(out)) + out[idx]
	}
	return out
}

func unicodeIsSpace(r rune) bool {
	switch r {
	case ' ', '\t', '\n', '\r', '\v', '\f':
		return true
	}
	return false
}

const MessengerName = models.CampaignMessengerQuo

// Messenger implements manager.Messenger for Quo SMS.
type Messenger struct {
	loadSettings func() models.TextMessagingSettings
	throttleMu   sync.Mutex
	lastSend     time.Time
	// cooldownUntil holds sends back after the provider rate-limited us.
	cooldownUntil time.Time

	// lifecycle is cancelled by Close so throttle waits never outlive the messenger.
	lifecycleOnce sync.Once
	lifecycle     context.Context
	stop          context.CancelFunc

	clientMu  sync.Mutex
	http      *http.Client
	cached    *Client
	cachedKey string
}

func NewMessenger(loadSettings func() models.TextMessagingSettings) *Messenger {
	if loadSettings == nil {
		loadSettings = func() models.TextMessagingSettings { return models.DefaultTextMessagingSettings() }
	}
	return &Messenger{loadSettings: loadSettings}
}

func (m *Messenger) Name() string {
	return MessengerName
}

func (m *Messenger) client() (*Client, error) {
	s := m.loadSettings()
	p := s.QuoProvider()
	if p == nil || !p.Enabled {
		return nil, errors.New("quo messaging is not enabled")
	}
	apiKey := strings.TrimSpace(p.APIKey)
	from := strings.TrimSpace(p.From)
	if apiKey == "" {
		return nil, errors.New("missing quo api_key")
	}
	if from == "" {
		return nil, errors.New("missing quo from")
	}
	key := apiKey + "\x00" + from

	m.clientMu.Lock()
	defer m.clientMu.Unlock()
	if m.http == nil {
		m.http = &http.Client{Timeout: 30 * time.Second}
	}
	if m.cached != nil && m.cachedKey == key {
		return m.cached, nil
	}
	m.cached = &Client{
		APIKey:  apiKey,
		From:    from,
		BaseURL: defaultAPIBase,
		HTTP:    m.http,
	}
	m.cachedKey = key
	return m.cached, nil
}

func (m *Messenger) Push(msg models.Message) error {
	c, err := m.client()
	if err != nil {
		return err
	}
	if len(msg.To) == 0 {
		return errors.New("missing recipient phone")
	}
	to := strings.TrimSpace(msg.To[0])

	// Optional per-campaign sender override: campaigns.from_email is reused as
	// the sender phone for SMS. Empty falls back to the provider default (c.From).
	from := strings.TrimSpace(msg.From)
	if from != "" {
		c2 := *c
		c2.From = from
		c = &c2
	}

	body := sanitizeSMSBody(msg.Body)
	if body == "" {
		return errors.New("empty message body")
	}

	parts := splitSMSBody(body)
	if len(parts) == 0 {
		return errors.New("empty message body")
	}

	base := m.lifecycleCtx()
	for _, part := range parts {
		if err := m.throttleSend(base); err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(base, 45*time.Second)
		sendErr := c.SendText(ctx, to, []byte(part))
		cancel()
		if sendErr != nil {
			var rl *RateLimitError
			if errors.As(sendErr, &rl) {
				m.noteRateLimit(rl.RetryAfter)
			}
			return sendErr
		}
	}
	return nil
}

func (m *Messenger) lifecycleCtx() context.Context {
	m.lifecycleOnce.Do(func() {
		m.lifecycle, m.stop = context.WithCancel(context.Background())
	})
	return m.lifecycle
}

// noteRateLimit pauses later sends for the provider's Retry-After (or a short
// default) instead of sleeping inside the failed request.
func (m *Messenger) noteRateLimit(retryAfter time.Duration) {
	if retryAfter <= 0 {
		retryAfter = time.Second
	}
	m.throttleMu.Lock()
	if until := time.Now().Add(retryAfter); until.After(m.cooldownUntil) {
		m.cooldownUntil = until
	}
	m.throttleMu.Unlock()
}

// throttleSend waits for the configured send spacing and any rate-limit
// cooldown. It returns early with ctx's error when the messenger closes.
func (m *Messenger) throttleSend(ctx context.Context) error {
	lim := m.loadSettings().SendLimits
	m.throttleMu.Lock()
	defer m.throttleMu.Unlock()
	for {
		now := time.Now()
		var wait time.Duration
		if m.cooldownUntil.After(now) {
			wait = m.cooldownUntil.Sub(now)
		}
		if !m.lastSend.IsZero() {
			since := now.Sub(m.lastSend)
			if lim.MinDelayMS > 0 {
				if d := time.Duration(lim.MinDelayMS) * time.Millisecond; since < d {
					wait = max(wait, d-since)
				}
			}
			if lim.MaxMessagesPerSecond > 0 {
				if minGap := time.Second / time.Duration(lim.MaxMessagesPerSecond); minGap > 0 && since < minGap {
					wait = max(wait, minGap-since)
				}
			}
		}
		if wait <= 0 {
			m.lastSend = now
			return nil
		}
		m.throttleMu.Unlock()
		t := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			t.Stop()
			m.throttleMu.Lock()
			return ctx.Err()
		case <-t.C:
		}
		m.throttleMu.Lock()
	}
}

func (m *Messenger) Flush() error { return nil }

// Close interrupts any send waiting on throttling or a rate-limit cooldown.
func (m *Messenger) Close() error {
	m.lifecycleCtx()
	m.stop()
	return nil
}
