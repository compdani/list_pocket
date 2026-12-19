# API / Import

| Method | Endpoint | Description |
| ------ | -------- | ----------- |
| GET | [/mailapi/import/subscribers](#get-mailapiimportsubscribers) | Retrieve import statistics. |
| GET | [/mailapi/import/subscribers/logs](#get-mailapiimportsubscriberslogs) | Retrieve import logs. |
| POST | [/mailapi/import/subscribers](#post-mailapiimportsubscribers) | Upload a file for bulk subscriber import. |
| DELETE | [/mailapi/import/subscribers](#delete-mailapiimportsubscribers) | Stop and remove an import. |

Requires the `subscribers:import` permission. Users with list-scoped access must select lists they can manage; blocklisting and overwriting user info require `lists:manage_all`.

#### GET /mailapi/import/subscribers

Retrieve the status of an ongoing import.

```shell
curl -H "Authorization: Bearer $LISTPOCKET_TOKEN" -X GET 'http://localhost:9000/mailapi/import/subscribers'
```

```json
{
    "data": {
        "name": "",
        "total": 0,
        "imported": 0,
        "status": "none"
    }
}
```

#### GET /mailapi/import/subscribers/logs

Retrieve logs from an ongoing import.

```shell
curl -H "Authorization: Bearer $LISTPOCKET_TOKEN" -X GET 'http://localhost:9000/mailapi/import/subscribers/logs'
```

```json
{
    "data": "2020/04/08 21:55:20 processing 'import.csv'\n2020/04/08 21:55:21 import finished\n"
}
```

#### POST /mailapi/import/subscribers

Send a CSV (optionally ZIP-compressed) file to import subscribers using a multipart form POST. Only the first CSV in a ZIP archive is imported.

For smaller JSON-based upserts without a file upload, see [POST /mailapi/subscribers/bulk-add](subscribers.md#post-mailapisubscribersbulk-add).

##### Parameters

| Name | Type | Required | Description |
| ---- | ---- | -------- | ----------- |
| params | JSON string | Yes | Stringified JSON with import parameters. |
| file | file | Yes | CSV or ZIP file for upload. |

##### `params` (JSON string)

| Name | Type | Required | Description |
| ---- | ---- | -------- | ----------- |
| mode | string | Yes | `subscribe` or `blocklist`. |
| delim | string | Yes | Single-character CSV delimiter, e.g. `,`. |
| list_record_ids | string[] | Yes for subscribe | PocketBase list record IDs to subscribe imported contacts to. |
| lists | []number | | Deprecated integer list rowids; prefer `list_record_ids`. |
| subscription_status | string | | Status for imported subscriptions: `unconfirmed` (default), `confirmed`, or `unsubscribed`. |
| overwrite | bool | | Overwrite profile details and subscription status for existing contacts. |
| overwrite_userinfo | bool | | Overwrite only profile details (requires `lists:manage_all` for scoped users). |
| overwrite_subscription_status | bool | | Overwrite only subscription status. |
| tags | string[] | | Tags to apply to imported contacts. |

##### Example Request

```shell
curl -H "Authorization: Bearer $LISTPOCKET_TOKEN" -X POST 'http://localhost:9000/mailapi/import/subscribers' \
  -F 'params={"mode":"subscribe", "subscription_status":"confirmed", "delim":",", "list_record_ids":["pbc_list_default_001"], "overwrite": true}' \
  -F "file=@/path/to/subs.csv"
```

##### Example Response

```json
{
    "data": {
        "name": "subs.csv",
        "total": 1200,
        "imported": 0,
        "status": "importing"
    }
}
```

#### DELETE /mailapi/import/subscribers

Stop and clear the current import.

```shell
curl -H "Authorization: Bearer $LISTPOCKET_TOKEN" -X DELETE 'http://localhost:9000/mailapi/import/subscribers'
```

```json
{
    "data": {
        "name": "",
        "total": 0,
        "imported": 0,
        "status": "none"
    }
}
```
