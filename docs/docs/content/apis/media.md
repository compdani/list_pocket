# API / Media

This is the legacy media attachment API used for campaign attachments and `/mailapi/media` records. The image library in the editor uses PocketBase's `pictures` collection (`/mailapi/pictures`).

| Method | Endpoint | Description |
| ------ | -------- | ----------- |
| GET | [/mailapi/media](#get-mailapimedia) | List uploaded media records. |
| GET | [/mailapi/media/{id}](#get-mailapimediaid) | Get a specific uploaded media record. |
| POST | [/mailapi/media](#post-mailapimedia) | Upload a media file. |
| DELETE | [/mailapi/media/{id}](#delete-mailapimediaid) | Delete an uploaded media file. |

#### GET /mailapi/media

List uploaded media records with pagination and optional name search.

##### Parameters

| Name | Type | Required | Description |
| ---- | ---- | -------- | ----------- |
| query | string | | Search uploaded filenames. |
| page | number | | Page number. |
| per_page | number | | Results per page. |

##### Example Request

```shell
curl -H "Authorization: Bearer $LISTPOCKET_TOKEN" -X GET 'http://localhost:9000/mailapi/media?page=1&per_page=20'
```

##### Example Response

```json
{
    "data": {
        "results": [
            {
                "id": "media7xyz01",
                "uuid": "ec7b45ce-1408-4e5c-924e-965326a20287",
                "filename": "image.jpg",
                "content_type": "image/jpeg",
                "created_at": "2024-04-08T22:43:45.080058+01:00",
                "thumb_url": "http://localhost:9000/uploads/thumb_image.jpg",
                "provider": "filesystem",
                "meta": {"width": 1200, "height": 800},
                "url": "http://localhost:9000/uploads/image.jpg"
            }
        ],
        "total": 1,
        "per_page": 20,
        "page": 1
    }
}
```

#### GET /mailapi/media/{id}

Retrieve a specific media record.

##### Parameters

| Name | Type | Required | Description |
| ---- | ---- | -------- | ----------- |
| id | string | Yes | PocketBase record ID of the media record. |

##### Example Request

```shell
curl -H "Authorization: Bearer $LISTPOCKET_TOKEN" 'http://localhost:9000/mailapi/media/media7xyz01'
```

##### Example Response

```json
{
  "data": {
      "id": "media7xyz01",
      "uuid": "62e32e97-d6ca-4441-923f-b62607000dd1",
      "filename": "ResumeB.pdf",
      "content_type": "application/pdf",
      "created_at": "2024-08-06T11:28:53.888257+05:30",
      "thumb_url": null,
      "provider": "filesystem",
      "meta": {},
      "url": "http://localhost:9000/uploads/ResumeB.pdf"
  }
}
```

#### POST /mailapi/media

Upload a media file. Allowed extensions come from the `upload.extensions` configuration; you can list extensions or use `*` to allow any extension. Requires `media:manage`.

##### Parameters

| Field | Type | Required | Description |
| ----- | ---- | -------- | ----------- |
| file | File | Yes | Media file to upload. |

##### Example Request

```shell
curl -H "Authorization: Bearer $LISTPOCKET_TOKEN" -X POST 'http://localhost:9000/mailapi/media' \
  --form 'file=@/path/to/image.jpg'
```

##### Example Response

```json
{
    "data": {
        "id": "media7xyz01",
        "uuid": "ec7b45ce-1408-4e5c-924e-965326a20287",
        "filename": "image.jpg",
        "content_type": "image/jpeg",
        "created_at": "2024-04-08T22:43:45.080058+01:00",
        "thumb_url": "http://localhost:9000/uploads/thumb_image.jpg",
        "provider": "filesystem",
        "meta": {"width": 1200, "height": 800},
        "url": "http://localhost:9000/uploads/image.jpg"
    }
}
```

#### DELETE /mailapi/media/{id}

Delete an uploaded media file. Requires `media:manage`.

##### Parameters

| Field | Type | Required | Description |
| ----- | ---- | -------- | ----------- |
| id | string | Yes | PocketBase record ID of the media file to delete. |

##### Example Request

```shell
curl -H "Authorization: Bearer $LISTPOCKET_TOKEN" -X DELETE 'http://localhost:9000/mailapi/media/media7xyz01'
```

##### Example Response

```json
{
    "data": true
}
```
