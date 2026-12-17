# Campaign conversions

Use a trusted backend to attribute a checkout, registration or custom action to a specific regular email. Enable individual tracking. The dashboard shows lifetime totals for a single campaign under Campaign insights.

1. Include the campaign record ID in the destination link, for example `https://shop.example/offer?campaign={{ .Campaign.RecordID }}`. Keep it in the visitor's session. Each follow-up has its own ID. Choose which campaign to credit when a visitor follows multiple links.
2. Once your server confirms the action, send the campaign ID, recipient email, goal and a stable, opaque event ID. Keep the authentication token on the server. The account needs campaign analytics, campaign read and management, and subscriber read permissions for the relevant records.
3. Use a unique ID for each event within a campaign. Retries with the same payload return `recorded: false`. Reusing an ID with conflicting data fails. Only recipients with a retained sent ledger entry matching their current email address qualify.

```sh
curl --fail-with-body -X POST "$ROOT/mailapi/campaigns/$CAMPAIGN_ID/conversions" \
  -H "Authorization: Bearer $LISTPOCKET_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"event_id":"order-104","goal":"purchase","email":"reader@example.org","amount_cents":4500,"currency":"USD"}'
```

For registrations or other nonmonetary events, omit both money fields. Use goal names like `registration` or `demo_booked` with up to 64 lowercase letters, digits, underscores or hyphens, starting with a letter. Monetary amounts are nonnegative integer hundredths with a three-letter currency code. Send only currencies using two decimal places.

GET the same URL for event counts, distinct recipients and total cents per goal and currency. Each row's conversion rate is distinct recipients divided by campaign sends. A recipient can count in more than one row. This is explicit attribution from your integration. A click alone never counts as a conversion.

The event stores a subscriber reference, not an email address. Keep personal data out of event IDs and goals. Deleting the subscriber or campaign removes its events. Clearing all campaign analytics before a cutoff includes conversions and removes their deduplication keys. Avoid replaying expired events.
