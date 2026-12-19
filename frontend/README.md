# List Pocket frontend

The admin UI is a Vue 3 + Vuetify 3 application built with Vite. The Go binary serves the production build from `/admin/`.

## Development

Run the backend from the repository root:

```bash
go run ./cmd
```

Run the frontend in a second terminal:

```bash
cd frontend
npm install
npm run dev
```

The dev server listens on `http://127.0.0.1:8080` by default (`LISTPOCKET_FRONTEND_PORT` overrides it). It proxies `/` and routes including `/api`, `/mailapi`, `/webhooks`, `/subscription`, `/public`, `/docs`, `/openapi.yaml`, and `/swagger` to `http://127.0.0.1:9000` (`LISTPOCKET_API_URL` overrides the target).

Useful commands:

```bash
npm run build          # production build to dist/, plus plugin shims
npm run test:unit      # Node unit tests in tests/
npm run preview        # preview the production build
npm run test:richtext  # Cypress tests for the rich-text editor
```

Cypress end-to-end tests live in `cypress/e2e/`. See `frontend/src/assistant/AGENTS.md` for the assistant browser tests and their standalone harnesses.

## Structure

- `src/main.js` — bootstraps Vue, Vuetify, Vuex, vue-router, vue-i18n, the pocketbase client, and the plugin host. It installs `$api`, `$utils`, `$events`, `$t`, `$tc`, `$can`, `$canList`, `$isSuperAdmin`, and `$docsUrl` on the app instance.
- `src/api/index.js` — all API calls. Paths starting with `/api/` are sent to `/mailapi/`; requests use the signed-in user's PocketBase token. Response keys are camel-cased by default through `$utils.camelKeys`, with a `camelCase` option to disable or customize this (for example `listPictures`, workflows, and campaign custom fields). Write bodies should use the backend's snake_case field names.
- `src/store/index.js` — Vuex store for shared models listed in `src/constants.js`, loading flags, and the `aiCampaignBuilderThreads` module. Many views also keep local data and URL query state through `src/composables/useRouteQuery.mjs`.
- `src/router/index.js` — routes. Routes marked `guestOnly` require a signed-out user; authenticated routes are guarded, and plugin routes are resolved after plugin browser code loads.
- `src/views/`, `src/components/`, `src/composables/`, `src/utils/` — pages, shared UI, composables, and helpers.
- `src/pluginHost/` — loads plugin UI modules, settings tabs, routes, navigation items, and slots. `src/pluginHost/registry.mjs` lists the host slots.
- `src/assistant/` — the side panel and Agent page hosts, OpenUI integration, proposal cards, and editor patch adapter. Read `src/assistant/AGENTS.md` before changing anything there; `agent-panel` and `@pocketbase-mcp/chat-client` are external packages pinned in `package.json`.
- `src/components/richtext/` and `src/components/RichtextEditor.vue` — the Squire + DOMPurify rich-text editor.
- `src/components/VisualEditor.vue` — hosts the bundled email-builder UMD from `public/static/email-builder/`. Its source is in `email-builder/`.

## Theming, icons, and i18n

- Vuetify theme tokens and defaults live in `src/plugins/vuetify.js`; the app supports light, dark, and system themes. `src/styles/settings.scss` contains the Vuetify Sass settings. Most remaining styles are in `src/assets/`.
- Icons use `mdi-*` names, resolved to bundled SVG paths by `src/plugins/icons.js`. Add new icons to that map; the icon-map unit test fails if a used name is missing.
- UI strings come from the backend language packs (`i18n/` in the repository) and are loaded at runtime through `/mailapi/lang/{lang}`. Add keys to `i18n/en.json` first; the boot code normalizes placeholder syntax and falls back to English.
- Built-in documentation links use `$docsUrl(path)` and point at `/docs/`.

## Native modules

`email-builder/` is a separate Vite library build (React + MUI) for the visual email block editor. When changing it, run its build and copy `dist/email-builder.umd.js` to `frontend/public/static/email-builder/email-builder.umd.js` so `VisualEditor.vue` serves the new bundle.

`scripts/build-plugin-shims.mjs` runs as part of `npm run build` and emits the Vue/Vuetify shims referenced by the import map in `index.html` for plugin UI modules.
