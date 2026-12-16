package main

import (
	"crypto/sha256"
	"fmt"
	"html"
	"net/http"
	"strings"
	"time"

	pbcore "ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/compdani/list_pocket/internal/apperr"
	"github.com/compdani/list_pocket/internal/tmptokens"
	"github.com/compdani/list_pocket/models"
)

func (a *App) subscriberLink(legacy bool) func(*pbcore.RequestEvent) error {
	return func(re *pbcore.RequestEvent) error {
		re.Response.Header().Set("Referrer-Policy", "no-referrer")
		re.Response.Header().Set("Cache-Control", "private, no-store")
		if a.urlCfg == nil || !a.urlCfg.Links.Valid(re.Request.URL, legacy, time.Now()) {
			return renderTpl(re, http.StatusForbidden, tplMessage, makeMsgTpl(a.i18n.T("public.errorTitle"), "", a.i18n.T("public.invalidSubscriberLink")))
		}
		return re.Next()
	}
}

func privacyToken(action string, sub models.Subscriber, code string) string {
	return fmt.Sprintf("privacy:%x", sha256.Sum256([]byte(action+"\x00"+sub.RecordID+"\x00"+sub.Email+"\x00"+code)))
}

// A signed campaign link may have been forwarded. Each export or deletion
// additionally requires a one-time code delivered to the current mailbox.
func (a *App) privacyAction(action string, next func(*pbcore.RequestEvent) error) func(*pbcore.RequestEvent) error {
	return func(re *pbcore.RequestEvent) error {
		if (action == "wipe" && !a.cfg.Privacy.AllowWipe) || (action == "export" && !a.cfg.Privacy.AllowExport) {
			return apperr.Forbidden(a.i18n.T("public.invalidFeature"))
		}
		sub, err := a.requestSubscriber(re, publicSubKey(re))
		if err != nil {
			return err
		}
		title := a.i18n.T("public.privacyExport")
		if action == "wipe" {
			title = a.i18n.T("public.privacyWipe")
		}
		page := struct{ Title, Description, Error string }{Title: title}
		if re.Request.PostFormValue("verify") == "true" {
			code := strings.TrimSpace(re.Request.PostFormValue("code"))
			if _, err := tmptokens.Get(privacyToken(action, sub, code)); err != nil {
				page.Error = a.i18n.T("public.invalidPrivacyCode")
				return renderTpl(re, http.StatusBadRequest, "privacy-code", page)
			}
			return next(re)
		}
		if a.emailMsgr == nil || models.IsPlaceholderEmail(sub.Email) || sub.Email == "" {
			return apperr.BadRequest(a.i18n.T("public.invalidFeature"))
		}
		if wait := a.privacyMailLimit.reserve(sub.RecordID, time.Now(), 3, time.Hour, time.Minute); wait > 0 {
			return renderTpl(re, http.StatusTooManyRequests, tplMessage, makeMsgTpl(title, "", a.i18n.T("public.privacyWait")))
		}
		code, err := generateRandomString(12)
		if err != nil {
			return err
		}
		key := privacyToken(action, sub, code)
		tmptokens.Set(key, 10*time.Minute, true)
		body := fmt.Sprintf("<p>%s</p><p>%s</p><p><strong>%s</strong></p>", html.EscapeString(title), html.EscapeString(a.i18n.T("public.privacyCodeMail")), code)
		if err := a.emailMsgr.Push(models.Message{From: a.cfg.FromEmail, To: []string{sub.Email}, Subject: title, Body: []byte(body)}); err != nil {
			tmptokens.Delete(key)
			return renderTpl(re, http.StatusBadGateway, tplMessage, makeMsgTpl(title, "", a.i18n.T("public.errorProcessingRequest")))
		}
		return renderTpl(re, http.StatusOK, "privacy-code", page)
	}
}
