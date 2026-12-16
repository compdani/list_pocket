package main

import (
	"database/sql"
	"errors"
	"fmt"
	"html"
	"strings"

	pbcore "ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"
	"github.com/compdani/list_pocket/internal/apperr"
	"github.com/compdani/list_pocket/internal/auth"
	"github.com/compdani/list_pocket/internal/utils"
	"github.com/compdani/list_pocket/models"
	"gopkg.in/volatiletech/null.v6"
)

func validProfilePassword(rec *pbcore.Record, password string) bool {
	return rec != nil && rec.Collection().Name == "users" && rec.GetBool("password_login") &&
		rec.GetString("user_type") == auth.UserTypeUser && rec.GetString("status") == auth.UserStatusEnabled &&
		password != "" && rec.ValidatePassword(password)
}

func (a *App) UpdateUserProfile(re *pbcore.RequestEvent) error {
	var req struct {
		Name     string  `json:"name"`
		Email    *string `json:"email"`
		Password string  `json:"password"`
		Current  string  `json:"current_password"`
	}
	if err := bindJSON(re, &req); err != nil {
		return err
	}
	rec := re.Auth
	email := rec.Email()
	if req.Email != nil {
		email = strings.ToLower(strings.TrimSpace(*req.Email))
	}
	changeEmail := !strings.EqualFold(email, rec.Email())
	if changeEmail || req.Password != "" {
		if !validProfilePassword(rec, req.Current) {
			return apperr.Forbidden(a.i18n.T("users.invalidPassword"))
		}
	}
	if changeEmail && req.Password != "" {
		return apperr.BadRequest(a.i18n.T("users.separateChanges"))
	}
	if changeEmail {
		if !utils.ValidateEmail(email) {
			return apperr.BadRequest(a.i18n.Ts("globals.messages.invalidFields", "name", "email"))
		}
		if _, err := re.App.FindAuthRecordByEmail("users", email); !errors.Is(err, sql.ErrNoRows) {
			if err != nil {
				return apperr.Internal(a.i18n.T("globals.messages.internalError"))
			}
			return apperr.BadRequest(a.i18n.T("users.emailUnavailable"))
		}
		token, err := rec.NewEmailChangeToken(email)
		if err != nil {
			return apperr.Internal(a.i18n.T("globals.messages.internalError"))
		}
		link := strings.TrimRight(a.urlCfg.RootURL, "/") + "/admin/confirm-email#" + token
		subject := a.i18n.T("users.confirmEmail")
		body := fmt.Sprintf(`<p>%s</p><p><a href="%s">%s</a></p>`, html.EscapeString(a.i18n.T("users.confirmEmailHelp")), html.EscapeString(link), html.EscapeString(subject))
		if a.emailMsgr == nil || a.emailMsgr.Push(models.Message{From: a.cfg.FromEmail, To: []string{email}, Subject: subject, Body: []byte(body)}) != nil {
			return apperr.Internal(a.i18n.T("users.emailSendFailed"))
		}
	}
	// Never write an unconfirmed email or pass client-supplied role fields to the core.
	u := auth.User{Name: strings.TrimSpace(req.Name)}
	if req.Password != "" {
		if !strHasLen(req.Password, 8, stdInputMaxLen) || strings.TrimSpace(req.Password) != req.Password {
			return apperr.BadRequest(a.i18n.Ts("globals.messages.invalidFields", "name", "password"))
		}
		u.Password = null.StringFrom(req.Password)
	}
	out, err := a.core.UpdateUserProfile(rec.Id, u)
	if err != nil {
		return err
	}
	out.Password = null.String{}
	return okJSON(re, out)
}

func (a *App) ConfirmProfileEmail(re *pbcore.RequestEvent) error {
	var req struct {
		Token    string `json:"token"`
		Password string `json:"current_password"`
	}
	if err := bindJSON(re, &req); err != nil {
		return err
	}
	invalid := apperr.BadRequest(a.i18n.T("users.invalidEmailChange"))
	rec, err := re.App.FindAuthRecordByToken(req.Token, pbcore.TokenTypeEmailChange)
	if err != nil || !validProfilePassword(rec, req.Password) {
		return invalid
	}
	claims, err := security.ParseUnverifiedJWT(req.Token)
	if err != nil {
		return invalid
	}
	email, _ := claims[pbcore.TokenClaimNewEmail].(string)
	if !utils.ValidateEmail(email) {
		return invalid
	}
	// Recheck inside the write transaction so concurrent confirmations cannot replay.
	err = re.App.RunInTransaction(func(tx pbcore.App) error {
		current, err := tx.FindAuthRecordByToken(req.Token, pbcore.TokenTypeEmailChange)
		if err != nil || current.Collection().Name != "users" || current.Email() != claims[pbcore.TokenClaimEmail] || !current.GetBool("password_login") || current.GetString("status") != auth.UserStatusEnabled {
			return invalid
		}
		current.SetEmail(email)
		current.SetVerified(true)
		current.RefreshTokenKey()
		return tx.Save(current)
	})
	if err != nil {
		return invalid
	}
	return okJSON(re, true)
}
