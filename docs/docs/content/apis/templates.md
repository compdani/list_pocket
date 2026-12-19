# API / Templates

Template **identifiers** in URLs and JSON are PocketBase record IDs (strings), not numeric SQLite rowids.

| Method | Endpoint | Description |
| ------ | -------- | ----------- |
| GET | [/mailapi/templates](#get-mailapitemplates) | Retrieve all templates. |
| GET | [/mailapi/templates/{id}](#get-mailapitemplatesid) | Retrieve a template. |
| GET | [/mailapi/templates/{id}/preview](#get-mailapitemplatesidpreview) | Render a template's HTML preview. |
| POST | [/mailapi/templates](#post-mailapitemplates) | Create a template. |
| POST | /mailapi/templates/preview | Render and preview a template body. |
| PUT | [/mailapi/templates/{id}](#put-mailapitemplatesid) | Update a template. |
| PUT | [/mailapi/templates/{id}/default](#put-mailapitemplatesiddefault) | Set the default template. |
| DELETE | [/mailapi/templates/{id}](#delete-mailapitemplatesid) | Delete a template. |

#### GET /mailapi/templates

Retrieve all templates. Pass `no_body=true` to omit template bodies.

```shell
curl -H "Authorization: Bearer $LISTPOCKET_TOKEN" -X GET 'http://localhost:9000/mailapi/templates'
```

```json
{
    "data": [
        {
            "id": "tpl1xyz001",
            "created_at": "2020-03-14T17:36:41.288578+01:00",
            "updated_at": "2020-03-14T17:36:41.288578+01:00",
            "name": "Default template",
            "subject": "",
            "body": "{{ template \"content\" . }}",
            "body_source": null,
            "type": "campaign",
            "is_default": true
        }
    ]
}
```

#### GET /mailapi/templates/{id}

Retrieve a specific template. Pass `no_body=true` to omit the body.

##### Parameters

| Name | Type | Required | Description |
| ---- | ---- | -------- | ----------- |
| id | string | Yes | PocketBase record ID of the template. |

```shell
curl -H "Authorization: Bearer $LISTPOCKET_TOKEN" -X GET 'http://localhost:9000/mailapi/templates/tpl1xyz001'
```

```json
{
    "data": {
        "id": "tpl1xyz001",
        "created_at": "2020-03-14T17:36:41.288578+01:00",
        "updated_at": "2020-03-14T17:36:41.288578+01:00",
        "name": "Default template",
        "subject": "",
        "body": "{{ template \"content\" . }}",
        "body_source": null,
        "type": "campaign",
        "is_default": true
    }
}
```

#### GET /mailapi/templates/{id}/preview

Render the HTML preview of a template.

```shell
curl -H "Authorization: Bearer $LISTPOCKET_TOKEN" -X GET 'http://localhost:9000/mailapi/templates/tpl1xyz001/preview'
```

Returns `text/html` containing the rendered preview.

#### POST /mailapi/templates

Create a template. Returns the created template object.

##### Parameters

| Name | Type | Required | Description |
| ---- | ---- | -------- | ----------- |
| name | string | Yes | Name of the template. |
| type | string | Yes | One of `campaign`, `campaign_visual`, `campaign_grapes_mjml`, `campaign_sms`, or `tx`. |
| subject | string | | Subject line for `tx` templates (may contain Go template expressions). |
| body_source | string | | JSON source string for `campaign_visual` or `campaign_grapes_mjml` templates. |
| body | string | Yes | HTML body of the template. Campaign templates must include `{{ template "content" . }}`. |
| channel | string | | Optional channel restriction for `campaign_sms` templates (for example `ch:telegram`); blank allows any. |

```shell
curl -H "Authorization: Bearer $LISTPOCKET_TOKEN" -X POST 'http://localhost:9000/mailapi/templates' \
-H 'Content-Type: application/json' \
-d '{
    "name": "New template",
    "type": "campaign",
    "body": "<h1>Header</h1>{{ template \"content\" . }}"
}'
```

```json
{
    "data": {
        "id": "tpl2xyz002",
        "created_at": "2020-03-14T17:36:41.288578+01:00",
        "updated_at": "2020-03-14T17:36:41.288578+01:00",
        "name": "New template",
        "subject": "",
        "body": "<h1>Header</h1>{{ template \"content\" . }}",
        "body_source": null,
        "type": "campaign",
        "is_default": false
    }
}
```

#### POST /mailapi/templates/preview

Render a template body without saving it. Send `application/x-www-form-urlencoded` with `template_type` and `body`. Returns `text/html`.

#### PUT /mailapi/templates/{id}

Update a template. Refer to the [POST /mailapi/templates](#post-mailapitemplates) parameters.

#### PUT /mailapi/templates/{id}/default

Set a campaign template as the default. Returns the full template list.

```shell
curl -H "Authorization: Bearer $LISTPOCKET_TOKEN" -X PUT 'http://localhost:9000/mailapi/templates/tpl1xyz001/default'
```

#### DELETE /mailapi/templates/{id}

Delete a template.

```shell
curl -H "Authorization: Bearer $LISTPOCKET_TOKEN" -X DELETE 'http://localhost:9000/mailapi/templates/tpl1xyz001'
```

```json
{
    "data": true
}
```
