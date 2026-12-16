package main

import (
	"encoding/json"
	"fmt"
	pbcore "ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/compdani/list_pocket/internal/apperr"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/compdani/list_pocket/internal/captcha"
	"github.com/compdani/list_pocket/internal/messenger/whatsapp"
	"github.com/compdani/list_pocket/models"
	null "gopkg.in/volatiletech/null.v6"
)

type serverConfig struct {
	RootURL            string             `json:"root_url"`
	FromEmails         []string           `json:"from_emails"`
	DisabledSenders    []string           `json:"disabled_senders"`
	HasDefaultPool     bool               `json:"has_default_pool"`
	FromEmail          string             `json:"from_email"`
	SMTPSenders        []smtpSenderConfig `json:"smtp_senders"`
	PublicSubscription struct {
		Enabled          bool        `json:"enabled"`
		CaptchaEnabled   bool        `json:"captcha_enabled"`
		CaptchaProvider  null.String `json:"captcha_provider"`
		CaptchaKey       null.String `json:"captcha_key"`
		AltchaComplexity int         `json:"altcha_complexity"`
	} `json:"public_subscription"`
	Privacy struct {
		DisableTracking    bool `json:"disable_tracking"`
		IndividualTracking bool `json:"individual_tracking"`
	} `json:"privacy"`
	MediaProvider string          `json:"media_provider"`
	Messengers    []string        `json:"messengers"`
	Channels      []channelConfig `json:"channels"`
	WhatsApp      *whatsAppConfig `json:"whatsapp,omitempty"`
	Langs         []i18nLang      `json:"langs"`
	Lang          string          `json:"lang"`
	Permissions   json.RawMessage `json:"permissions"`
	Update        *AppUpdate      `json:"update"`
	NeedsRestart  bool            `json:"needs_restart"`
	HasLegacyUser bool            `json:"has_legacy_user"`
	Version       string          `json:"version"`
}

type smtpSenderConfig struct {
	Messenger        string   `json:"messenger"`
	Name             string   `json:"name"`
	FromAddresses    []string `json:"from_addresses"`
	DefaultFromEmail string   `json:"default_from_email"`
}

// whatsAppConfig tells the admin UI which WhatsApp features apply. It's only present
// when WhatsApp is set up.
type whatsAppConfig struct {
	Provider     string                `json:"provider"`
	Capabilities whatsapp.Capabilities `json:"capabilities"`
}

// channelConfig tells the admin UI how a messenger behaves.
type channelConfig struct {
	ID             string               `json:"id"`
	Label          string               `json:"label"`
	Icon           string               `json:"icon"`
	Kind           string               `json:"kind"`
	AddressSource  models.AddressSource `json:"address_source"`
	AddressLabel   string               `json:"address_label"`
	ContentTypes   []string             `json:"content_types"`
	TemplateType   string               `json:"template_type"`
	CampaignFields json.RawMessage      `json:"campaign_fields,omitempty"`
	CampaignBody   string               `json:"campaign_body,omitempty"`
}

func buildChannelConfigs(messengers []string) []channelConfig {
	out := make([]channelConfig, 0, len(messengers))
	for _, name := range messengers {
		spec := models.ChannelFor(name)
		kind := "email"
		if spec.TextPipeline {
			kind = "text"
		}
		out = append(out, channelConfig{
			ID:             name,
			Label:          spec.Label,
			Icon:           spec.Icon,
			Kind:           kind,
			AddressSource:  spec.Address,
			AddressLabel:   spec.AddressLabel,
			ContentTypes:   spec.ContentTypes,
			TemplateType:   spec.TemplateType,
			CampaignFields: spec.CampaignFields,
			CampaignBody:   spec.CampaignBody,
		})
	}
	return out
}

// GetServerConfig returns general server config.
func (a *App) GetServerConfig(re *pbcore.RequestEvent) error {
	out := serverConfig{
		RootURL:       a.urlCfg.RootURL,
		FromEmail:     a.cfg.FromEmail,
		Lang:          a.cfg.Lang,
		Permissions:   a.cfg.PermissionsRaw,
		HasLegacyUser: a.cfg.HasLegacyUser,
		Privacy: struct {
			DisableTracking    bool `json:"disable_tracking"`
			IndividualTracking bool `json:"individual_tracking"`
		}{
			DisableTracking:    a.cfg.Privacy.DisableTracking,
			IndividualTracking: a.cfg.Privacy.IndividualTracking,
		},
	}
	out.PublicSubscription.Enabled = a.cfg.EnablePublicSubPage

	// CAPTCHA.
	if a.cfg.Security.Captcha.Altcha.Enabled {
		out.PublicSubscription.CaptchaEnabled = true
		out.PublicSubscription.CaptchaProvider = null.StringFrom(captcha.ProviderAltcha)
		out.PublicSubscription.AltchaComplexity = a.cfg.Security.Captcha.Altcha.Complexity
	} else if a.cfg.Security.Captcha.HCaptcha.Enabled {
		out.PublicSubscription.CaptchaEnabled = true
		out.PublicSubscription.CaptchaProvider = null.StringFrom(captcha.ProviderHCaptcha)
		out.PublicSubscription.CaptchaKey = null.StringFrom(a.cfg.Security.Captcha.HCaptcha.Key)
	}

	out.MediaProvider = a.cfg.MediaUpload.Provider

	settings, err := cachedAppSettings(a.pb, a.core.GetSettings)
	if err != nil {
		return err
	}
	out.FromEmails = settings.AppFromEmails
	enabledSMTP := make([]models.SMTPSettings, 0, len(settings.SMTP))
	for _, item := range settings.SMTP {
		if !item.Enabled {
			out.DisabledSenders = append(out.DisabledSenders, item.FromAddresses...)
			continue
		}
		if item.InDefaultPool == nil || *item.InDefaultPool {
			out.HasDefaultPool = true
		}
		enabledSMTP = append(enabledSMTP, item)
		out.SMTPSenders = append(out.SMTPSenders, smtpSenderConfig{
			Messenger:        item.Name,
			Name:             item.Name,
			FromAddresses:    item.FromAddresses,
			DefaultFromEmail: item.DefaultFromEmail,
		})
	}
	if len(enabledSMTP) == 1 {
		out.SMTPSenders = append([]smtpSenderConfig{{
			Messenger:        emailMsgr,
			Name:             emailMsgr,
			FromAddresses:    enabledSMTP[0].FromAddresses,
			DefaultFromEmail: enabledSMTP[0].DefaultFromEmail,
		}}, out.SMTPSenders...)
	}

	// Language list.
	langList, err := a.langs.langs(a.fs)
	if err != nil {
		return apperr.Internal(fmt.Sprintf("Error loading language list: %v", err))
	}
	out.Langs = langList

	out.Messengers = make([]string, 0, len(a.messengers))
	for _, m := range a.messengers {
		out.Messengers = append(out.Messengers, m.Name())
	}
	// Quo is registered at startup when configured; also expose it here when typed settings
	// enable SMS so the admin UI can offer SMS campaigns after saving without relying on a stale boot slice.
	if s := deliverySMS(a.pb); s.QuoProvider() != nil && s.QuoProvider().Enabled && strings.TrimSpace(s.QuoProvider().APIKey) != "" {
		hasQuo := false
		for _, name := range out.Messengers {
			if name == models.CampaignMessengerQuo {
				hasQuo = true
				break
			}
		}
		if !hasQuo {
			out.Messengers = append(out.Messengers, models.CampaignMessengerQuo)
		}
	}
	// WhatsApp is always registered, but it's only offered once it's set up.
	if wa := deliveryWhatsApp(a.pb); wa.Configured() {
		out.WhatsApp = &whatsAppConfig{
			Provider:     wa.Provider,
			Capabilities: whatsapp.NewProvider(wa, nil).Capabilities(),
		}
	} else {
		out.Messengers = slices.DeleteFunc(out.Messengers, func(name string) bool { return name == models.ChannelWhatsApp })
	}
	out.Channels = buildChannelConfigs(out.Messengers)

	a.Lock()
	out.NeedsRestart = a.needsRestart
	out.Update = a.update
	a.Unlock()
	out.Version = versionString

	return okJSON(re, out)
}

// GetDashboardCharts returns chart data points to render ont he dashboard.
func (a *App) GetDashboardCharts(re *pbcore.RequestEvent) error {
	tz := queryParam(re, "tz")

	// Get the chart data from the DB.
	out, err := a.core.GetDashboardCharts(tz)
	if err != nil {
		return err
	}

	return okJSON(re, out)
}

// GetDashboardCounts returns stats counts to show on the dashboard.
func (a *App) GetDashboardCounts(re *pbcore.RequestEvent) error {
	// Get the chart data from the DB.
	out, err := a.core.GetDashboardCounts()
	if err != nil {
		return err
	}

	return okJSON(re, out)
}

// ReloadApp sends a reload signal to the app, causing a full restart.
func (a *App) ReloadApp(re *pbcore.RequestEvent) error {
	go func() {
		<-time.After(time.Millisecond * 500)

		// Send the reload signal to trigger the wait loop in main.
		a.chReload <- syscall.SIGHUP
	}()

	return okJSON(re, true)
}
