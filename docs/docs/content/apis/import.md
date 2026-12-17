# API / Import

Method   | Endpoint                                        | Description
---------|-------------------------------------------------|------------------------------------------------
GET      | [/mailapi/import/subscribers](#get-mailapiimportsubscribers) | Retrieve import statistics.
GET      | [/mailapi/import/subscribers/logs](#get-mailapiimportsubscriberslogs) | Retrieve import logs.
POST     | [/mailapi/import/subscribers](#post-mailapiimportsubscribers) | Upload a file for bulk subscriber import.
DELETE   | [/mailapi/import/subscribers](#delete-mailapiimportsubscribers) | Stop and remove an import.

______________________________________________________________________

#### GET /mailapi/import/subscribers

Retrieve the status of an ongoing import.

##### Example Request

```shell
curl -H "Authorization: Bearer $LISTPOCKET_TOKEN" -X GET 'http://localhost:9000/mailapi/import/subscribers'
```

##### Example Response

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

______________________________________________________________________

#### GET /mailapi/import/subscribers/logs

Retrieve logs from an ongoing import.

##### Example Request

```shell
curl -H "Authorization: Bearer $LISTPOCKET_TOKEN" -X GET 'http://localhost:9000/mailapi/import/subscribers/logs'
```

##### Example Response

```json
{
    "data": "2020/04/08 21:55:20 processing 'import.csv'\n2020/04/08 21:55:21 imported finished\n"
}
```

______________________________________________________________________

#### POST /mailapi/import/subscribers

Send a CSV (optionally ZIP compressed) file to import subscribers. Use a multipart form POST.

For smaller JSON-based upserts without a file upload, see [POST /mailapi/subscribers/bulk-add](subscribers.md#post-mailapisubscribersbulk-add).

##### Parameters

| Name   | Type        | Required | Description                              |
|:-------|:------------|:---------|:-----------------------------------------|
| params | JSON string | Yes      | Stringified JSON with import parameters. |
| file   | file        | Yes      | File for upload.                         |


#### `params` (JSON string)
| Name      | Type     | Required | Description                                                                                                                        |
|:----------|:---------|:---------|:-----------------------------------------------------------------------------------------------------------------------------------|
| mode      | string   | Yes      | `subscribe` or `blocklist`                                                                                                         |
| delim     | string   | Yes      | Single character indicating delimiter used in the CSV file, eg: `,`                                                                |
| lists     | []number |          | Array of list IDs to subscribe to.                                                                                                 |
| overwrite | bool     |          | Whether to overwrite the subscriber parameters including subscriptions or ignore records that are already present in the database. |

##### Example Request

```shell
curl -H "Authorization: Bearer $LISTPOCKET_TOKEN" -X POST 'http://localhost:9000/mailapi/import/subscribers' \
  -F 'params={"mode":"subscribe", "subscription_status":"confirmed", "delim":",", "lists":[1, 2], "overwrite": true}' \
  -F "file=@/path/to/subs.csv"
```

##### Example Response

```json
    {
        "mode": "subscribe", // subscribe or blocklist
        "delim": ",",        // delimiter in the uploaded file
        "lists":[1],         // array of list IDs to import into
        "overwrite": true    // overwrite existing entries or skip them?
    }
```

______________________________________________________________________

#### DELETE /mailapi/import/subscribers

Stop and delete an ongoing import.

##### Example Request

```shell
curl -H "Authorization: Bearer $LISTPOCKET_TOKEN" -X DELETE 'http://localhost:9000/mailapi/import/subscribers'
```

##### Example Response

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
