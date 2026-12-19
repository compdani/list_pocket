# APIs

List Pocket serves its application API under `/mailapi`. Open [Swagger UI](/swagger/) to try requests against this server or download the [OpenAPI definition](/openapi.yaml). Use JSON unless an endpoint specifies another format.

## Authentication

1. POST `{"username":"your-username","password":"your-password"}` as JSON to `/mailapi/auth/login` over HTTPS or on localhost.
2. If `data.status` is `twofa_required`, POST the temporary `data.token` and your current code to `/mailapi/auth/twofa` as `{"token":"temporary-token","totp_code":"123456"}`. The challenge expires after five minutes.
3. When `data.status` is `authenticated`, use the returned `data.token` in **Authorize** in Swagger UI. For the shell examples, store it in `LISTPOCKET_TOKEN` and replace sample record IDs with IDs from your server.

```shell
curl -H "Authorization: Bearer $LISTPOCKET_TOKEN" http://localhost:9000/mailapi/lists
```

Public list and subscription routes under `/mailapi/public/` do not require a user token.

## Permissions
**User role**: Permissions allowed for a user are defined as a *User role* (Users -> User roles) and then attached to a user. The full permission list is in [User roles and permissions](../roles-and-permissions.md).

**List role**: Read / write permissions per-list can be defined as a *List role* (Users -> List roles) and then attached to a user.

In a *User role*, `lists:get_all` or `lists:manage_all` permission supersede and override any list specific permissions for a user defined in a *List role*.

To manage lists and subscriber list subscriptions via API requests, ensure that the appropriate permissions are attached to the API user.

______________________________________________________________________

## Response structure

### Successful request

```http
HTTP/1.1 200 OK
Content-Type: application/json

{
    "data": {}
}
```

All responses from the API server are JSON with the content-type application/json unless explicitly stated otherwise. A successful 200 OK response wraps its payload in a `data` key (shown as `{"data": ...}` above; template previews and other binary/HTML endpoints return the raw body instead).

### Failed request

```http
HTTP/1.1 500 Server error
Content-Type: application/json

{
    "message": "Error message"
}
```

A failure response is preceded by the corresponding 40x or 50x HTTP status. There may be an optional `data` key or other top-level fields (for example `partial` or `validation`) with additional payload for some endpoints.

### Timestamps

All timestamp fields are in the format `2019-01-01T09:00:00.000000+05:30`. The seconds component is suffixed by the milliseconds, followed by the `+` and the timezone offset.

### Common HTTP error codes

| Code  |                                                                             |
| ----- | ----------------------------------------------------------------------------|
|  400  | Missing or bad request parameters or values                                 |
|  401  | Missing, invalid or expired authentication token |
|  403  | The signed-in user lacks permission                                 |
|  404  | Request resource was not found                                              |
|  405  | Request method (GET, POST etc.) is not allowed on the requested endpoint    |
|  410  | The requested resource is gone permanently                                  |
|  422  | Unprocessable entity. Unable to process request as it contains invalid data |
|  429  | Too many requests to the API (rate limiting)                                |
|  500  | Something unexpected went wrong                                             |
|  502  | The backend OMS is down and the API is unable to communicate with it        |
|  503  | Service unavailable; the API is down                                        |
|  504  | Gateway timeout; the API is unreachable                                     |


## OpenAPI (Swagger) spec

When the app is running, the OpenAPI spec is served at **`/openapi.yaml`** and interactive **Swagger UI** at **`/swagger/`** (when `docs/swagger` exists or `app.swagger_dir` is set).

The same files live in the repository under [`docs/swagger/`](https://github.com/compdani/list_pocket/tree/main/docs/swagger); you can also import `collections.yaml` into external tooling.

The documentation manual is served at **`/docs/`** after you run `zensical build` in `docs/docs` (or set `app.docs_dir` to your `site_dir` output).

