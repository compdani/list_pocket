# API / Templates

| Method | Endpoint                                                                      | Description                    |
|:-------|:------------------------------------------------------------------------------|:-------------------------------|
| GET    | [/mailapi/templates](#get-mailapitemplates)                                           | Retrieve all templates         |
| GET    | [/mailapi/templates/{id}](#get-mailapitemplatesid)                  | Retrieve a template            |
| GET    | [/mailapi/templates/{id}/preview](#get-mailapitemplatesidpreview)   | Retrieve template HTML preview |
| POST   | [/mailapi/templates](#post-mailapitemplates)                                          | Create a template              |
| POST   | /mailapi/templates/preview                                                        | Render and preview a template  |
| PUT    | [/mailapi/templates/{id}](#put-mailapitemplatesid)                  | Update a template              |
| PUT    | [/mailapi/templates/{id}/default](#put-mailapitemplatesiddefault)   | Set default template           |
| DELETE | [/mailapi/templates/{id}](#delete-mailapitemplatesid)               | Delete a template              |

______________________________________________________________________

#### GET /mailapi/templates

Retrieve all templates.

##### Example Request

```shell
curl -H "Authorization: Bearer $LISTPOCKET_TOKEN" -X GET 'http://localhost:9000/mailapi/templates'
```

##### Example Response

```json
{
    "data": [
        {
            "id": 1,
            "created_at": "2020-03-14T17:36:41.288578+01:00",
            "updated_at": "2020-03-14T17:36:41.288578+01:00",
            "name": "Default template",
            "body": "{{ template \"content\" . }}",
            "body_source": null,
            "type": "campaign",
            "is_default": true
        }
    ]
}
```

______________________________________________________________________

#### GET /mailapi/templates/{id}

Retrieve a specific template.

##### Parameters

| Name        | Type      | Required | Description                    |
|:------------|:----------|:---------|:-------------------------------|
| id | number    | Yes      | ID of the template to retrieve |

##### Example Request

```shell
curl -H "Authorization: Bearer $LISTPOCKET_TOKEN" -X GET 'http://localhost:9000/mailapi/templates/1'
```

##### Example Response

```json
{
    "data": {
        "id": 1,
        "created_at": "2020-03-14T17:36:41.288578+01:00",
        "updated_at": "2020-03-14T17:36:41.288578+01:00",
        "name": "Default template",
        "body": "{{ template \"content\" . }}",
        "body_source": null,
        "type": "campaign",
        "is_default": true
    }
}
```

______________________________________________________________________

#### GET /mailapi/templates/{id}/preview

Retrieve the HTML preview of a template.

##### Parameters

| Name        | Type      | Required | Description                   |
|:------------|:----------|:---------|:------------------------------|
| id | number    | Yes      | ID of the template to preview |

##### Example Request

```shell
curl -H "Authorization: Bearer $LISTPOCKET_TOKEN" -X GET 'http://localhost:9000/mailapi/templates/1/preview'
```

##### Example Response

```html
<p>Hi there</p>
<p>Lorem ipsum dolor sit amet, consectetur adipiscing elit. Duis et elit ac elit sollicitudin condimentum non a magna.
	Sed tempor mauris in facilisis vehicula. Aenean nisl urna, accumsan ac tincidunt vitae, interdum cursus massa.
	Interdum et malesuada fames ac ante ipsum primis in faucibus. Aliquam varius turpis et turpis lacinia placerat.
	Aenean id ligula a orci lacinia blandit at eu felis. Phasellus vel lobortis lacus. Suspendisse leo elit, luctus sed
	erat ut, venenatis fermentum ipsum. Donec bibendum neque quis.</p>

<h3>Sub heading</h3>
<p>Nam luctus dui non placerat mattis. Morbi non accumsan orci, vel interdum urna. Duis faucibus id nunc ut euismod.
	Curabitur et eros id erat feugiat fringilla in eget neque. Aliquam accumsan cursus eros sed faucibus.</p>

<p>Here is a link to <a href="https://github.com/compdani/list_pocket" target="_blank">List Pocket</a>.</p>
```

______________________________________________________________________

#### POST /mailapi/templates

Create a template.

##### Parameters

| Name        | Type   | Required | Description                                                                   |
|:------------|:-------|:---------|:------------------------------------------------------------------------------|
| name        | string | Yes      | Name of the template                                                          |
| type        | string | Yes      | Type of the template (`campaign`, `campaign_visual`, or `tx`)                 |
| subject     | string |          | Subject line for the template (only for `tx`)                                 |
| body_source | string |          | If type is `campaign_visual`, the JSON source for the email-builder tempalate |
| body        | string | Yes      | HTML body of the template                                                     |

##### Example Request

```shell
curl -H "Authorization: Bearer $LISTPOCKET_TOKEN" -X POST 'http://localhost:9000/mailapi/templates' \
-H 'Content-Type: application/json' \
-d '{
    "name": "New template",
    "type": "campaign",
    "subject": "Your Weekly Newsletter",
    "body": "<h1>Header</h1><p>Content goes here</p>"
}'
```

##### Example Response

```json
{
    "data": [
        {
            "id": 1,
            "created_at": "2020-03-14T17:36:41.288578+01:00",
            "updated_at": "2020-03-14T17:36:41.288578+01:00",
            "name": "Default template",
            "body": "{{ template \"content\" . }}",
            "body_source": null,
            "type": "campaign",
            "is_default": true
        }
    ]
}
```

______________________________________________________________________

#### PUT /mailapi/templates/{id}

Update a template.

> Refer to parameters from [POST /mailapi/templates](#post-mailapitemplates)

______________________________________________________________________

#### PUT /mailapi/templates/{id}/default

Set a template as the default.

##### Parameters

| Name        | Type      | Required | Description                          |
|:------------|:----------|:---------|:-------------------------------------|
| id | number    | Yes      | ID of the template to set as default |

##### Example Request

```shell
curl -H "Authorization: Bearer $LISTPOCKET_TOKEN" -X PUT 'http://localhost:9000/mailapi/templates/1/default'
```

##### Example Response

```json
{
    "data": {
        "id": 1,
        "created_at": "2020-03-14T17:36:41.288578+01:00",
        "updated_at": "2020-03-14T17:36:41.288578+01:00",
        "name": "Default template",
        "body": "{{ template \"content\" . }}",
        "body_source": null,
        "type": "campaign",
        "is_default": true
    }
}
```

______________________________________________________________________

#### DELETE /mailapi/templates/{id}

Delete a template.

##### Parameters

| Name        | Type      | Required | Description                  |
|:------------|:----------|:---------|:-----------------------------|
| id | number    | Yes      | ID of the template to delete |

##### Example Request

```shell
curl -H "Authorization: Bearer $LISTPOCKET_TOKEN" -X DELETE 'http://localhost:9000/mailapi/templates/35'
```

##### Example Response

```json
{
    "data": true
}
```
