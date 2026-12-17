package main

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	pbcore "ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/compdani/list_pocket/internal/auth"
	"github.com/compdani/list_pocket/models"
	"gopkg.in/volatiletech/null.v6"
)

func TestCampaignCalendar(t *testing.T) {
	a, _, _ := boardsTestApp(t)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	l, err := a.core.CreateList(models.List{Name: "News"})
	check(err)
	other, err := a.core.CreateList(models.List{Name: "Other"})
	check(err)
	_, _, err = a.core.InsertSubscriber(models.Subscriber{Email: "shared@example.org"}, []int{l.ID, other.ID}, nil, true, false)
	check(err)
	at := time.Now().UTC().Add(48 * time.Hour).Truncate(time.Minute)
	create := func(name string, ids ...int) models.Campaign {
		c, err := a.core.CreateCampaign(models.Campaign{Name: name, Subject: "Hello", Body: "Body", Type: "regular", Messenger: "email", Status: "scheduled", SendAt: null.TimeFrom(at)}, ids, nil)
		check(err)
		return c
	}
	first := create("First", l.ID)
	second := create("Second", other.ID)
	create("Mixed", l.ID, other.ID)
	read := func() string {
		rows, err := a.core.CalendarEvents(t.Context(), at.Add(-time.Hour), at.Add(time.Hour), false, false, []string{l.RecordID})
		check(err)
		if len(rows) != 2 {
			t.Fatalf("wrong visibility %+v", rows)
		}
		var version string
		for _, row := range rows {
			if row.FullAccess != (row.ID == first.RecordID) {
				t.Fatalf("access %+v", row)
			}
			if row.FullAccess {
				version = row.Revision
			}
		}
		return version
	}
	rev := read()
	setup := newSetupTestApp(t)
	a.i18n = setup.i18n
	user := auth.User{UserRoleID: 12, PermissionsMap: map[string]struct{}{auth.PermCampaignsManageAll: {}, auth.PermCampaignsGetAll: {}}}
	request := func(body string) *pbcore.RequestEvent {
		e := &pbcore.RequestEvent{App: a.pb}
		e.Request = httptest.NewRequest("PUT", "/", strings.NewReader(body))
		e.Request.Header.Set("Content-Type", "application/json")
		e.Request.SetPathValue("id", first.RecordID)
		e.Response = httptest.NewRecorder()
		e.Set(auth.UserHTTPCtxKey, user)
		return e
	}
	body := fmt.Sprintf(`{"at":%q,"revision":%q}`, at.Add(3*time.Hour).Format(time.RFC3339), rev)
	if !isHTTPStatus(a.MoveCampaign(request(body)), 403) {
		t.Fatal("move without send permission")
	}
	user.PermissionsMap[auth.PermCampaignsSend] = struct{}{}
	e := request("")
	e.Request = httptest.NewRequest("GET", "/?from="+at.Add(-time.Hour).Format(time.RFC3339)+"&to="+at.Add(time.Hour).Format(time.RFC3339)+"&compare="+first.RecordID, nil)
	check(a.CampaignCalendar(e))
	if !strings.Contains(e.Response.(*httptest.ResponseRecorder).Body.String(), `"shared":1`) {
		t.Fatal("missing overlap warning")
	}
	n, err := a.core.CalendarOverlap(t.Context(), first.RecordID, second.RecordID)
	check(err)
	if n != 1 {
		t.Fatalf("overlap %d", n)
	}
	if a.core.MoveCampaign(first.RecordID, rev, at.Add(-72*time.Hour)) == nil {
		t.Fatal("past accepted")
	}
	check(a.MoveCampaign(request(body)))
	if a.core.MoveCampaign(first.RecordID, rev, at.Add(time.Hour)) == nil {
		t.Fatal("stale edit accepted")
	}
	loaded, err := a.core.GetCampaign(first.RecordID, "", "")
	check(err)
	if !loaded.SendAt.Time.Equal(at.Add(3*time.Hour)) || loaded.Status != "scheduled" {
		t.Fatal("wrong time or status")
	}
}
