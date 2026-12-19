# API / Transactional

| Method | Endpoint | Description                 |
| :----- | :------- | :-------------------------- |
| GET    | /mailapi/tx | List transactional message records (requires `tx:get`). |
| GET    | /mailapi/tx/{id} | Retrieve one transactional message record. |
| POST   | /mailapi/tx  | Send transactional messages |

______________________________________________________________________

#### POST /mailapi/tx

Allows sending transactional messages to one or more subscribers via a preconfigured transactional template.

##### Parameters

| Name              | Type       | Required | Description                                                                |
| :---------------- | :--------- | :------- | :------------------------------------------------------------------------- |
| subscriber_email  | string     |          | Email of the subscriber. Can substitute with `subscriber_record_ids` / deprecated `subscriber_id`.              |
| subscriber_id     | number     |          | Deprecated integer rowid. Prefer `subscriber_record_ids`.                    |
| subscriber_emails | string\[\] |          | Multiple subscriber emails as alternative to `subscriber_email`.           |
| subscriber_ids    | number\[\] |          | Deprecated integer rowids. Prefer `subscriber_record_ids`.              |
| subscriber_record_ids | string\[\] |          | PocketBase subscriber record IDs (preferred over `subscriber_ids`).              |
| subscriber_mode   | string     |          | Subscriber lookup mode: `default`, `fallback`, or `external`               |
| template_id       | number     | Yes      | Legacy integer row ID of the transactional template. (Template APIs and campaign templates use PocketBase record IDs.) |
| from_email        | string     |          | Optional sender email. The `email` messenger routes by mailbox, then domain, then default pool.                                                     |
| subject           | string     |          | Optional subject. If empty, the subject defined on the template is used    |
| data              | JSON       |          | Optional nested JSON map. Available in the template as `{{ .Tx.Data.* }}`. |
| headers           | JSON\[\]   |          | Optional array of email headers.                                           |
| messenger         | string     |          | Messenger to send the message. Default is `email`.                         |
| content_type      | string     |          | Email format options include `html`, `markdown`, and `plain`.              |
| preheader         | string     |          | Optional inbox preview text auto-injected for HTML messages.                |

##### Subscriber modes

The `subscriber_mode` parameter controls how the recipients (subscribers or non-subscriber recipients) are resolved.

| Mode       | Description                                                                                                                                                                                                                                                                    |
| :--------- | :----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `default`  | Recipients must exist as subscribers in the database. Pass either `subscriber_emails` or `subscriber_record_ids` (or deprecated `subscriber_ids`).                                                                                                                                                                     |
| `fallback` | Only accepts `subscriber_emails` and looks up subscribers in the database. If not found, sends the message to the e-mail anyway. In the template, apart from `{{ .Subscriber.Email }}`, other subscriber fields such as `.Name`. will be empty. Use `{{ Tx.Data.* }}` instead. |
| `external` | Sends to the given `subscriber_emails` without subscriber lookup in the database. In the template, apart from `{{ .Subscriber.Email }}`, other subscriber fields such as `.Name`. will be empty. Use `{{ Tx.Data.* }}` instead.                                                |

##### Example

```shell
curl -H "Authorization: Bearer $LISTPOCKET_TOKEN" "http://localhost:9000/mailapi/tx" -X POST \
     -H 'Content-Type: application/json; charset=utf-8' \
     --data-binary @- << EOF
    {
        "subscriber_email": "user@test.com",
        "template_id": 2,
        "data": {"order_id": "1234", "date": "2022-07-30", "items": [1, 2, 3]},
        "content_type": "html"
    }
EOF
```

##### Example response

```json
{
    "data": true
}
```

##### Example with external mode

Send to arbitrary email addresses without requiring them to be subscribers:

```shell
curl -H "Authorization: Bearer $LISTPOCKET_TOKEN" "http://localhost:9000/mailapi/tx" -X POST \
     -H 'Content-Type: application/json; charset=utf-8' \
     --data-binary @- << EOF
    {
        "subscriber_mode": "external",
        "subscriber_emails": ["recipient@example.com"],
        "template_id": 2,
        "data": {"name": "John", "order_id": "1234"},
        "content_type": "html"
    }
EOF
```

In the template, use `{{ .Tx.Data.name }}`, `{{ .Tx.Data.order_id }}`, etc. to access the data.

______________________________________________________________________

#### File Attachments

To include file attachments in a transactional message, use the `multipart/form-data` Content-Type. Use `data` param for the parameters described above as a JSON object. Include any number of attachments via the `file` param.

```shell
curl -H "Authorization: Bearer $LISTPOCKET_TOKEN" "http://localhost:9000/mailapi/tx" -X POST \
-F 'data=\"{
    \"subscriber_email\": \"user@test.com\",
    \"template_id\": 4
}"' \
-F 'file=@"/path/to/attachment.pdf"' \
-F 'file=@"/path/to/attachment2.pdf"'
```
