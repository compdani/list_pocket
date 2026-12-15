package main

import (
	"io"
	"log"
	"net/http"
	"os"
	"testing"

	"github.com/compdani/list_pocket/internal/auth"
	"github.com/compdani/list_pocket/internal/i18n"
	"github.com/compdani/list_pocket/internal/subimporter"
)

func TestCheckImportPerms(t *testing.T) {
	b, err := os.ReadFile("../i18n/en.json")
	if err != nil {
		t.Fatal(err)
	}
	lang, err := i18n.New(b)
	if err != nil {
		t.Fatal(err)
	}
	a := &App{i18n: lang, log: log.New(io.Discard, "", 0)}

	// Scoped user: manages list "own", can only read list "ro".
	scoped := auth.User{
		PermissionsMap: map[string]struct{}{"subscribers:import": {}},
		ListPermissionsMap: map[string]map[string]struct{}{
			"own": {auth.PermListGet: {}, auth.PermListManage: {}},
			"ro":  {auth.PermListGet: {}},
		},
	}
	global := auth.User{PermissionsMap: map[string]struct{}{auth.PermListManageAll: {}}}

	sub := func(lists ...string) subimporter.SessionOpt {
		return subimporter.SessionOpt{Mode: subimporter.ModeSubscribe, ListRecordIDs: lists}
	}

	tests := []struct {
		name   string
		user   auth.User
		opt    subimporter.SessionOpt
		status int // 0 = allowed
	}{
		{"scoped into own list", scoped, sub("own"), 0},
		{"scoped into read-only list", scoped, sub("ro"), http.StatusForbidden},
		{"scoped into unknown list", scoped, sub("own", "other"), http.StatusForbidden},
		{"scoped with no lists", scoped, sub(), http.StatusBadRequest},
		{"scoped blocklist", scoped, subimporter.SessionOpt{Mode: subimporter.ModeBlocklist, ListRecordIDs: []string{"own"}}, http.StatusForbidden},
		{"scoped overwrite user info", scoped, subimporter.SessionOpt{Mode: subimporter.ModeSubscribe, ListRecordIDs: []string{"own"}, OverwriteUserInfo: true}, http.StatusForbidden},
		{"scoped legacy overwrite", scoped, subimporter.SessionOpt{Mode: subimporter.ModeSubscribe, ListRecordIDs: []string{"own"}, Overwrite: true}, http.StatusForbidden},
		{"scoped overwrite sub status only", scoped, subimporter.SessionOpt{Mode: subimporter.ModeSubscribe, ListRecordIDs: []string{"own"}, OverwriteSubStatus: true}, 0},
		{"global blocklist", global, subimporter.SessionOpt{Mode: subimporter.ModeBlocklist}, 0},
		{"global overwrite, no lists", global, subimporter.SessionOpt{Mode: subimporter.ModeSubscribe, OverwriteUserInfo: true}, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			opt := tt.opt
			err := a.checkImportPerms(tt.user, &opt)
			if tt.status == 0 {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			code, _, ok := asHTTPError(err)
			if !ok || code != tt.status {
				t.Fatalf("err=%v, want HTTP %d", err, tt.status)
			}
		})
	}
}
