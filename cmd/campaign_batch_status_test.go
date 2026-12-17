package main

import (
	"testing"

	"ganigeorgiev.com/pocketbase/dbx"
	"github.com/compdani/list_pocket/models"
)

// Between batches the manager stores a batched campaign as scheduled. It is
// mid-send, so it pauses and cancels like a running campaign and can't go
// back to draft.
func TestCampaignStatusBetweenBatches(t *testing.T) {
	a, _, _ := boardsTestApp(t)
	list, err := a.core.CreateList(models.List{Name: "Batched"})
	if err != nil {
		t.Fatal(err)
	}
	set := func(t *testing.T, id, status string, sent int, attribs string) {
		t.Helper()
		_, err := a.pb.DB().NewQuery(`UPDATE campaigns SET status={:status}, sent={:sent}, to_send=5996,
 send_at=strftime('%Y-%m-%d %H:%M:%fZ','now','+15 minutes'), attribs={:attribs} WHERE id={:id}`).
			Bind(dbx.Params{"status": status, "sent": sent, "attribs": attribs, "id": id}).Execute()
		if err != nil {
			t.Fatal(err)
		}
	}
	campaign := func(t *testing.T) string {
		t.Helper()
		c, err := a.core.CreateCampaign(models.Campaign{Name: "Webinar", Subject: "Tonight"}, []int{list.ID}, nil)
		if err != nil {
			t.Fatal(err)
		}
		return c.RecordID
	}
	const batching = `{"batching":{"enabled":true,"batch_size":500}}`

	t.Run("pause, then resume to the next batch", func(t *testing.T) {
		id := campaign(t)
		set(t, id, "scheduled", 3000, batching)
		if _, err := a.core.UpdateCampaignStatus(id, models.CampaignStatusDraft); err == nil {
			t.Fatal("a campaign between batches must not return to draft")
		}
		got, err := a.core.UpdateCampaignStatus(id, models.CampaignStatusPaused)
		if err != nil || got.Status != models.CampaignStatusPaused {
			t.Fatalf("pause: %v %+v", err, got.Status)
		}
		// Resuming keeps send_at, so the manager picks up the next batch.
		got, err = a.core.UpdateCampaignStatus(id, models.CampaignStatusRunning)
		if err != nil || got.Status != models.CampaignStatusScheduled || got.Sent != 3000 {
			t.Fatalf("resume: %v %s sent=%d", err, got.Status, got.Sent)
		}
	})

	t.Run("cancel", func(t *testing.T) {
		id := campaign(t)
		set(t, id, "scheduled", 3000, batching)
		got, err := a.core.UpdateCampaignStatus(id, models.CampaignStatusCancelled)
		if err != nil || got.Status != models.CampaignStatusCancelled {
			t.Fatalf("cancel: %v %+v", err, got.Status)
		}
	})

	t.Run("an ordinary scheduled campaign is unchanged", func(t *testing.T) {
		for _, tc := range []struct {
			name    string
			sent    int
			attribs string
		}{
			{"before its first batch", 0, batching},
			{"without batching", 3000, `{}`},
		} {
			id := campaign(t)
			set(t, id, "scheduled", tc.sent, tc.attribs)
			if _, err := a.core.UpdateCampaignStatus(id, models.CampaignStatusPaused); err == nil {
				t.Errorf("%s: paused a scheduled campaign", tc.name)
			}
			if _, err := a.core.UpdateCampaignStatus(id, models.CampaignStatusCancelled); err == nil {
				t.Errorf("%s: cancelled a scheduled campaign", tc.name)
			}
			if got, err := a.core.UpdateCampaignStatus(id, models.CampaignStatusDraft); err != nil || got.Status != models.CampaignStatusDraft {
				t.Errorf("%s: unschedule: %v", tc.name, err)
			}
		}
	})
}
