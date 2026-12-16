package main

import (
	"encoding/json"
	"errors"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	pbcore "ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/compdani/list_pocket/internal/auth"
	"github.com/compdani/list_pocket/models"
	"github.com/pquerna/otp/totp"
)

type failedProfileMailer struct{ resetMailCapture }

func (*failedProfileMailer) Push(models.Message) error { return errors.New("offline") }

func TestProfileChanges(t *testing.T) {
	a, pb, rec, capture := newProfileTestApp(t)
	current := func() *pbcore.Record {
		r, err := pb.FindRecordById("users", rec.Id)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	call := func(handler func(*pbcore.RequestEvent) error, body string) error {
		e := &pbcore.RequestEvent{App: pb, Auth: current()}
		e.Request = httptest.NewRequest("PUT", "/", strings.NewReader(body))
		e.Request.Header.Set("Content-Type", "application/json")
		e.Response = httptest.NewRecorder()
		return handler(e)
	}
	old, _ := rec.NewAuthToken()
	if err := call(a.UpdateUserProfile, `{"name":"Updated"}`); err != nil || current().GetString("name") != "Updated" {
		t.Fatalf("name: %v", err)
	}
	for _, body := range []string{`{"password":"new-password"}`, `{"email":"next@example.com","current_password":"wrong"}`, `{"password":"new-password","email":"next@example.com","current_password":"old-password"}`} {
		if call(a.UpdateUserProfile, body) == nil {
			t.Fatal("accepted invalid change")
		}
	}
	const request = `{"email":"next@example.com","current_password":"old-password"}`
	a.emailMsgr = &failedProfileMailer{}
	if call(a.UpdateUserProfile, request) == nil {
		t.Fatal("mail failure ignored")
	}
	a.emailMsgr = capture
	if err := call(a.UpdateUserProfile, request); err != nil {
		t.Fatal(err)
	}
	if current().Email() != rec.Email() || len(capture.messages) != 1 || capture.messages[0].To[0] != "next@example.com" {
		t.Fatal("incorrect pending email")
	}
	match := regexp.MustCompile(`/admin/confirm-email#([^"]+)`).FindSubmatch(capture.messages[0].Body)
	if len(match) != 2 {
		t.Fatal("missing confirmation link")
	}
	confirm := func(token, password string) error {
		b, _ := json.Marshal(map[string]string{"token": token, "current_password": password})
		return call(a.ConfirmProfileEmail, string(b))
	}
	token := string(match[1])
	if confirm(token+"bad", "old-password") == nil || confirm(token, "wrong") == nil {
		t.Fatal("invalid confirmation accepted")
	}
	if _, err := pb.FindAuthRecordByToken(old, pbcore.TokenTypeAuth); err != nil {
		t.Fatal("premature session rotation")
	}
	if err := confirm(token, "old-password"); err != nil {
		t.Fatal(err)
	}
	if current().Email() != "next@example.com" || !current().Verified() || confirm(token, "old-password") == nil {
		t.Fatal("email confirmation or replay check failed")
	}
	if _, err := pb.FindAuthRecordByToken(old, pbcore.TokenTypeAuth); err == nil {
		t.Fatal("session survived email change")
	}
	old, _ = current().NewAuthToken()
	if err := call(a.UpdateUserProfile, `{"password":"new-password","current_password":"old-password"}`); err != nil {
		t.Fatal(err)
	}
	if _, err := pb.FindAuthRecordByToken(old, pbcore.TokenTypeAuth); err == nil || !current().ValidatePassword("new-password") {
		t.Fatal("session survived password change")
	}
	other := pbcore.NewRecord(rec.Collection())
	other.SetEmail("taken@example.com")
	other.SetPassword("other-password")
	other.Set("username", "other")
	other.Set("status", auth.UserStatusEnabled)
	other.Set("user_type", auth.UserTypeUser)
	if err := pb.Save(other); err != nil {
		t.Fatal(err)
	}
	if call(a.UpdateUserProfile, `{"email":"taken@example.com","current_password":"new-password"}`) == nil || len(capture.messages) != 1 {
		t.Fatal("duplicate email accepted")
	}
}

func TestProfileEnrollment(t *testing.T) {
	a, pb, rec, _ := newProfileTestApp(t)
	if err := a.core.SetTwoFA(rec.Id, models.TwofaTypeNone, ""); err != nil {
		t.Fatal(err)
	}
	rec, _ = pb.FindRecordById("users", rec.Id)
	old, _ := rec.NewAuthToken()
	u, err := a.core.GetUser(rec.Id, "", "")
	if err != nil {
		t.Fatal(err)
	}
	secret := "JBSWY3DPEHPK3PXP"
	code, _ := totp.GenerateCode(secret, time.Now())
	enable := func(password string) error {
		form := url.Values{"current_password": {password}, "secret": {secret}, "code": {code}}
		e := &pbcore.RequestEvent{App: pb, Auth: rec}
		e.Request = httptest.NewRequest("PUT", "/", strings.NewReader(form.Encode()))
		e.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		e.Response = httptest.NewRecorder()
		e.Set(auth.UserHTTPCtxKey, u)
		return a.EnableTOTP(e)
	}
	if enable("") == nil {
		t.Fatal("missing password accepted")
	}
	if err := enable("old-password"); err != nil {
		t.Fatal(err)
	}
	if _, err := pb.FindAuthRecordByToken(old, pbcore.TokenTypeAuth); err == nil {
		t.Fatal("session survived enrollment")
	}
}
