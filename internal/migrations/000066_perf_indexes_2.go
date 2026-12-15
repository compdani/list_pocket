package migrations

import (
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"

	"github.com/compdani/list_pocket/internal/phoneutil"
)

// perfIndexes2 covers hot filters and sorts found by query-plan review:
// timeline / contact lookups, list-page ORDER BY created, dedupe lookups and
// partial indexes for small "active" subsets.
var perfIndexes2 = []struct {
	collection, name, fields, filter string
}{
	{"campaign_send_ledger", "idx_campaign_ledger_sub_status_updated", "subscriber_id, status, updated", ""},
	{"subscribers", "idx_subs_updated", "updated", ""},
	{"subscribers", "idx_subs_created", "created", ""},
	{"inbound_email_replies", "idx_inbound_email_dedupe_key", "dedupe_key", ""},
	{"inbound_email_replies", "idx_inbound_email_received_at", "received_at", ""},
	{"inbound_sms_events", "idx_inbound_sms_provider_sender", "provider_id, sender_hash", ""},
	{"flow_runs", "idx_flow_runs_created", "created", ""},
	{"flow_runs", "idx_flow_runs_workflow_status_created", "workflow, status, created", ""},
	{"flow_runs", "idx_flow_runs_status_created", "status, created", ""},
	{"flow_approvals", "idx_flow_approvals_node_run", "node_run", ""},
	{"flow_agent_runs", "idx_flow_agent_runs_created", "created", ""},
	{"flow_deliveries", "idx_flow_deliveries_active_status", "status", "status IN ('queued', 'sending')"},
	{"transactional_messages", "idx_tx_messages_created", "created", ""},
	{"bounces", "idx_bounces_created", "created", ""},
	{"campaigns", "idx_camps_created", "created", ""},
	{"campaign_views", "idx_views_camp_privacy_sub", "campaign_id, is_suspected_privacy_open, subscriber_id", ""},
	{"subscriber_lists", "idx_sub_lists_unconfirmed_created", "created", "status = 'unconfirmed'"},
	// Spam rule lookups compare LOWER(value) because rules written straight
	// through the records API may keep their original case.
	{"inbound_spam_rules", "idx_spam_rules_type_lower_value", "type, lower(value)", ""},
	// Inbound email matching is case-insensitive; idx_subs_email is BINARY.
	{"subscribers", "idx_subs_lower_email", "lower(email)", ""},
	// Inbound SMS / WhatsApp matching, SMS opt-out and test sends compare
	// punctuation-stripped digits (exact, then last-10 fallback). These must
	// stay byte-identical to the phoneutil constants the queries use.
	{"subscribers", "idx_subs_phone_digits", phoneutil.SubscriberDigitsSQL, ""},
	{"subscribers", "idx_subs_phone_last10", phoneutil.SubscriberLast10SQL, ""},
	{"pictures", "idx_pictures_created", "created", ""},
	// Dashboard 30-day charts aggregate views by day without touching rows.
	{"campaign_views", "idx_views_created_camp_sub_privacy", "created, campaign_id, subscriber_id, is_suspected_privacy_open", ""},
}

// perfRawIndexes2 live on plain tables that aren't PocketBase collections.
var perfRawIndexes2 = []struct{ name, create string }{
	{"idx_contact_tasks_assignee_status_due", `CREATE INDEX IF NOT EXISTS idx_contact_tasks_assignee_status_due
			ON contact_tasks (assignee, status, due_at)`},
	// Conversation inbox only reads direct (non-campaign) events with an
	// address; campaign sends dominate the table, so skip them via the index.
	{"idx_channel_events_direct_occurred", `CREATE INDEX IF NOT EXISTS idx_channel_events_direct_occurred
			ON channel_events (occurred_at) WHERE campaign = '' AND address != ''`},
}

func init() {
	m.Register(func(app core.App) error {
		for _, ix := range perfIndexes2 {
			col, err := app.FindCollectionByNameOrId(ix.collection)
			if err != nil {
				return err
			}
			col.AddIndex(ix.name, false, ix.fields, ix.filter)
			if err := app.Save(col); err != nil {
				return err
			}
		}
		for _, ix := range perfRawIndexes2 {
			if _, err := app.DB().NewQuery(ix.create).Execute(); err != nil {
				return err
			}
		}
		return nil
	}, func(app core.App) error {
		for _, ix := range perfIndexes2 {
			col, err := app.FindCollectionByNameOrId(ix.collection)
			if err != nil {
				continue
			}
			col.RemoveIndex(ix.name)
			if err := app.Save(col); err != nil {
				return err
			}
		}
		for _, ix := range perfRawIndexes2 {
			if _, err := app.DB().NewQuery("DROP INDEX IF EXISTS " + ix.name).Execute(); err != nil {
				return err
			}
		}
		return nil
	})
}
