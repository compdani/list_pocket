# Configuration

### TOML Configuration file
One or more TOML files can be read by passing `--config config.toml` multiple times. Apart from a few low-level options (such as `[app]` and built-in docs paths), all other settings can be managed from the `Settings` dashboard on the admin UI. **There is no `[db]` block:** persistence is entirely through embedded PocketBase (SQLite in `pb_data/` by default).

To generate a new sample configuration file, run `listpocket --new-config` (or `go run ./cmd -- --new-config` during development).

### Environment variables
Variables in `config.toml` can also be provided as environment variables prefixed by `LISTPOCKET_`, with periods replaced by `__` (double underscore). To start List Pocket using only environment variables, set the variables and pass `--config=""`.

Example:

| **Environment variable**       | Example value  |
| ------------------------------ | -------------- |
| `LISTPOCKET_app__address`      | "0.0.0.0:9000" |
| `LISTPOCKET_app__docs_dir`    | "/var/listpocket/docs" |
| `LISTPOCKET_app__swagger_dir` | "/var/listpocket/swagger" |

PocketBase’s own flags (for example data directory) are passed through the PocketBase CLI embedded in the binary; see [PocketBase configuration](https://pocketbase.io/docs/).

### Built-in documentation URLs

If `docs/docs/_out` (Zensical `site_dir`) and `docs/swagger` exist relative to the process working directory—or you set `app.docs_dir` / `app.swagger_dir`—the HTTP server exposes:

| Path | Content |
| ---- | ------- |
| `/docs/` | Documentation manual (static HTML) |
| `/openapi.yaml` | OpenAPI 3 spec (`collections.yaml`) |
| `/swagger/` | Swagger UI for the spec |


### Customizing system templates
See [system templates](templating.md#system-templates).


### HTTP routes
When configuring auth proxies and web application firewalls, use this table.

The app also serves the manual at `/docs/`, Swagger UI at `/swagger/` and its definition at `/openapi.yaml` when those files are installed. These routes do not require sign-in.

#### Admin endpoints

| Methods | Route              | Description             |
| ------- | ------------------ | ----------------------- |
| `*`     | `/mailapi/*`       | Application APIs. Require a `users` bearer token (except the public routes below). Allow `/mailapi/auth/*` for sign-in and account recovery. |
| `GET`   | `/admin/*`         | Admin UI and HTML pages |
| `POST`  | `/mailapi/webhooks/bounce` | Authenticated bounce webhook (requires `webhooks:post_bounce` and bounce webhooks enabled) |
| `*`     | `/mcp`         | Streamable HTTP MCP endpoint (user bearer token) |
| `*`     | `/api/mcp/chat/v1/*` | Assistant chat API (user bearer token) |
| `GET`   | `/mailapi/events`  | Real-time event stream (user bearer token) |

#### Public endpoints to expose to the internet.

| Methods     | Route                 | Description                                   |
| ----------- | --------------------- | --------------------------------------------- |
| `GET`       | `/`                   | Public home page and fallback page             |
| `POST`      | `/mailapi/auth/*`     | Sign-in, two-factor verification, password reset, email confirmation |
| `GET, POST` | `/mailapi/public/*`   | Public lists, subscription, CAPTCHA and optional archive |
| `GET`       | `/mailapi/lang/*`     | Language packs |
| `GET`       | `/user_token`         | Trusted upstream token exchange (requires `shared_secret` and `ExchangeToken` header) |
| `GET, POST` | `/subscription/*`     | HTML subscription pages (legacy UUID paths)   |
| `GET, POST` | `/s/*`, `/o/*`        | Short subscription / opt-in URLs (record ids) |
| `GET`       | `/l/*`                | Tracked link redirection (record ids)         |
| `GET`       | `/link/*`             | Tracked link redirection (legacy UUID paths)   |
| `GET`       | `/v/*`, `/campaign/*` | Open tracking pixel (record ids / legacy UUIDs) |
| `GET`       | `/m/*`                | Hosted campaign message view (record ids)    |
| `GET`       | `/tx/link/*`          | Tracked link redirection for transactional messages |
| `GET`       | `/tx/*/px.png`        | Open tracking pixel for transactional messages |
| `GET`       | `/archive`, `/archive.xml`, `/archive/*` | Public campaign archive pages, RSS feed, and individual campaigns (when enabled) |
| `GET`       | `/public/static/*`    | Static files for HTML subscription and archive pages |
| `GET`       | `/public/custom.css`, `/public/custom.js` | Custom public appearance overrides |
| `GET`       | `/health`             | Health check |
| `GET`       | `/docs/*`, `/swagger/*`, `/openapi.yaml` | Built-in documentation, Swagger UI, and OpenAPI spec (no sign-in) |
| `POST`      | `/webhooks/service/*` | Provider bounce and complaint webhooks (SES, SendGrid, Postmark, Forward Email, Brevo) when enabled |
| `POST`      | `/webhooks/email-replies` | Inbound email reply webhook (SES or custom) |
| `GET, POST` | `/webhooks/whatsapp`, `/webhooks/whatsapp/whapi/*` | WhatsApp webhook verification and delivery/reply events |
| `POST`      | `/webhooks/quo/{token}` | Quo message webhook |
| `POST`      | `/webhooks/flows/{id}/{token}` | Workflow webhook trigger |
| `*`         | `/webhooks/plugins/{plugin}/{path...}` | Plugin webhook routes |
| `GET`       | `/uploads/*`          | Legacy media upload path configured with `upload.filesystem.upload_uri` |


## Media uploads

The image library used by the campaign, template, and visual editors is PocketBase's `pictures` collection. Those files are stored by PocketBase under `pb_data/storage`, so backing up `pb_data` includes them. Uploads accept JPEG, PNG, GIF, WebP, AVIF, and SVG images (up to 20 MiB each).

Legacy media attachments used by some campaign and transactional sends (`/mailapi/media`, the `legacy-attachment` picker) use the upload store configured with `[upload]` settings: `upload.provider` is `filesystem` (default) or `s3`; the filesystem provider uses `upload.filesystem.upload_path` (default `uploads`, relative to the working directory) and `upload.filesystem.upload_uri` (default `/uploads`). In Docker the working directory is `/app`, so the default filesystem upload directory is `/app/uploads`. Mount a volume there if you use legacy filesystem attachments:

```yml
app:
  volumes:
    - ./uploads:/app/uploads
```

For Docker named volumes:

```yml
app:
  volumes:
    - type: volume
      source: listpocket-uploads
      target: /app/uploads

volumes:
  listpocket-uploads:
```

!!! note

    This volume is managed by `docker` itself, and you can find the host path with `docker volume inspect` on your stack’s volume name. Media-library pictures and other PocketBase data live under `/app/pb_data` instead; mount a volume there to persist them.

## Logs

### Docker

https://docs.docker.com/engine/reference/commandline/logs/
```
sudo docker logs -f
sudo docker logs listpocket_app -t
sudo docker logs --help
```
Container info: `sudo docker inspect` on your compose project’s containers.

Docker logs to `/dev/stdout` and `/dev/stderr`. The logs are collected by the docker daemon and stored in your node's host path (by default). The same can be configured (/etc/docker/daemon.json) in your docker daemon settings to setup other logging drivers, logrotate policy and more, which you can read about [here](https://docs.docker.com/config/containers/logging/configure/).

### Binary

List Pocket logs to `stdout`, which is usually not saved to any file. To save logs to a file you can redirect output, for example `./listpocket > listpocket.log`.

Settings → Logs in the admin UI shows recent log lines from memory; they are cleared when the process restarts.

For a systemd unit, redirect `ExecStart` output to a file under `/var/log` or use `journald` — adapt the [upstream listmonk service example](https://github.com/knadh/listmonk/blob/master/listmonk%40.service) for the `listpocket` binary and your paths.


## Time zone

To change the process time zone (logs, etc.) when using Docker Compose, edit `docker-compose.yml`:
```
environment:
    - TZ=Etc/UTC
```
with any Timezone listed [here](https://en.wikipedia.org/wiki/List_of_tz_database_time_zones). Then run `sudo docker-compose stop ; sudo docker-compose up` after making changes.

## SMTP

### Sender addresses and routing

In **Settings → General**, enter each From address and press Enter. The first address is the global default. A selected SMTP server can supply its own default. The campaign picker also offers the addresses configured on enabled servers.

For the `email` messenger, List Pocket checks the rendered From address against the addresses in **Settings → SMTP**. It first looks for an exact mailbox, then the same domain, ignoring case. The first configured server wins ties. For example, a server listing `news@example.org` can also handle `offers@example.org`. A subdomain such as `alerts.eu.example.org` requires a separate match.

Unmatched mail goes to a random enabled server in the default pool. Turn off **Include in the default SMTP pool** to reserve a server for matching senders and explicit selection by name. Selecting a named server bypasses automatic routing. If the pool is empty, unmatched mail fails. Check password resets, confirmations and transactional senders before removing the last default server.

### Inline campaign images

Turn on **Embed images inline** in the campaign content editor to attach uploaded PNG, JPEG, GIF and WebP images to HTML email. The limit is 1 MiB of image data per campaign run before MIME encoding. Repeated references share the same attachment. External, missing, unsupported and over-budget images retain their URLs. Browser previews and archives continue to load the original URLs. Send a test email to check the result.

### Retries
The `Settings -> SMTP -> Retries` denotes the number of times a message that fails at the moment of sending is retried silently using different connections from the SMTP pool. If these attempts fail, the campaign manager records the error and applies its batch retry rules.

## SMTP ports
Some server hosts block outgoing SMTP ports (25, 465). You may have to contact your host to unblock them before being able to send e-mails. Eg: [Hetzner](https://docs.hetzner.com/cloud/servers/faq/#why-can-i-not-send-any-mails-from-my-server).


## Performance

### Batch size

Batch size controls how many recipients a campaign claims at a time. Larger batches use more memory and need fewer database round trips. Each campaign waits for the current batch to record its delivery results before claiming more recipients.

A successful send or a permanent skip counts as progress. Recipients returned to pending after a partial failure are eligible for the next batch, including the next scheduled batch when batching is enabled. After a failed fetch or a whole batch without progress, the campaign waits 5 seconds, then 10 seconds after a second failure. A third consecutive failure pauses it. The configured send error limit can pause a campaign sooner. Broken templates, attachment errors and batches where no messages render pause immediately.
