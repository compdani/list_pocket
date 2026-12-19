# Bounce processing

Enable bounce processing in **Settings → Bounces**. POP3 bounce scanning and bounce webhooks only become available once the setting is enabled.

## POP3 bounce mailbox

Configure the bounce mailbox in **Settings → Bounces** (enable the bounce mailbox and set its host, port, credentials, and scan interval). Either the "From" e-mail that is set on a campaign (or in settings) should have a POP3 mailbox behind it to receive bounce e-mails, or you should configure a dedicated POP3 mailbox and add that address as the `Return-Path` (envelope sender) header in **Settings → SMTP → Custom headers**. For example:

```json
[
	{"Return-Path": "your-bounce-inbox@site.com"}
]
```

Some mail servers may also return the bounce to the `Reply-To` address, which can also be added to the header settings.

### Bounce classification

List Pocket applies heuristics looking for keywords in the bounced mail body to guess whether it is a `soft` or `hard` bounce. For instance, 4.x.x and 5.x.x error status codes, common strings such as "mailbox not found", etc. If none of the heuristics match, the bounce is considered `soft` by default. Provider webhooks also report `complaint` bounces. The action taken after a threshold (`None`, `Blocklist`, or `Delete`) is configured per type in **Settings → Bounces**.

## Webhook API

The authenticated bounce webhook records a bounce event from custom scripting. It requires the `webhooks:post_bounce` permission, a signed-in user or API-user bearer token, and **Enable bounce webhooks** turned on in **Settings → Bounces**.

| Method | Endpoint                     | Description            |
| ------ | ---------------------------- | ---------------------- |
| `POST` | `/mailapi/webhooks/bounce`   | Record a bounce event. |

| Name            | Type   | Required | Description                                                                          |
| --------------- | ------ | -------- | ------------------------------------------------------------------------------------ |
| subscriber_uuid | string |          | UUID of the subscriber. Either this or `email` is required.                          |
| email           | string |          | E-mail of the subscriber. Either this or `subscriber_uuid` is required.              |
| campaign_uuid   | string |          | UUID of the campaign for which the bounce happened.                                  |
| source          | string | Yes      | A string indicating the source, e.g. `api`, `my_script`.                             |
| type            | string | Yes      | `hard`, `soft`, or `complaint`.                                                      |
| meta            | JSON   |          | Optional arbitrary JSON metadata about the bounce event.                             |

```shell
curl -H "Authorization: Bearer $LISTPOCKET_TOKEN" -X POST 'http://localhost:9000/mailapi/webhooks/bounce' \
	-H "Content-Type: application/json" \
	--data '{"email": "user1@mail.com", "campaign_uuid": "9f86b50d-5711-41c8-ab03-bc91c43d711b", "source": "api", "type": "hard", "meta": {"additional": "info"}}'
```

## External webhooks

List Pocket can receive bounce webhook events from the following SMTP providers. The public `/webhooks/service/*` routes are only active when **Enable bounce webhooks** and the provider's switch are enabled in **Settings → Bounces**.

| Endpoint                                                      | Description                            | More info                                                                                                             |
| :------------------------------------------------------------ | :------------------------------------- | :-------------------------------------------------------------------------------------------------------------------- |
| `https://listpocket.yoursite.com/webhooks/service/ses`          | Amazon (AWS) SES                       | See below                                                                                                             |
| `https://listpocket.yoursite.com/webhooks/service/sendgrid`     | Sendgrid / Twilio Signed event webhook | [More info](https://docs.sendgrid.com/for-developers/tracking-events/getting-started-event-webhook-security-features) |
| `https://listpocket.yoursite.com/webhooks/service/postmark`     | Postmark webhook                       | [More info](https://postmarkapp.com/developer/webhooks/webhooks-overview)                                             |
| `https://listpocket.yoursite.com/webhooks/service/forwardemail` | Forward Email webhook                  | [More info](https://forwardemail.net/en/faq#do-you-support-bounce-webhooks)                                           |
| `https://listpocket.yoursite.com/webhooks/service/brevo`        | Brevo (Sendinblue) transactional webhook | Use Bearer authorization matching the token in Settings → Bounces                                                    |

## Amazon Simple Email Service (SES)

If using SES as your SMTP provider, automatic bounce processing is the recommended way to maintain your [sender reputation](https://docs.aws.amazon.com/ses/latest/dg/monitor-sender-reputation.html). The settings below are based on Amazon's [recommendations](https://docs.aws.amazon.com/ses/latest/dg/send-email-concepts-deliverability.html). Please note that your sending domain must be verified in SES before proceeding.

1. In List Pocket settings, go to the **Bounces** tab and configure the following:
    - Enable bounce processing: `Enabled`
        - Soft:
            - Bounce count: `2`
            - Action: `None`
        - Hard:
            - Bounce count: `1`
            - Action: `Blocklist`
        - Complaint:
            - Bounce count: `1`
            - Action: `Blocklist`
    - Enable bounce webhooks: `Enabled`
    - Enable SES: `Enabled`
    - Allowed SNS topic ARNs: enter the ARN of the SNS topic you create below (one per line). SES notifications from other topics are rejected. This also applies to SES inbound "Received" notifications.
2. In the AWS console, go to [Simple Notification Service](https://console.aws.amazon.com/sns/) and create a new topic with the following settings:
    - Type: `Standard`
    - Name: `ses-bounces` (or any other name)
3. Create a new subscription to that topic with the following settings:
    - Protocol: `HTTPS`
    - Endpoint: `https://listpocket.yoursite.com/webhooks/service/ses`
    - Enable raw message delivery: `Disabled` (unchecked)
4. SES will then make a request to your List Pocket instance to confirm the subscription. After a page refresh, the subscription should have a status of "Confirmed". If not, your endpoint may be incorrect or not publicly accessible.
5. In the AWS console, go to [Simple Email Service](https://console.aws.amazon.com/ses/) and click "Identities" in the left sidebar.
6. Click your domain and go to the "Notifications" tab.
7. Next to "Feedback notifications", click "Edit".
8. For both "Bounce feedback" and "Complaint feedback", use the following settings:
    - SNS topic: `ses-bounces` (or whatever you named it)
    - Include original email headers: `Enabled` (checked)
9. Repeat steps 6-8 for any `Email address` identities you send from using List Pocket.
10. Bounce processing should now be working. You can test it with [SES simulator addresses](https://docs.aws.amazon.com/ses/latest/dg/send-an-email-from-console.html#send-email-simulator). Add them as subscribers, send them campaign previews, and ensure that the appropriate action was taken after the configured bounce count was reached.
    - Soft bounce: `ooto@simulator.amazonses.com`
    - Hard bounce: `bounce@simulator.amazonses.com`
    - Complaint: `complaint@simulator.amazonses.com`
11. You can optionally [disable email feedback forwarding](https://docs.aws.amazon.com/ses/latest/dg/monitor-sending-activity-using-notifications-email.html#monitor-sending-activity-using-notifications-email-disabling).

## Exporting bounces

Bounces can be exported via the JSON API:

```shell
curl -H "Authorization: Bearer $LISTPOCKET_TOKEN" 'http://localhost:9000/mailapi/bounces'
```

Or by querying the SQLite database directly. PocketBase uses `created`/`updated` columns and stores relation fields as subscriber/campaign record IDs:

```sql
SELECT bounces.created,
    bounces.subscriber_id,
    subscribers.uuid AS subscriber_uuid,
    subscribers.email AS email
FROM bounces
LEFT JOIN subscribers ON (subscribers.id = bounces.subscriber_id)
ORDER BY bounces.created DESC LIMIT 1000;
```
