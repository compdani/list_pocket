package main

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	pbcore "ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/compdani/list_pocket/internal/auth"
	"github.com/compdani/list_pocket/internal/campaignledger"
	"github.com/compdani/list_pocket/models"
)

func TestCampaignGrowth(t *testing.T) {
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
	sub, _, err := a.core.InsertSubscriber(models.Subscriber{Email: "reader@example.org"}, []int{l.ID, other.ID}, nil, true, false)
	check(err)
	col, err := a.pb.FindCollectionByNameOrId("campaign_send_ledger")
	check(err)
	var id string
	for _, list := range []int{l.ID, l.ID, other.ID} {
		c, err := a.core.CreateCampaign(models.Campaign{Name: "Test", Subject: "Hello", Body: "Hi", Type: "regular", Messenger: "email", Status: "finished"}, []int{list}, nil)
		check(err)
		id = c.RecordID
		r := pbcore.NewRecord(col)
		r.Set("subscriber_id", sub.RecordID)
		r.Set("campaign_id", id)
		r.Set("status", "sent")
		check(a.pb.Save(r))
	}
	lists := []string{l.RecordID}
	draft := models.Campaign{Messenger: "email", Type: "regular"}
	for _, all := range []bool{true, false} {
		scope := campaignledger.FatigueScope{All: all, Lists: lists}
		risks, err := a.core.ReviewDelivery(t.Context(), draft, lists, false, scope)
		check(err)
		rows, err := a.core.PreviewCampaignAudience(t.Context(), draft, lists, "reader", 1, scope)
		check(err)
		if (risks.Fatigue == 1) != all || risks.Fatigue != len(rows) || all && rows[0].Emails != 3 {
			t.Fatalf("scope %v %+v %+v", all, risks, rows)
		}
	}
	a.cfg = &Config{}
	a.cfg.Privacy.IndividualTracking = true
	user := auth.User{UserRoleID: 12, PermissionsMap: map[string]struct{}{auth.PermCampaignsGetAll: {}, auth.PermCampaignsManageAll: {}, auth.PermSubscribersGetAll: {}}}
	call := func(method, event, email, goal, want string) {
		t.Helper()
		e := &pbcore.RequestEvent{App: a.pb}
		amount := ""
		if goal == "purchase" {
			amount = `,"amount_cents":550,"currency":"USD"`
		}
		e.Request = httptest.NewRequest(method, "/", strings.NewReader(fmt.Sprintf(`{"event_id":"%s","email":"%s","goal":"%s"%s}`, event, email, goal, amount)))
		e.Request.SetPathValue("id", id)
		e.Request.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		e.Response = w
		e.Set(auth.UserHTTPCtxKey, user)
		err := a.CampaignConversions(e)
		if want == "error" {
			if err == nil {
				t.Fatal("expected rejection")
			}
			return
		}
		check(err)
		if !strings.Contains(w.Body.String(), want) {
			t.Fatal(w.Body.String())
		}
	}
	call("POST", "1", sub.Email, "purchase", `"recorded":true`)
	call("POST", "1", sub.Email, "purchase", `"recorded":false`)
	call("POST", "1", sub.Email, "different", "error")
	call("POST", "2", "other@example.org", "purchase", "error")
	call("POST", "2", sub.Email, "purchase", `"recorded":true`)
	call("GET", "", "", "", `"people":1,"amount_cents":1100`)
	call("POST", "signup-1", sub.Email, "registration", `"recorded":true`)
	call("POST", "demo-1", sub.Email, "demo_booked", `"recorded":true`)
	call("GET", "", "", "", `"goal":"demo_booked","currency":"","events":1,"people":1,"amount_cents":0`)
	call("POST", "bad", sub.Email, "invalid name", "error")
	delete(user.PermissionsMap, auth.PermSubscribersGetAll)
	user.PermissionsMap[auth.PermSubscribersGet] = struct{}{}
	call("POST", "3", sub.Email, "purchase", "error")
	a.cfg.Privacy.DisableTracking = true
	call("GET", "", "", "", "error")
}
