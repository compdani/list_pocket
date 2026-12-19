# Developer setup

The app has two parts: the Go backend (with embedded PocketBase) and the Vue 3 frontend. In development they run as separate processes.

### Prerequisites

- Go (see `go.mod` for the toolchain version)
- Node.js and npm (for the frontend)

### First-time setup

1. Clone this repository (it uses Go modules; clone outside `GOPATH/src` if you still use legacy layouts).
2. Copy `config.toml.sample` to `config.toml` and set `[app]` as needed.
3. From the repo root, build the frontend and run the backend (see below).

[MailHog](https://github.com/mailhog/MailHog) is a useful mock SMTP server with a web UI for local e-mail testing.

### Running locally

1. **Backend** — from the repository root:

   ```bash
   go run ./cmd
   ```

   By default the app listens on `http://127.0.0.1:9000`. PocketBase stores its data under **`pb_data/`** (SQLite) in the working directory unless you change PocketBase’s data dir.

2. **Frontend** — in a second terminal:

   ```bash
   cd frontend
   npm install
   npm run dev
   ```

   The dev server (default `http://127.0.0.1:8080`, or `LISTPOCKET_FRONTEND_PORT`) proxies `/`, `/api*`, `/mailapi*`, `/webhooks*`, `/subscription*`, `/public*`, `/docs*`, `/openapi.yaml`, and `/swagger*` to the backend at `http://127.0.0.1:9000` (`LISTPOCKET_API_URL` overrides the target).

3. **Optional checks** — from `frontend`, run `npm run test:unit` for frontend unit tests; from the repository root, run `go test ./cmd ./internal/migrations` for the backend and migration tests.

See the [frontend README](https://github.com/compdani/list_pocket/blob/main/frontend/README.md) for structure and conventions.

### Production build

Build the frontend, then compile the binary:

```bash
cd frontend && npm install && npm run build
cd .. && go build -o listpocket ./cmd
```

This embeds static templates, i18n packs, permissions, and the sample config into the binary. Serve the admin UI from `frontend/dist` on disk (built in the previous step). Run `./listpocket` with your `config.toml` (and optional `LISTPOCKET_*` environment variables).
