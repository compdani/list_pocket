package main

import (
	"bytes"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/compdani/list_pocket/internal/config"
	"github.com/compdani/list_pocket/internal/messenger/email"
)

func TestInitSMTPMessengersKeepsCredentialsOutOfLogs(t *testing.T) {
	oldKo, oldOut := ko, lo.Writer()
	t.Cleanup(func() {
		ko = oldKo
		lo.SetOutput(oldOut)
	})

	ko = config.New()
	if err := ko.LoadMap(map[string]any{"smtp": []any{map[string]any{
		"enabled":       true,
		"name":          "primary",
		"host":          "smtp.example.com",
		"port":          587,
		"max_conns":     1,
		"username":      "AKIATESTUSERNAME",
		"password":      "test-smtp-password",
		"auth_protocol": "login",
		"tls_type":      "none",
	}}}); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	lo.SetOutput(io.MultiWriter(&out, os.Stderr))

	initSMTPMessengers()

	logged := out.String()
	if !strings.Contains(logged, "smtp.example.com") || !strings.Contains(logged, "primary") {
		t.Fatalf("the log should still identify the server: %q", logged)
	}
	for _, secret := range []string{"AKIATESTUSERNAME", "test-smtp-password"} {
		if strings.Contains(logged, secret) {
			t.Fatalf("%s reached the log: %q", secret, logged)
		}
	}
}

func TestSenderMigrationAndDisabledSMTP(t *testing.T) {
	m := map[string]any{"app.from_email": "old@example.com"}
	if !syncFromEmails(m) || m["app.from_emails"].([]any)[0] != "old@example.com" || syncFromEmails(m) {
		t.Fatal(m)
	}
	m["app.from_emails"] = []any{"first@example.com", "second@example.com"}
	if !syncFromEmails(m) || m["app.from_email"] != "first@example.com" {
		t.Fatal(m)
	}
	old := ko
	defer func() { ko = old }()
	ko = config.New()
	if err := ko.LoadMap(map[string]any{"smtp": []any{
		map[string]any{"enabled": false, "name": "email-disabled", "from_addresses": []any{"other@example.com"}},
		map[string]any{"enabled": true, "name": "email-only", "host": "smtp.example.com", "port": 25, "max_conns": 1, "in_default_pool": false, "from_addresses": []any{"test@else.net"}},
	}}); err != nil {
		t.Fatal(err)
	}
	var server email.Server
	if err := ko.Slices("smtp")[1].UnmarshalJSONTag("", &server); err != nil || server.InDefaultPool == nil || *server.InDefaultPool || len(server.FromAddresses) != 1 {
		t.Fatalf("SMTP routing settings not decoded: %v", err)
	}
	ms := initSMTPMessengers()
	for _, m := range ms {
		defer m.Close()
	}
	if len(ms) != 2 || ms[0].Name() != "email" || ms[1].Name() != "email-only" {
		t.Fatal(ms)
	}
}
