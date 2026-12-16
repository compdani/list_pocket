package email

import (
	"crypto/tls"
	"encoding/json"
	"fmt"
	"math/rand"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"strings"

	"github.com/compdani/list_pocket/models"
	"github.com/knadh/smtppool/v2"
)

const (
	MessengerName = "email"

	hdrReturnPath = "Return-Path"
	hdrBcc        = "Bcc"
	hdrCc         = "Cc"
)

// Server represents an SMTP server's credentials.
type Server struct {
	// Name is a unique identifier for the server.
	Name          string            `json:"name"`
	FromAddresses []string          `json:"from_addresses"`
	InDefaultPool *bool             `json:"in_default_pool"`
	Username      string            `json:"username"`
	Password      string            `json:"password"`
	AuthProtocol  string            `json:"auth_protocol"`
	TLSType       string            `json:"tls_type"`
	TLSSkipVerify bool              `json:"tls_skip_verify"`
	EmailHeaders  map[string]string `json:"email_headers"`

	// Rest of the options are embedded directly from the smtppool lib.
	// The JSON tag is for config unmarshal to work.
	//lint:ignore SA5008 ,squash is needed by mapstructure config unmarshal.
	smtppool.Opt `json:",squash"`

	pool *smtppool.Pool
}

// Emailer is the SMTP e-mail messenger.
type Emailer struct {
	servers        []*Server
	exact, domains map[string]*Server
	defaults       []*Server
	name           string
}

// New returns an SMTP e-mail Messenger backend with the given SMTP servers.
// Group indicates whether the messenger represents a group of SMTP servers (1 or more)
// that are used as a round-robin pool, or a single server.
func New(name string, servers ...Server) (*Emailer, error) {
	e := &Emailer{
		servers: make([]*Server, 0, len(servers)),
		name:    name,
	}

	for _, srv := range servers {
		s := srv

		var auth smtp.Auth
		switch s.AuthProtocol {
		case "cram":
			auth = smtp.CRAMMD5Auth(s.Username, s.Password)
		case "plain":
			auth = smtp.PlainAuth("", s.Username, s.Password, s.Host)
		case "login":
			auth = &smtppool.LoginAuth{Username: s.Username, Password: s.Password}
		case "", "none":
		default:
			return nil, fmt.Errorf("unknown SMTP auth type '%s'", s.AuthProtocol)
		}
		s.Opt.Auth = auth

		// TLS config.
		s.Opt.SSL = smtppool.SSLNone
		if s.TLSType != "none" {
			s.TLSConfig = &tls.Config{}
			if s.TLSSkipVerify {
				s.TLSConfig.InsecureSkipVerify = s.TLSSkipVerify
			} else {
				s.TLSConfig.ServerName = s.Host
			}

			// SSL/TLS, not STARTTLS.
			switch s.TLSType {
			case "TLS":
				s.Opt.SSL = smtppool.SSLTLS
			case "STARTTLS":
				s.Opt.SSL = smtppool.SSLSTARTTLS
			}
		}

		pool, err := smtppool.New(s.Opt)
		if err != nil {
			return nil, err
		}

		s.pool = pool
		e.servers = append(e.servers, &s)
	}

	e.indexSenders()
	return e, nil
}

func mailbox(from string) (string, string) {
	a, err := mail.ParseAddress(from)
	if err != nil {
		return "", ""
	}
	addr := strings.ToLower(a.Address)
	return addr, addr[strings.LastIndexByte(addr, '@')+1:]
}

// Only enabled servers are passed to New. First configured match wins ties.
func (e *Emailer) indexSenders() {
	e.exact = make(map[string]*Server)
	e.domains = make(map[string]*Server)
	for _, s := range e.servers {
		if s.InDefaultPool == nil || *s.InDefaultPool {
			e.defaults = append(e.defaults, s)
		}
		for _, from := range s.FromAddresses {
			addr, domain := mailbox(from)
			if addr == "" {
				continue
			}
			if e.exact[addr] == nil {
				e.exact[addr] = s
			}
			if e.domains[domain] == nil {
				e.domains[domain] = s
			}
		}
	}
}

func (e *Emailer) resolve(from string) *Server {
	if e.name != MessengerName && len(e.servers) == 1 {
		return e.servers[0]
	}
	if len(e.exact) > 0 {
		addr, domain := mailbox(from)
		if s := e.exact[addr]; s != nil {
			return s
		}
		if s := e.domains[domain]; s != nil {
			return s
		}
	}
	if len(e.defaults) == 0 {
		return nil
	}
	return e.defaults[rand.Intn(len(e.defaults))]
}

// Name returns the messenger's name.
func (e *Emailer) Name() string {
	return e.name
}

// Push pushes a message to the server.
func (e *Emailer) Push(m models.Message) error {
	// The send queries exclude placeholders. This is the last line of defence.
	for _, to := range m.To {
		if models.IsPlaceholderEmail(to) {
			return models.ErrUnsendableDestination
		}
	}

	srv := e.resolve(m.From)
	if srv == nil {
		return fmt.Errorf("no matching SMTP server and no default pool available")
	}

	return srv.pool.Send(buildEmail(srv, m))
}

func buildEmail(srv *Server, m models.Message) smtppool.Email {
	// Are there attachments?
	var files []smtppool.Attachment
	if m.Attachments != nil {
		files = make([]smtppool.Attachment, 0, len(m.Attachments))
		for _, f := range m.Attachments {
			// smtppool only reads Content/Header while encoding, so the
			// shared attachment bytes are passed as-is instead of copied
			// for every recipient.
			files = append(files, smtppool.Attachment{
				HTMLRelated: f.Inline,
				Filename:    f.Name,
				Header:      f.Header,
				Content:     f.Content,
			})
		}
	}

	// Create the email.
	em := smtppool.Email{
		From:        m.From,
		To:          m.To,
		Subject:     m.Subject,
		Attachments: files,
	}

	em.Headers = textproto.MIMEHeader{}

	// Attach SMTP level headers.
	for k, v := range srv.EmailHeaders {
		em.Headers.Set(k, v)
	}

	// Attach e-mail level headers.
	for k, v := range m.Headers {
		em.Headers.Set(k, v[0])
	}

	// SendGrid Event Webhook only reliably echoes identifiers passed via X-SMTPAPI
	// (e.g. `unique_args`) back to the webhook payload.
	// We only enable this for SendGrid SMTP servers to avoid impacting other senders.
	host := strings.ToLower(srv.Host)
	campaignUUID := strings.TrimSpace(em.Headers.Get(models.EmailHeaderCampaignUUID))
	if strings.Contains(host, "sendgrid") {
		if campaignUUID != "" {
			uniqueArgs := map[string]string{
				"listpocket_campaign_uuid": campaignUUID,
			}

			// If present, also pass the subscriber UUID for potential future matching/dedup.
			if subUUID := strings.TrimSpace(em.Headers.Get(models.EmailHeaderSubscriberUUID)); subUUID != "" {
				uniqueArgs["listpocket_subscriber_uuid"] = subUUID
			}

			xmtpapi := map[string]any{
				"unique_args": uniqueArgs,
			}

			if b, err := json.Marshal(xmtpapi); err == nil {
				em.Headers.Set("X-SMTPAPI", string(b))
			}
		}
	}

	// Brevo transactional webhooks include `X-Mailin-custom` if set at send time.
	// Inject campaign UUID so bounce webhooks can map events back to campaigns.
	if campaignUUID != "" && (strings.Contains(host, "brevo") || strings.Contains(host, "sendinblue")) {
		em.Headers.Set("X-Mailin-custom", campaignUUID)
	}

	// If the `Return-Path` header is set, it should be set as the
	// the SMTP envelope sender (via the Sender field of the email struct).
	if sender := em.Headers.Get(hdrReturnPath); sender != "" {
		em.Sender = sender
		em.Headers.Del(hdrReturnPath)
	}

	// If the `Bcc` header is set, it should be set on the Envelope
	if bcc := em.Headers.Get(hdrBcc); bcc != "" {
		for _, part := range strings.Split(bcc, ",") {
			em.Bcc = append(em.Bcc, strings.TrimSpace(part))
		}
		em.Headers.Del(hdrBcc)
	}

	// If the `Cc` header is set, it should be set on the Envelope
	if cc := em.Headers.Get(hdrCc); cc != "" {
		for _, part := range strings.Split(cc, ",") {
			em.Cc = append(em.Cc, strings.TrimSpace(part))
		}
		em.Headers.Del(hdrCc)
	}

	switch m.ContentType {
	case "plain":
		em.Text = []byte(m.Body)
	default:
		em.HTML = m.Body
		if len(m.AltBody) > 0 {
			em.Text = m.AltBody
		}
	}

	return em
}

// Flush flushes the message queue to the server.
func (e *Emailer) Flush() error {
	return nil
}

// Close closes the SMTP pools.
func (e *Emailer) Close() error {
	for _, s := range e.servers {
		s.pool.Close()
	}
	return nil
}
