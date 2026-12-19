# API / Bounces

The authenticated bounce creation webhook is `POST /mailapi/webhooks/bounce`; see [Bounce processing](../bounces.md#webhook-api). This page covers listing and managing recorded bounces.

| Method | Endpoint                                                | Description                                    |
| ------ | ------------------------------------------------------- | ---------------------------------------------- |
| GET    | [/mailapi/bounces](#get-mailapibounces)                         | Retrieve bounce records.                       |
| GET    | [/mailapi/bounces/{id}](#get-mailapibouncesid)                  | Retrieve a specific bounce record.             |
| DELETE | [/mailapi/bounces](#delete-mailapibounces)                      | Delete all or multiple bounce records.         |
| DELETE | [/mailapi/bounces/{id}](#delete-mailapibouncesid)               | Delete a specific bounce record.               |

______________________________________________________________________

#### GET /mailapi/bounces

Retrieve the bounce records. Requires `bounces:get`.

##### Parameters

| Name        | Type   | Required | Description                                                                 |
| :---------- | :----- | :------- | :-------------------------------------------------------------------------- |
| campaign_id | string |          | Campaign record id to filter bounces for.                                   |
| type        | string |          | Filter by bounce type: `hard`, `soft`, or `complaint`.                       |
| source      | string |          | Filter by bounce source.                                                     |
| page        | number |          | Page number for pagination.                                                 |
| per_page    | number |          | Results per page. Set as `all` to return all results.                       |
| order_by    | string |          | Sort field: `email`, `campaign_name`, `source`, `created_at`, or `type`.     |
| order       | string |          | Sort order: `asc` or `desc`.                                                 |

##### Example Request

```shell
curl -H "Authorization: Bearer $LISTPOCKET_TOKEN" -X GET \
  'http://localhost:9000/mailapi/bounces?campaign_id=camp1xyz01&source=demo&order_by=created_at&order=asc&page=1&per_page=2'
```

##### Example Response

```json
{
  "data": {
    "results": [
      {
        "id": "bounce839971",
        "type": "hard",
        "source": "demo",
        "meta": {
          "some": "parameter"
        },
        "created_at": "2024-08-20T23:54:22.851858Z",
        "email": "gilles.deleuze@example.app",
        "subscriber_uuid": "32ca1f3e-1a1d-42e1-af04-df0757f420f3",
        "subscriber_id": "sub60xyz001",
        "campaign": {
          "id": "camp1xyz01",
          "name": "Test campaign"
        }
      },
      {
        "id": "bounce839725",
        "type": "hard",
        "source": "demo",
        "meta": {
          "some": "parameter"
        },
        "created_at": "2024-08-20T22:46:36.393547Z",
        "email": "gottfried.leibniz@example.app",
        "subscriber_uuid": "5911d3f4-2346-4bfc-aad2-eb319ab0e879",
        "subscriber_id": "sub13xyz001",
        "campaign": {
          "id": "camp1xyz01",
          "name": "Test campaign"
        }
      }
    ],
    "query": "",
    "total": 528,
    "per_page": 2,
    "page": 1
  }
}
```

#### GET /mailapi/bounces/{id}

Retrieve a specific bounce record by record id.

```shell
curl -H "Authorization: Bearer $LISTPOCKET_TOKEN" 'http://localhost:9000/mailapi/bounces/bounce840965'
```

______________________________________________________________________

#### DELETE /mailapi/bounces

Delete all bounces or multiple selected bounce records. Requires `bounces:manage`.

##### Parameters

| Name | Type     | Required | Description                                                          |
| :--- | :------- | :------- | :------------------------------------------------------------------- |
| all  | bool     | Yes      | Set to `true` to delete all bounces.                                 |
| id   | []string |          | Bounce record ids to delete when `all` is not `true`. Repeat the key. |

##### Example Request (all)

```shell
curl -H "Authorization: Bearer $LISTPOCKET_TOKEN" -X DELETE 'http://localhost:9000/mailapi/bounces?all=true'
```

##### Example Request (selected)

```shell
curl -H "Authorization: Bearer $LISTPOCKET_TOKEN" -X DELETE \
  'http://localhost:9000/mailapi/bounces?id=bounce840965&id=bounce840168&id=bounce840879'
```

##### Example Response

```json
{
    "data": true
}
```

______________________________________________________________________

#### DELETE /mailapi/bounces/{id}

Delete a specific bounce record by record id.

##### Example Request

```shell
curl -H "Authorization: Bearer $LISTPOCKET_TOKEN" -X DELETE 'http://localhost:9000/mailapi/bounces/bounce840965'
```

##### Example Response

```json
{
    "data": true
}
```
