# API / Lists

| Method | Endpoint                                        | Description               |
| :----- | :---------------------------------------------- | :------------------------ |
| GET    | [/mailapi/lists](#get-mailapilists)                     | Retrieve all lists.       |
| GET    | [/mailapi/public/lists](#get-mailapipubliclists)        | Retrieve public lists.    |
| GET    | [/mailapi/lists/{id}](#get-mailapilistsid)    | Retrieve a specific list. |
| POST   | [/mailapi/lists](#post-mailapilists)                    | Create a new list.        |
| PUT    | [/mailapi/lists/{id}](#put-mailapilistsid)    | Update a list.            |
| DELETE | [/mailapi/lists/{id}](#delete-mailapilistsid) | Delete a list.            |
| DELETE | [/mailapi/lists](#delete-mailapilists)                  | Delete multiple lists.    |

______________________________________________________________________

#### GET /mailapi/lists

Retrieve lists.

> **Note:** Lists with `status: archived` are hidden from list selectors in campaigns, public subscription forms, and roles by default. They can only be viewed by filtering with `status=archived` or by viewing all lists without a status filter.

##### Parameters

| Name     | Type     | Required | Description                                                                                        |
| :------- | :------- | :------- | :------------------------------------------------------------------------------------------------- |
| query    | string   |          | String for list name search.                                                                       |
| status   | string   |          | Status to filter lists. Options: active, archived. Defaults to showing all lists if not specified. |
| type     | string   |          | Type to filter lists: private, public.                                                             |
| optin    | string   |          | Opt-in type to filter lists: single, double.                                                       |
| minimal  | boolean  |          | If true, returns lists without subscriber counts (faster). Defaults to false.                      |
| tag      | []string |          | Tags to filter lists. Repeat in the query for multiple values.                                     |
| order_by | string   |          | Sort field. Options: name, status, created_at, updated_at.                                         |
| order    | string   |          | Sorting order. Options: ASC, DESC.                                                                 |
| page     | number   |          | Page number for pagination.                                                                        |
| per_page | number   |          | Results per page. Set to 'all' to return all results.                                              |

##### Example Request

```shell
# Get all lists
curl -H "Authorization: Bearer $LISTPOCKET_TOKEN" -X GET 'http://localhost:9000/mailapi/lists?page=1&per_page=100'

# Get only active lists
curl -H "Authorization: Bearer $LISTPOCKET_TOKEN" -X GET 'http://localhost:9000/mailapi/lists?status=active&per_page=100'

# Get archived lists with minimal data
curl -H "Authorization: Bearer $LISTPOCKET_TOKEN" -X GET 'http://localhost:9000/mailapi/lists?status=archived&minimal=true&per_page=all'
```

##### Example Response

```json
{
    "data": {
        "results": [
            {
                "id": "abc123xyz",
                "created_at": "2020-02-10T23:07:16.194843+01:00",
                "updated_at": "2020-03-06T22:32:01.118327+01:00",
                "uuid": "ce13e971-c2ed-4069-bd0c-240e9a9f56f9",
                "name": "Default list",
                "type": "public",
                "optin": "double",
                "status": "active",
                "tags": [
                    "test"
                ],
                "subscriber_count": 2
            },
            {
                "id": "def456uvw",
                "created_at": "2020-03-04T21:12:09.555013+01:00",
                "updated_at": "2020-03-06T22:34:46.405031+01:00",
                "uuid": "f20a2308-dfb5-4420-a56d-ecf0618a102d",
                "name": "get",
                "type": "private",
                "optin": "single",
                "status": "active",
                "tags": [],
                "subscriber_count": 0
            }
        ],
        "total": 5,
        "per_page": 20,
        "page": 1
    }
}
```

______________________________________________________________________

#### GET /mailapi/public/lists

Retrieve public lists with name and uuid to submit a subscription. This is an unauthenticated call to enable scripting to subscription form.

> **Note:** This endpoint only returns lists with `type: public` and `status: active`. Archived lists are never shown on public subscription forms.

##### Example Request

```shell
curl -X GET 'http://localhost:9000/mailapi/public/lists'
```

##### Example Response

```json
[
  {
    "uuid": "55e243af-80c6-4169-8d7f-bc571e0269e9",
    "name": "Opt-in list"
  }
]
```
______________________________________________________________________

#### GET /mailapi/lists/{id}

Retrieve a specific list.

##### Parameters

| Name    | Type   | Required | Description                 |
| :------ | :----- | :------- | :-------------------------- |
| id | string | Yes      | ID of the list to retrieve. |

##### Example Request

```shell
curl -H "Authorization: Bearer $LISTPOCKET_TOKEN" -X GET 'http://localhost:9000/mailapi/lists/ghi789rst'
```

##### Example Response

```json
{
    "data": {
        "id": "ghi789rst",
        "created_at": "2020-03-07T06:31:06.072483+01:00",
        "updated_at": "2020-03-07T06:31:06.072483+01:00",
        "uuid": "1bb246ab-7417-4cef-bddc-8fc8fc941d3a",
        "name": "Test list",
        "type": "public",
        "optin": "double",
        "status": "active",
        "tags": [],
        "subscriber_count": 0
    }
}
```

______________________________________________________________________

#### POST /mailapi/lists

Create a new list.

##### Parameters

| Name        | Type       | Required | Description                                                        |
| :---------- | :--------- | :------- | :----------------------------------------------------------------- |
| name        | string     | Yes      | Name of the new list.                                              |
| type        | string     | Yes      | Type of list. Options: private, public.                            |
| optin       | string     | Yes      | Opt-in type. Options: single, double.                              |
| status      | string     | No       | Status of the list. Options: active, archived. Defaults to active. |
| tags        | string\[\] |          | Associated tags for a list.                                        |
| description | string     | No       | Description of the new list.                                       |

##### Example Request

```shell
curl -H "Authorization: Bearer $LISTPOCKET_TOKEN" -X POST 'http://localhost:9000/mailapi/lists' \
-H 'Content-Type: application/json' \
--data-raw '{"name":"Test list","type":"public","optin":"single","status":"active","tags":[],"description":"This is a test list"}'
```

##### Example Response

```json
{
    "data": {
        "id": "ghi789rst",
        "created_at": "2020-03-07T06:31:06.072483+01:00",
        "updated_at": "2020-03-07T06:31:06.072483+01:00",
        "uuid": "1bb246ab-7417-4cef-bddc-8fc8fc941d3a",
        "name": "Test list",
        "type": "public",
        "optin": "single",
        "status": "active",
        "tags": [],
        "subscriber_count": 0,
        "description": "This is a test list"
    }
}
```

______________________________________________________________________

#### PUT /mailapi/lists/{id}

Update a list.

##### Parameters

| Name        | Type       | Required | Description                                    |
| :---------- | :--------- | :------- | :--------------------------------------------- |
| id          | string     | Yes      | ID of the list to update.                      |
| name        | string     |          | New name for the list.                         |
| type        | string     |          | Type of list. Options: private, public.        |
| optin       | string     |          | Opt-in type. Options: single, double.          |
| status      | string     |          | Status of the list. Options: active, archived. |
| tags        | string\[\] |          | Associated tags for the list.                  |
| description | string     |          | Description of the list.                       |

##### Example Request

```shell
curl -H "Authorization: Bearer $LISTPOCKET_TOKEN" -X PUT 'http://localhost:9000/mailapi/lists/ghi789rst' \
-H 'Content-Type: application/json' \
--data-raw '{"name":"modified test list","type":"private","optin":"single","status":"active"}'
```

##### Example Response

```json
{
    "data": {
        "id": "ghi789rst",
        "created_at": "2020-03-07T06:31:06.072483+01:00",
        "updated_at": "2020-03-07T06:52:15.208075+01:00",
        "uuid": "1bb246ab-7417-4cef-bddc-8fc8fc941d3a",
        "name": "modified test list",
        "type": "private",
        "optin": "single",
        "status": "active",
        "tags": [],
        "subscriber_count": 0,
        "description": "This is a test list"
    }
}
```

______________________________________________________________________

#### DELETE /mailapi/lists/{id}

Delete a specific list.

##### Parameters

| Name    | Type   | Required | Description               |
| :------ | :----- | :------- | :------------------------ |
| id | string | Yes      | ID of the list to delete. |

##### Example Request

```shell
curl -H "Authorization: Bearer $LISTPOCKET_TOKEN" -X DELETE 'http://localhost:9000/mailapi/lists/abc123xyz'
```

##### Example Response

```json
{
    "data": true
}
```

______________________________________________________________________

#### DELETE /mailapi/lists

Delete multiple lists by IDs or by a search query.

> **Note:** Users can only delete lists they have `manage` permission for. Any lists in the query that the user doesn't have permission to manage is ignored.

##### Parameters

| Name  | Type       | Required                      | Description                                                        |
| :---- | :--------- | :---------------------------- | :----------------------------------------------------------------- |
| record_id | string\[\] | Yes (if `query`/`all` not provided) | One or more list record IDs to delete. Repeat the query key.      |
| query | string     | Yes (if `record_id`/`all` not provided) | Search query to filter lists for deletion (same as the GET query). |
| all   | boolean    |                               | When `true`, delete all lists the user can manage.                 |

##### Example Request (by IDs)

```shell
curl -H "Authorization: Bearer $LISTPOCKET_TOKEN" -X DELETE 'http://localhost:9000/mailapi/lists?record_id=abc123xyz&record_id=def456uvw&record_id=ghi789rst'
```

##### Example Request (by search query)

```shell
curl -H "Authorization: Bearer $LISTPOCKET_TOKEN" -X DELETE 'http://localhost:9000/mailapi/lists?query=test%20list'
```

##### Example Response

```json
{
    "data": true
}
```
