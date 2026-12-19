# API / Campaigns

| Method | Endpoint                                                                    | Description                               |
| :----- | :-------------------------------------------------------------------------- | :---------------------------------------- |
| GET    | [/mailapi/campaigns](#get-mailapicampaigns)                                         | Retrieve all campaigns.                   |
| GET    | [/mailapi/campaigns/{id}](#get-mailapicampaignsid)                | Retrieve a specific campaign.             |
| GET    | [/mailapi/campaigns/{id}/preview](#get-mailapicampaignsidpreview) | Retrieve preview of a campaign.           |
| GET    | [/mailapi/campaigns/running/stats](#get-mailapicampaignsrunningstats)               | Retrieve stats for running campaigns.    |
| GET    | [/mailapi/campaigns/analytics/{type}](#get-mailapicampaignsanalyticstype)           | Retrieve view counts for a  campaign.     |
| POST | [`/mailapi/campaigns/draft-preview`](#post-mailapicampaignsdraft-preview) | Render an unsaved email. |
| POST | [`/mailapi/campaigns/audience`](#post-mailapicampaignsaudience) | Count or inspect eligible recipients. |
| GET, POST | [`/mailapi/campaign-reviews/{id}`](#campaign-reviews) | Read feedback or review a saved draft. |
| GET, POST | `/mailapi/campaigns/{id}/conversions` | Record or read attributed campaign conversions. |
| POST   | [/mailapi/campaigns](#post-mailapicampaigns)                                        | Create a new campaign.                    |
| POST   | [/mailapi/campaigns/{id}/test](#post-mailapicampaignsidtest)      | Test campaign with arbitrary subscribers. |
| PUT    | [/mailapi/campaigns/{id}](#put-mailapicampaignsid)                | Update a campaign.                        |
| PUT    | [/mailapi/campaigns/{id}/status](#put-mailapicampaignsidstatus)   | Change status of a campaign.              |
| PUT    | [/mailapi/campaigns/{id}/archive](#put-mailapicampaignsidarchive) | Publish campaign to public archive.       |
| DELETE | [/mailapi/campaigns/{id}](#delete-mailapicampaignsid)             | Delete a campaign.                        |
| DELETE | [/mailapi/campaigns](#delete-mailapicampaigns)                                      | Delete multiple campaigns.                |

____________________________________________________________________________________________________________________________________

#### GET /mailapi/campaigns

Retrieve all campaigns.

##### Example Request

```shell
 curl -H "Authorization: Bearer $LISTPOCKET_TOKEN" -X GET 'http://localhost:9000/mailapi/campaigns?page=1&per_page=100'
```

##### Parameters

| Name     | Type     | Required | Description                                                              |
| :------- | :------- | :------- | :----------------------------------------------------------------------- |
| order    | string   |          | Sorting order: ASC for ascending, DESC for descending.                   |
| order_by | string   |          | Result sorting field. Options: name, status, created_at, updated_at.     |
| folder   | string   |          | Filter by campaign library folder.                                       |
| favorites | boolean |          | When true, return campaigns marked as favorites.                         |
| query    | string   |          | String to filter by campaign name and subject (fulltext and substring). |
| status   | []string |          | Status to filter campaigns. Repeat in the query for multiple values.     |
| tags     | []string |          | Tags to filter campaigns. Repeat in the query for multiple values.       |
| page     | number   |          | Page number for paginated results.                                       |
| per_page | number   |          | Results per page. Set as 'all' for all results.                          |
| no_body  | boolean  |          | When set to true, returns response without body content.                 |

##### Example Response

```json
{
    "data": {
        "results": [
            {
                "id": "camp1xyz01",
                "created_at": "2020-03-14T17:36:41.29451+01:00",
                "updated_at": "2020-03-14T17:36:41.29451+01:00",
                "views": 0,
                "clicks": 0,
                "lists": [
                    {
                        "id": "camp1xyz01",
                        "name": "Default list"
                    }
                ],
                "started_at": null,
                "to_send": 0,
                "sent": 0,
                "uuid": "57702beb-6fae-4355-a324-c2fd5b59a549",
                "type": "regular",
                "name": "Test campaign",
                "subject": "Welcome to List Pocket",
                "from_email": "No Reply <noreply@yoursite.com>",
                "body": "<h3>Hi {{ .Subscriber.FirstName }}!</h3>\n\t\t\tThis is a test e-mail campaign. Your second name is {{ .Subscriber.LastName }} and you are from {{ .Subscriber.Attribs.city }}.",
                "body_source": null,
                "send_at": "2020-03-15T17:36:41.293233+01:00",
                "status": "draft",
                "content_type": "richtext",
                "tags": [
                    "test-campaign"
                ],
                "template_id": "tpl1xyz001",
                "messenger": "email"
            }
        ],
        "query": "",
        "total": 1,
        "per_page": 20,
        "page": 1
    }
}
```

______________________________________________________________________

#### GET /mailapi/campaigns/{id}

Retrieve a specific campaign.

##### Parameters

| Name        | Type    | Required | Description                                              |
| :---------- | :------ | :------- | :------------------------------------------------------- |
| id | string  | Yes      | PocketBase campaign record ID.                                             |
| no_body     | boolean |          | When set to true, returns response without body content. |

##### Example Request

```shell
curl -H "Authorization: Bearer $LISTPOCKET_TOKEN" -X GET 'http://localhost:9000/mailapi/campaigns/camp1xyz01'
```

##### Example Response

```json
{
    "data": {
        "id": "camp1xyz01",
        "created_at": "2020-03-14T17:36:41.29451+01:00",
        "updated_at": "2020-03-14T17:36:41.29451+01:00",
        "views": 0,
        "clicks": 0,
        "lists": [
            {
                "id": "camp1xyz01",
                "name": "Default list"
            }
        ],
        "started_at": null,
        "to_send": 0,
        "sent": 0,
        "uuid": "57702beb-6fae-4355-a324-c2fd5b59a549",
        "type": "regular",
        "name": "Test campaign",
        "subject": "Welcome to List Pocket",
        "from_email": "No Reply <noreply@yoursite.com>",
        "body": "<h3>Hi {{ .Subscriber.FirstName }}!</h3>\n\t\t\tThis is a test e-mail campaign. Your second name is {{ .Subscriber.LastName }} and you are from {{ .Subscriber.Attribs.city }}.",
        "body_source": null,
        "send_at": "2020-03-15T17:36:41.293233+01:00",
        "status": "draft",
        "content_type": "richtext",
        "tags": [
            "test-campaign"
        ],
        "template_id": "tpl1xyz001",
        "messenger": "email"
    }
}
```

______________________________________________________________________

#### GET /mailapi/campaigns/{id}/preview

Preview a specific campaign.

##### Parameters

| Name        | Type   | Required | Description             |
| :---------- | :----- | :------- | :---------------------- |
| id | string | Yes      | Campaign ID to preview. |

##### Example Request

```shell
curl -H "Authorization: Bearer $LISTPOCKET_TOKEN" -X GET 'http://localhost:9000/mailapi/campaigns/camp1xyz01/preview'
```

##### Example Response

```html
<h3>Hi John!</h3>
This is a test e-mail campaign. Your second name is Doe and you are from Bengaluru.
```

______________________________________________________________________

#### GET /mailapi/campaigns/running/stats

Retrieve stats for running campaigns.

##### Example Request

```shell
curl -H "Authorization: Bearer $LISTPOCKET_TOKEN" -X GET 'http://localhost:9000/mailapi/campaigns/running/stats'
```

##### Example Response

```json
{
    "data": []
}
```

______________________________________________________________________

#### GET /mailapi/campaigns/analytics/{type}

Retrieve stats for running campaigns.

##### Parameters

| Name | Type       | Required | Description                                   |
| :--- | :--------- | :------- | :-------------------------------------------- |
| id   | string\[\] | Yes      | Campaign record IDs to get stats for.                |
| type | string     | Yes      | Analytics type: views, links, clicks, bounces |
| from | string     | Yes      | Start value of date range.                    |
| to   | string     | Yes      | End value of date range.                      |


##### Example Request

```shell
curl -H "Authorization: Bearer $LISTPOCKET_TOKEN" -X GET 'http://localhost:9000/mailapi/campaigns/analytics/views?id=camp1xyz01&from=2024-08-04&to=2024-08-12'
```

##### Example Response

```json
{
  "data": [
    {
      "campaign_id": "camp1xyz01",
      "count": 10,
      "timestamp": "2024-08-04T00:00:00Z"
    },
    {
      "campaign_id": "camp1xyz01",
      "count": 14,
      "timestamp": "2024-08-08T00:00:00Z"
    },
    {
      "campaign_id": "camp1xyz01",
      "count": 20,
      "timestamp": "2024-08-09T00:00:00Z"
    },
    {
      "campaign_id": "camp1xyz01",
      "count": 21,
      "timestamp": "2024-08-10T00:00:00Z"
    },
    {
      "campaign_id": "camp1xyz01",
      "count": 21,
      "timestamp": "2024-08-11T00:00:00Z"
    }
  ]
}
```

##### Example Request

```shell
curl -H "Authorization: Bearer $LISTPOCKET_TOKEN" -X GET 'http://localhost:9000/mailapi/campaigns/analytics/links?id=camp1xyz01&from=2024-08-04T18%3A30%3A00.624Z&to=2024-08-12T18%3A29%3A00.624Z'
```

##### Example Response

```json
{
  "data": [
    {
      "url": "https://freethebears.org",
      "count": 294
    },
    {
      "url": "https://calmcode.io",
      "count": 278
    },
    {
      "url": "https://climate.nasa.gov",
      "count": 261
    },
    {
      "url": "https://www.storybreathing.com",
      "count": 260
    }
  ]
}
```

______________________________________________________________________

#### POST /mailapi/campaigns/draft-preview

Render an email against a sample subscriber without saving a campaign or sending mail.
The response contains HTML in `data.html`. Supply an email wrapper record ID in
`template_id` to preview the layout. A template that cannot wrap an email returns HTTP 400.
Preview tracking uses dummy identifiers.

```shell
curl -H "Authorization: Bearer $LISTPOCKET_TOKEN" -H 'Content-Type: application/json' \
  http://localhost:9000/mailapi/campaigns/draft-preview \
  -d '{"subject":"Welcome","preheader":"Start here","content_type":"html","body":"<p>Thanks for joining!</p>"}'
```

#### POST /mailapi/campaigns/audience

Use the same targeting fields as the campaign. The response gives the current estimate in
`data.count`. Membership and eligibility can change before delivery.

```shell
curl -H "Authorization: Bearer $LISTPOCKET_TOKEN" -H 'Content-Type: application/json' \
  http://localhost:9000/mailapi/campaigns/audience \
  -d '{"type":"regular","messenger":"email","list_record_ids":["list1xyz01"],"include_tags":["members"],"exclude_tags":["staff"]}'
```

- Add `"preview":{"page":1,"search":"alex"}` to get `data.results` and `data.has_more` instead of a count. Recipient previews require subscriber read access and support email and SMS.
- For content checks, omit `preview` and pass `review` with the subject, body, content type and optional template ID. Inspect `data.checks` for rendering errors, invalid links, missing image descriptions and unsubscribe information.

#### Campaign reviews

GET `/mailapi/campaign-reviews/{id}` returns `data.review` and a history in `data.events`.
POST to the same URL to add a comment or change the review state. These operations require
campaign management access. A review request applies to a saved draft.

```json
{"action":"request","required":true,"updated":"2026-04-01T12:00:00Z","revision":0}
```

Copy `updated` from the campaign's `updated_at` and `revision` from `data.review.revision`.
If either has changed, reload both records and inspect the draft before retrying.
A different teammate with send permission can `approve` or request `changes` while the review
is pending. Both `changes` and `comment` require a nonempty `comment` of up to 2,000 characters.
A standalone `comment` needs neither version field.

#### POST /mailapi/campaigns

Create a new campaign.

For a regular campaign, provide list record IDs, subscriber include tags, or both.
With only `include_tags`, saving records all active lists you can access at that time.
Subscribers must be eligible on at least one of those lists and receive at most one copy.
An unsubscribe applies to all recorded lists for that channel. Opt-in campaigns require explicit lists.

##### Parameters

| Name         | Type       | Required | Description                                                                                                            |
| :----------- | :--------- | :------- | :--------------------------------------------------------------------------------------------------------------------- |
| name         | string     | Yes      | Campaign name.                                                                                                         |
| subject      | string     | Yes      | Campaign email subject.                                                                                                |
| list_record_ids | string\[\] | Conditional | Restrict delivery to these lists. |
| include_tags | string\[\] | Conditional | Match any of these subscriber tags. |
| exclude_tags | string\[\] | | Skip subscribers matching any of these tags. |
| from_email   | string     |          | Sender mailbox or campaign template expression. The rendered mailbox determines SMTP routing with `email`.                                      |
| type         | string     | Yes      | Campaign type: 'regular' or 'optin'.                                                                                   |
| content_type | string     | Yes      | Content type: 'richtext', 'html', 'markdown', 'plain', 'visual'.                                                       |
| body         | string     | Yes      | Content body of campaign.                                                                                              |
| body_source  | string     |          | If content_type is `visual`, the JSON block source of the body.                                                        |
| altbody      | string     |          | Alternate plain text body for HTML (and richtext) emails.                                                              |
| send_at      | string     |          | Timestamp to schedule campaign. Format: 'YYYY-MM-DDTHH:MM:SSZ'.                                                        |
| messenger    | string     |          | 'email' or a custom messenger defined in settings. Defaults to 'email' if not provided.                                |
| template_id  | string     |          | Template ID to use. Defaults to default template if not provided.                                                      |
| tags         | string\[\] |          | Tags to mark campaign.                                                                                                 |
| headers      | JSON       |          | Key-value pairs to send as SMTP headers. Example: \[{"x-custom-header": "value"}\].                                    |
| attribs      | JSON       |          | Optional template attributes. Set `{"embed_images": true}` to embed uploaded images when sending HTML email. |

##### Example request

```shell
curl -H "Authorization: Bearer $LISTPOCKET_TOKEN" 'http://localhost:9000/mailapi/campaigns' -X POST -H 'Content-Type: application/json;charset=utf-8' --data-raw '{"name":"Test campaign","subject":"Hello, world","lists":[],"list_record_ids":["list1xyz01"],"from_email":"listpocket <noreply@listpocket.yoursite.com>","content_type":"richtext","messenger":"email","type":"regular","tags":["test"],"body":"<p>Hello!</p>","template_id":"tpl1xyz001"}'
```

##### Example response

```json
{
    "data": {
        "id": "camp1xyz01",
        "created_at": "2021-12-27T11:50:23.333485Z",
        "updated_at": "2021-12-27T11:50:23.333485Z",
        "views": 0,
        "clicks": 0,
        "bounces": 0,
        "lists": [{
            "id": "camp1xyz01",
            "name": "Default list"
        }],
        "started_at": null,
        "to_send": 1,
        "sent": 0,
        "uuid": "90c889cc-3728-4064-bbcb-5c1c446633b3",
        "type": "regular",
        "name": "Test campaign",
        "subject": "Hello, world",
        "from_email": "listpocket \u003cnoreply@listpocket.yoursite.com\u003e",
        "body": "",
        "body_source": null,
        "altbody": null,
        "send_at": null,
        "status": "draft",
        "content_type": "richtext",
        "tags": ["test"],
        "template_id": "tpl1xyz001",
        "messenger": "email",
        "headers": {},
        "attribs": {}
    }
}
```

______________________________________________________________________

#### POST /mailapi/campaigns/{id}/test

Test campaign with arbitrary subscribers.

Use the same parameters in [POST /mailapi/campaigns](#post-mailapicampaigns) in addition to the below parameters.

##### Parameters

| Name        | Type       | Required | Description                                        |
| :---------- | :--------- | :------- | :------------------------------------------------- |
| subscribers | string\[\] | Yes      | List of subscriber e-mails to send the message to. |

______________________________________________________________________

#### PUT /mailapi/campaigns/{id}

Update a specific campaign.

> Refer to parameters from [POST /mailapi/campaigns](#post-mailapicampaigns)

______________________________________________________________________

#### PUT /mailapi/campaigns/{id}/status

Change status of a campaign.

##### Parameters

| Name        | Type   | Required | Description                                                             |
| :---------- | :----- | :------- | :---------------------------------------------------------------------- |
| id | string | Yes      | Campaign ID to change status.                                           |
| status      | string | Yes      | New status for campaign: 'scheduled', 'running', 'paused', 'cancelled'. |

##### Note

> - Only 'scheduled' campaigns can change status to 'draft'.
> - Only 'draft' campaigns can change status to 'scheduled'.
> - Only 'paused' and 'draft' campaigns can start ('running' status).
> - Only 'running' campaigns can change status to 'cancelled' and 'paused'.

##### Example Request

```shell
curl -H "Authorization: Bearer $LISTPOCKET_TOKEN" -X PUT 'http://localhost:9000/mailapi/campaigns/camp1xyz01/status' \
--header 'Content-Type: application/json' \
--data-raw '{"status":"scheduled"}'
```

##### Example Response

```json
{
    "data": {
        "id": "camp1xyz01",
        "created_at": "2020-03-14T17:36:41.29451+01:00",
        "updated_at": "2020-04-08T19:35:17.331867+01:00",
        "views": 0,
        "clicks": 0,
        "lists": [
            {
                "id": "camp1xyz01",
                "name": "Default list"
            }
        ],
        "started_at": null,
        "to_send": 0,
        "sent": 0,
        "uuid": "57702beb-6fae-4355-a324-c2fd5b59a549",
        "type": "regular",
        "name": "Test campaign",
        "subject": "Welcome to List Pocket",
        "from_email": "No Reply <noreply@yoursite.com>",
        "body": "<h3>Hi {{ .Subscriber.FirstName }}!</h3>\n\t\t\tThis is a test e-mail campaign. Your second name is {{ .Subscriber.LastName }} and you are from {{ .Subscriber.Attribs.city }}.",
        "send_at": "2020-03-15T17:36:41.293233+01:00",
        "status": "scheduled",
        "content_type": "richtext",
        "tags": [
            "test-campaign"
        ],
        "template_id": "tpl1xyz001",
        "messenger": "email"
    }
}
```

______________________________________________________________________

#### PUT /mailapi/campaigns/{id}/archive

Publish campaign to public archive.

##### Parameters

| Name                | Type        | Required | Description                                                               |
| :------------------ | :---------- | :------- | :------------------------------------------------------------------------ |
| id                  | string      | Yes      | Campaign record ID to publish to public archive.                                 |
| archive             | bool        | Yes      | State of the public archive.                                              |
| archive_template_id | string      | No       | Archive template record ID.                                       |
| archive_meta        | JSON string | No       | Optional Metadata to use in campaign message or template.Eg: name, email. |
| archive_slug        | string      | No       | Name for page to be used in public archive URL                            |


##### Example Request

```shell

curl -H "Authorization: Bearer $LISTPOCKET_TOKEN" -X PUT 'http://localhost:9000/mailapi/campaigns/camp1xyz01/archive' \
--header 'Content-Type: application/json' \
--data-raw '{"archive":true,"archive_template_id":"tpl1xyz001","archive_meta":{},"archive_slug":"my-newsletter-old-edition"}'
```

##### Example Response

```json
{
  "data": {
    "archive": true,
    "archive_template_id": "tpl1xyz001",
    "archive_meta": {},
    "archive_slug": "my-newsletter-old-edition"
  }
}
```

______________________________________________________________________

#### DELETE /mailapi/campaigns/{id}

Delete a campaign.

##### Parameters

| Name        | Type   | Required | Description            |
| :---------- | :----- | :------- | :--------------------- |
| id | string | Yes      | Campaign ID to delete. |

##### Example Request

```shell
curl -H "Authorization: Bearer $LISTPOCKET_TOKEN" -X DELETE 'http://localhost:9000/mailapi/campaigns/camp1xyz01'
```

##### Example Response

```json
{
    "data": true
}
```

______________________________________________________________________

#### DELETE /mailapi/campaigns

Delete multiple campaigns by IDs or by a search query.

##### Parameters

| Name  | Type       | Required                      | Description                                                                 |
| :---- | :--------- | :---------------------------- | :-------------------------------------------------------------------------- |
| record_id | string\[\] | Yes (if `query` not provided) | One or more campaign record IDs to delete.                                         |
| query | string     | Yes (if `record_id` not provided)    | Fulltext search query to filter campaigns for deletion (same as GET query). |

##### Example Request (by IDs)

```shell
curl -H "Authorization: Bearer $LISTPOCKET_TOKEN" -X DELETE 'http://localhost:9000/mailapi/campaigns?record_id=camp10xyz0&record_id=camp11xyz0&record_id=camp12xyz0'
```

##### Example Request (by search query)

```shell
curl -H "Authorization: Bearer $LISTPOCKET_TOKEN" -X DELETE 'http://localhost:9000/mailapi/campaigns?query=test%20campaign'
```

##### Example Response

```json
{
    "data": true
}
```
