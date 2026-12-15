package webhooks

import (
	"bytes"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/compdani/list_pocket/models"
)

var ErrNotificationNotBounce = errors.New("notification type is not bounce")

// ErrTopicNotAllowed is returned when a signed SNS message comes from a topic
// that is not in the configured allowlist. SNS signatures only prove that AWS
// sent the message, not that it came from this deployment's topic, so without
// the allowlist any AWS account could subscribe its own topic to the webhook.
var ErrTopicNotAllowed = errors.New("SNS topic ARN is not in the allowed list")

// AWS signature/validation logic borrowed from @cavnit's contrib:
// https://gist.github.com/cavnit/f4d63ba52b3aa05406c07dcbca2ca6cf

// https://sns.ap-southeast-1.amazonaws.com/SimpleNotificationService-010a507c1833636cd94bdb98bd93083a.pem
var sesRegCertURL = regexp.MustCompile(`(?i)^https://sns\.[a-z0-9\-]+\.amazonaws\.com(\.cn)?/SimpleNotificationService\-[a-z0-9]+\.pem$`)

// sesNotif is an individual notification wrapper posted by SNS.
type sesNotif struct {
	// Message may be a plaintext message or a stringified JSON payload based on the message type.
	// Four SES messages, this is the actual payload.
	Message string `json:"Message"`

	MessageId        string `json:"MessageId"`
	Signature        string `json:"Signature"`
	SignatureVersion string `json:"SignatureVersion"`
	SigningCertURL   string `json:"SigningCertURL"`
	Subject          string `json:"Subject"`
	Timestamp        string `json:"Timestamp"`
	Token            string `json:"Token"`
	TopicArn         string `json:"TopicArn"`
	Type             string `json:"Type"`
	SubscribeURL     string `json:"SubscribeURL"`
	UnsubscribeURL   string `json:"UnsubscribeURL"`
}

type sesTimestamp time.Time

type sesMail struct {
	EventType string `json:"eventType"`
	NotifType string `json:"notificationType"`
	Bounce    struct {
		BounceType        string `json:"bounceType"`
		BouncedRecipients []struct {
			Status string `json:"status"`
		} `json:"bouncedRecipients"`
	} `json:"bounce"`
	Mail struct {
		Timestamp        sesTimestamp        `json:"timestamp"`
		HeadersTruncated bool                `json:"headersTruncated"`
		Destination      []string            `json:"destination"`
		Headers          []map[string]string `json:"headers"`
	} `json:"mail"`
}

// SES handles SES/SNS webhook notifications including confirming SNS topic subscription
// requests and bounce notifications.
type SES struct {
	mu     sync.RWMutex
	certs  map[string]*x509.Certificate
	topics map[string]struct{}
	client *http.Client
}

func normalizeMessageID(raw string) string {
	raw = strings.TrimSpace(raw)
	raw = strings.Trim(raw, "<>")
	return strings.TrimSpace(raw)
}

// sesRegSubscribeURL matches the SNS endpoint that confirms a subscription.
var sesRegSubscribeURL = regexp.MustCompile(`(?i)^https://sns\.[a-z0-9\-]+\.amazonaws\.com(\.cn)?/`)

// NewSES returns a new SES instance that accepts messages only from the given
// SNS topic ARNs. An empty list rejects every message.
func NewSES(allowedTopicARNs []string) *SES {
	topics := make(map[string]struct{}, len(allowedTopicARNs))
	for _, arn := range allowedTopicARNs {
		if arn = strings.TrimSpace(arn); arn != "" {
			topics[arn] = struct{}{}
		}
	}

	return &SES{
		certs:  make(map[string]*x509.Certificate),
		topics: topics,
		client: &http.Client{Timeout: 10 * time.Second},
	}
}

// HasAllowedTopics reports whether at least one SNS topic ARN is configured.
func (s *SES) HasAllowedTopics() bool {
	return len(s.topics) > 0
}

// VerifyNotification checks the SNS signature and topic allowlist of a raw
// SNS envelope without interpreting its message. Use it before handing an SNS
// payload (such as an SES inbound "Received" notification) to other code.
func (s *SES) VerifyNotification(b []byte) error {
	var n sesNotif
	if err := json.Unmarshal(b, &n); err != nil {
		return fmt.Errorf("error unmarshalling SNS notification: %v", err)
	}
	return s.verifyNotif(n)
}

// ProcessSubscription processes an SNS topic subscribe / unsubscribe notification
// by parsing and verifying the payload and, for a subscription, calling the
// subscribe URL to confirm it.
func (s *SES) ProcessSubscription(b []byte) error {
	var n sesNotif
	if err := json.Unmarshal(b, &n); err != nil {
		return fmt.Errorf("error unmarshalling SNS notification: %v", err)
	}
	if err := s.verifyNotif(n); err != nil {
		return err
	}

	// An UnsubscribeConfirmation only carries a SubscribeURL, which would
	// re-subscribe the endpoint. There is nothing to confirm, so acknowledge it.
	if n.Type != "SubscriptionConfirmation" {
		return nil
	}

	if !sesRegSubscribeURL.MatchString(n.SubscribeURL) {
		return fmt.Errorf("invalid SNS subscribe URL")
	}

	resp, err := s.client.Get(n.SubscribeURL)
	if err != nil {
		return fmt.Errorf("error requesting subscription URL: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("non 200 response on subscription URL: %v", resp.StatusCode)
	}

	return nil
}

// ProcessBounce processes an SES bounce notification and returns a Bounce object.
func (s *SES) ProcessBounce(b []byte) (models.Bounce, error) {
	var (
		bounce models.Bounce
		n      sesNotif
	)
	if err := json.Unmarshal(b, &n); err != nil {
		return bounce, fmt.Errorf("error unmarshalling SES notification: %v", err)
	}
	if err := s.verifyNotif(n); err != nil {
		return bounce, err
	}

	var m sesMail
	if err := json.Unmarshal([]byte(n.Message), &m); err != nil {
		return bounce, fmt.Errorf("error unmarshalling SES notification: %v", err)
	}

	if (m.EventType != "" && m.EventType != "Bounce" && m.EventType != "Complaint") ||
		(m.NotifType != "" && (m.NotifType != "Bounce" && m.NotifType != "Complaint")) {
		return bounce, ErrNotificationNotBounce
	}

	if len(m.Mail.Destination) == 0 {
		return bounce, errors.New("no destination e-mails found in SES notification")
	}

	typ := models.BounceTypeSoft
	if m.Bounce.BounceType == "Permanent" {
		typ = models.BounceTypeHard
	}
	if m.Bounce.BounceType == "Transient" && len(m.Bounce.BouncedRecipients) > 0 {
		// "Invalid domain" bounce.
		if m.Bounce.BouncedRecipients[0].Status == "5.4.4" {
			typ = models.BounceTypeHard
		}
	}
	// Classic SES notifications set notificationType; configuration-set event
	// publishing sets eventType instead.
	if m.NotifType == "Complaint" || m.EventType == "Complaint" {
		typ = models.BounceTypeComplaint
	}

	// Look for campaign and message IDs in headers.
	campUUID := ""
	messageID := ""
	if !m.Mail.HeadersTruncated {
		for _, h := range m.Mail.Headers {
			key, ok := h["name"]
			if !ok {
				continue
			}
			val, ok := h["value"]
			if !ok {
				continue
			}
			switch {
			case strings.EqualFold(key, models.EmailHeaderCampaignUUID):
				campUUID = strings.TrimSpace(val)
			case strings.EqualFold(key, models.EmailHeaderMessageId):
				messageID = normalizeMessageID(val)
			}
			if campUUID != "" && messageID != "" {
				break
			}
		}
	}

	return models.Bounce{
		Email:        strings.ToLower(m.Mail.Destination[0]),
		CampaignUUID: campUUID,
		MessageID:    messageID,
		Type:         typ,
		Source:       "ses",
		Meta:         json.RawMessage(n.Message),
		CreatedAt:    time.Time(m.Mail.Timestamp),
	}, nil
}

func (s *SES) buildSignature(n sesNotif) []byte {
	var b bytes.Buffer
	b.WriteString("Message" + "\n" + n.Message + "\n")
	b.WriteString("MessageId" + "\n" + n.MessageId + "\n")

	if n.Subject != "" {
		b.WriteString("Subject" + "\n" + n.Subject + "\n")
	}
	if n.SubscribeURL != "" {
		b.WriteString("SubscribeURL" + "\n" + n.SubscribeURL + "\n")
	}

	b.WriteString("Timestamp" + "\n" + n.Timestamp + "\n")

	if n.Token != "" {
		b.WriteString("Token" + "\n" + n.Token + "\n")
	}
	b.WriteString("TopicArn" + "\n" + n.TopicArn + "\n")
	b.WriteString("Type" + "\n" + n.Type + "\n")

	return b.Bytes()
}

// verifyNotif verifies the signature on a notification payload and that it
// comes from an allowed topic.
func (s *SES) verifyNotif(n sesNotif) error {
	if _, ok := s.topics[strings.TrimSpace(n.TopicArn)]; !ok {
		return fmt.Errorf("%w: %q", ErrTopicNotAllowed, n.TopicArn)
	}

	var algo x509.SignatureAlgorithm
	switch n.SignatureVersion {
	case "1":
		algo = x509.SHA1WithRSA
	case "2":
		algo = x509.SHA256WithRSA
	default:
		return fmt.Errorf("unsupported SNS signature version %q", n.SignatureVersion)
	}

	// Get the message signing certificate.
	cert, err := s.getCert(n.SigningCertURL)
	if err != nil {
		return fmt.Errorf("error getting SNS cert: %v", err)
	}

	sign, err := base64.StdEncoding.DecodeString(n.Signature)
	if err != nil {
		return err
	}

	return cert.CheckSignature(algo, s.buildSignature(n), sign)
}

// getCert takes the SNS certificate URL and fetches it and caches it for the first time,
// and returns the cached cert for subsequent calls.
func (s *SES) getCert(certURL string) (*x509.Certificate, error) {
	// Ensure that the cert URL is Amazon's.
	u, err := url.Parse(certURL)
	if err != nil {
		return nil, err
	}
	if !sesRegCertURL.MatchString(certURL) {
		return nil, fmt.Errorf("invalid SNS certificate URL: %v", u.Host)
	}

	// Return if it's cached.
	s.mu.RLock()
	c, ok := s.certs[u.Path]
	s.mu.RUnlock()
	if ok {
		return c, nil
	}

	// Fetch the certificate.
	resp, err := s.client.Get(certURL)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("invalid SNS certificate URL: %v", u.Host)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	p, _ := pem.Decode(body)
	if p == nil {
		return nil, errors.New("invalid PEM")
	}

	cert, err := x509.ParseCertificate(p.Bytes)
	if err != nil {
		return nil, err
	}

	// Cache the cert in-memory.
	s.mu.Lock()
	s.certs[u.Path] = cert
	s.mu.Unlock()

	return cert, nil
}

func (st *sesTimestamp) UnmarshalJSON(b []byte) error {
	t, err := time.Parse("2006-01-02T15:04:05.999999999Z", strings.Trim(string(b), `"`))
	if err != nil {
		return err
	}
	*st = sesTimestamp(t)
	return nil
}
