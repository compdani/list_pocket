# listpocket: backport fixes, verification, plan and visual review

_2026-12-15 · follows `listmonk-backport-report.md`_

## Implementation tracker

The tracker records current status. Parts 1–6 preserve the original review and estimates. Update the row and append verification notes when each phase finishes.

| Phase | Scope | Status |
|---|---|---|
| 0 | Part 1, TinyMCE fixes and packs, public subscription forms | Complete · d3047d2 |
| 1 | Combine scoped list permissions correctly | Complete |
| 2 | Preserve campaign attributes and batching across edits | Complete |
| 3 | List dates and labels, pagination, campaign copy, settings hints and page titles | Complete |
| 4 | Investigate draft tracking and isolate test activity | Complete |
| 5 | Profile reauthentication, verified email changes and session rotation | Complete |
| 6 | Auth rate limits and opt-in throttling (§3.2) | Complete |
| 7 | Signed subscriber links, legacy rollout and separate export/wipe protection | Complete |
| 8 | Send permission, role migration and UI (§3.4) | Complete |
| 9 | Sender settings, picker, routing and pool controls (§3.1) | Complete |
| 10 | Inline media and web fallback (§3.3) | Complete |
| 11 | Responsive tables, compact actions and list status chips | Complete |
| 12 | Settings search and AI settings placement (§4.1) | Complete |
| 13 | URL filters, sorting and dashboard links (§4.2) | Complete |
| 14 | List overview and analytics (§4.3) | Complete |
| 15 | Activity clearing (§4.4) | Complete |
| 16 | Shared avatars (§4.5) | Complete |
| 17 | Media tags (§4.6) | Complete |
| 18 | Migrate all rich-text editors from TinyMCE to Squire and DOMPurify (Part 6) | Complete |
| 19 | Recent campaigns and system dashboard (Part 5) | Complete |

### Completion log

- **Phase 0** · Confirmed the earlier changes in `d3047d2`. The SES topic and trusted proxy deployment checks below still apply.
- **Phase 1** · Both list helpers now include read-only and manage-only lists for combined requests, counting overlapping grants once. Manage-only requests still exclude read-only lists. Added mask coverage in `internal/auth/list_permissions_test.go`. `go test ./internal/auth ./internal/core ./cmd` passed on rerun after an intermittent chat lifecycle failure.
- **Phase 2** · Campaign list, detail, create and update responses preserve headers and custom keys. The editor reads snake_case batch fields and strips legacy automation metadata. All 140 frontend tests and the production build passed.
- **Phase 3** · Fixed action labels, status counts, nested copy control, single-page pagination, hint wrapping and untranslated route titles. A read-only check showed all five local lists lack creation timestamps and two lack update timestamps. Missing dates display a dash. No dates were inferred or written. All 140 frontend tests and production build passed. Visual review of these changes remains outstanding.
- **Phase 4** · Test sends previously rendered live campaign tracking URLs. They now use direct links and omit tracking pixels. The rendering test checks personalized unsubscribe links and verifies that a subsequent live send still tracks. Historical counts were left intact because their origin is uncertain. All 32 Go packages with tests passed on rerun. `TestChatModuleTurnLifecycle` intermittently recorded two calls instead of one during this batch.
- **Phase 5** · Current password required for sensitive profile edits and TOTP enrollment. Password and email changes are separate submissions. Email changes use expiring PocketBase tokens and an explicit confirmation with the current password. Confirmed credential and TOTP changes invalidate all sessions, including the current browser and pending two-factor logins. Display-name edits do not require a password. Verified with `go test ./cmd ./internal/auth ./internal/core`, 140 frontend tests and a production build. Tests used temporary databases and a capture mailer, including duplicate email, failed delivery, invalid credentials, replay and session checks. Configure the public root URL and working SMTP before rollout. Live inbox delivery and browser interaction remain untested.
- **Phase 6** · Authentication allows 10 requests per IP per rolling minute, shared across the custom auth routes and PocketBase password login for users. Profile writes and public subscription requests each have a separate 10/minute IP limit. Rate-limited IPs receive HTTP 429 and `Retry-After`. Password reset emails are limited to one per minute and three per account per hour with identical public responses. See §3.2 for opt-in settings. All 32 Go test packages, targeted race tests, Go vet on the changed backend packages, 140 frontend tests and the production build passed. Tests included concurrent reservations, rolling windows, HTTP routing through native and custom login paths, and reset email suppression.

**Rollout for phases 5–6** · Deploy the backend and rebuilt frontend together. Confirm the public root URL, SMTP delivery and PocketBase trusted proxy headers. These limits run independently of PocketBase’s global rate limiter. Counters are held in memory per app instance and reset on restart. Multi-instance deployments need shared enforcement for deployment-wide limits.

- **Phase 7** · Signed campaign and opt-in emails, including the one-click header, preferences, list selections, browser view, campaign clicks and open pixels. Invalid signatures are rejected even during the transition. Data requests now require a signed action URL plus a single-use email code bound to the action, subscriber and mailbox. Codes expire after 10 minutes and are held in process memory. Tested campaign rendering, URL and form tampering with two pending subscriptions, expiry policy, one-click POST, cross-action rejection and deletion using a temporary database and capture mailer. Go package tests, 140 frontend tests and production build passed.

**Phase 7 rollout** · Migration 67 creates a persistent signing key. Migration 71 repairs upgrades where migration 67 left the key table empty and startup failed with `load subscriber link key: sql: no rows in result set`. The repair runs automatically on startup and preserves existing keys and deadlines. For populated databases missing the key, the 90-day grace period starts at repair. Keep the database and its `subscriber_link_keys` table together when restoring backups. Installations with subscribers at upgrade accept unsigned campaign and opt-in URLs for 90 days. Empty installations start strict. Settings → Privacy can end the grace period early. Export and deletion have no grace period. Previously sent unsigned links stop working when the grace period ends. A forwarded signed link still grants its normal subscription access. SMTP is required for privacy codes. Custom templates should use `{{ ManageURL }}` for campaigns and `{{ .ManageURL }}` for opt-in notifications.

- **Phase 8** · Added `campaigns:send` and restricted delivery controls in the admin UI and API. Verified draft creation and editing, denied sends, successful scoped starts, mixed audiences, scheduled edits, workflow approvals and migration behavior. All 33 Go packages with tests, 140 frontend tests and the production build passed. Tests used temporary databases and captured mail. Live SMTP and interactive browser checks remain deployment checks.

**Phase 8 rollout** · Deploy the rebuilt frontend and backend together. Migration 68 grants send access once to existing user roles with `campaigns:manage` or `campaigns:manage_all`. Remove `campaigns:send` from roles intended for draft editing only. Review already scheduled campaigns separately, since changing a role does not cancel queued deliveries.

- **Phase 9** · Added multiple From addresses, sender routing and SMTP pool controls. Verified legacy migration, template rendering, named and disabled servers, case-insensitive exact and domain matches, exclusions and empty pools. Go package tests, 141 frontend tests and the production build passed.

**Phase 9 rollout** · Existing servers remain in the default pool unless explicitly excluded. Check system mail and opt-in senders before excluding the last default server. Routing also applies to transactional and system messages sent through the email pool.

- **Phase 10** · Added optional inline campaign images and kept web rendering on the original URLs. Verified media ownership with a temporary database and filesystem, cache reuse, size fallback, web rendering and serialized MIME with and without normal attachments and alternative text. All 33 Go packages with tests, focused race checks, Go vet on touched packages, 141 frontend tests and the production build passed. One unrelated chat lifecycle test initially failed and then passed three isolated runs and the full rerun.

**Phase 10 rollout** · The feature is off by default. No schema migration is required. Verify a test message in the target mail clients before broad use. Live SMTP, S3 and interactive browser checks were not performed.

- **Phase 11** · Subscribers, Lists and Campaigns now use compact tables and search fields, flexible text columns and shared row menus. Below Vuetify’s md breakpoint rows become labeled cards with selection and sorting. Subscriber list chips show ✓, ? or × with a localized status label. Updated Cypress row menu selectors. All 141 frontend unit tests and the production build passed. Follow-up isolated Cypress checks verified all three tables at 390 and 1280 px, action menus, mobile selection and the confirmed chip.

- **Phase 12** · Search indexes 126 field entries across the 11 core tabs with one SMTP server and management access. AI Builder now lives under AI and retains its independent save action. All 144 frontend unit tests, eight isolated Cypress checks and the production build passed. Browser checks included keyboard navigation, nested privacy links, opening the SMTP editor, no results and the AI Builder request payload. Checks used sample data and intercepted API responses. The full database-backed Cypress suite was not run.

- **Phase 13** · Subscribers, Campaigns, Lists, Templates, Users, Bounces and Inbox restore filters, sort and pagination through `useRouteQuery`. Dashboard links include `/subscribers?status=blocklisted`. Subscriber bookmarks persist structured filters and keep raw SQL local. Unsubscribe event totals can exceed the number of distinct people in the linked results. Verified with `go test ./cmd ./internal/core`, 146 frontend tests including URL round trips, production build and `git diff --check`.

- **Phase 14** · List names now open `/lists/:id` with View and Edit tabs. The row menu retains quick edit. The overview links four counts to subscriber results when permitted and includes membership activity, campaign views and paginated campaigns. `GET /mailapi/lists/:id/analytics` accepts inclusive UTC dates (30 days by default, maximum 366) and day, week or month intervals. Migration 000069 indexes membership dates. List access is required, with separate permissions for campaigns and their analytics.
  - New memberships include pending confirmations. Unsubscribe dates approximate the last update of memberships still unsubscribed. Resubscriptions and deletions can change historical totals. Views count opens across all audiences of targeted campaigns, excluding suspected privacy opens.
  - Verified with `go test ./...`, `go vet ./cmd ./internal/core ./internal/migrations`, 146 frontend tests, production build, Swagger YAML parsing and `git diff --check`. Seven isolated Cypress checks with mocked data covered list bookmarks, overview links, charts, tabs, mobile width and five other table views. These checks caught missing bulk state on Lists and Campaigns, which was restored and retested.

- **Phase 15** · Contact activity and subscriber bulk actions offer separate confirmation prompts for opens and clicks. `DELETE /mailapi/subscribers/:id/activity/{views|clicks}` clears one contact. `POST /mailapi/subscribers/query/activity/{views|clicks}` takes an expected subscriber count and record IDs, search filters or explicit all. Both require `subscribers:manage` and subscriber access. List filters select contacts. Clearing removes their chosen history across campaigns and changes reports. Anonymous events remain. The temporary database test verified isolation, scope, rejected selections, stale counts and independent open/click deletion. All 146 frontend tests and the production build passed.

- **Phase 16** · Shared `EntityAvatar` displays locally generated initials with a stable record-ID hue in Subscribers, Lists, Campaigns, Users and the contact page. Boards and Conversations also use it. Blocklisted, disabled and archived records appear grey. Verified both phases with `go test ./...`, `go vet ./cmd ./internal/core`, 148 frontend tests, the production build and `git diff --check`. Four isolated Cypress checks with mocked data covered avatar color consistency, confirmation before deletion, timeline refresh, selected IDs and counts, and hidden actions without permission.

- **Phase 17** · PocketBase Pictures is the working image library. Migration 000070 adds JSON tags there only. Managers edit tags in the grid and picker. Search matches names and tags, and a chip applies an exact tag filter. Verified tag normalization, removal, combined filtering and pagination totals in a migrated test database. Catalog permission checks, 148 frontend tests, production build and diff checks passed. Legacy attachments are unchanged.

- **Phase 18** · Replaced TinyMCE with Squire and DOMPurify. Adapted the [listmonk editor, tables, icons, styles and translations](https://github.com/knadh/listmonk/tree/00a21e9c1a04dca9848b909033c23b5c129a434d/static/admin) under AGPL-3.0. The Vue wrapper keeps the CodeMirror source and insert dialogs, AI selection, per-instance controls and unchanged model bytes. Edited HTML is sanitized and may be normalized. Pasted images and the tagged picker use PocketBase Pictures. They produce hosted URLs that the CID resolver now recognizes.
  - Baseline from the production build before removal was 391.80 kB gzip for TinyMCE core, Silver, emoji data and the wrapper JS/CSS alone, excluding separate plugins. The earlier full estimate was ~480 kB gzip. The replacement measures 44.08 kB JS, 2.28 kB CSS and 1.63 kB SVG gzip (47.99 kB combined), excluding shared and on-demand dialogs. Removed the old dependencies, language assets and styles. Verified no TinyMCE files or references in the production output.
  - Verification passed with `go test ./...`, targeted Go vet, 148 frontend tests, `npm run build`, `npm run test:richtext` and `git diff --check`. The 19 isolated Cypress checks use synthetic HTML and mocked APIs. They cover all five integrations, simultaneous and disabled editors, mobile width, dark theme and German labels, keyboard links, tracking, selection, undo/redo, tables, find/replace, sanitization, source preservation, the picker and upload failure. A Go rendering test checks personalization, tracked links, tables and image styles. No production drafts were opened or migrated.

- **Phase 18 review fixes** · Preserved Go conditions and loops between table rows and cells, comparison strings, edits to existing link labels and the first change to documents missing a closing body tag. Tracking shorthand now encodes subscriber fields in URL paths and query parameters. More complex expressions such as pipelines fall back to ordinary untracked links. Added Cypress regressions and Go checks for both outcomes of a conditional row, the registered destination and the delivered tracking URL.

- **CID follow-up** · The campaign sender reads verified Pictures files using PocketBase storage and retains registered legacy URLs for older drafts. No remote URL is fetched. Focused cmd and manager tests passed for collection IDs and names, relative and absolute URLs, wrong origin, path and record mismatches, deletion, size limits and delivery rewriting.

- **Phase 19** · Added Recent campaigns and System below the charts. `GET /mailapi/dashboard/widgets` returns the six newest visible campaigns by creation date, with scheduled times where applicable. Campaign and status links open the matching views. Analytics links require analytics access. An empty list scope now returns zero campaigns in both the dashboard and campaign search.
  - System requires `settings:get`. Uptime, Go heap and logical CPUs are sampled on load and refresh. Linux hosts also show used and total memory plus 1, 5 and 15 minute load averages when procfs provides them. These are host readings, which may differ from container limits.
  - Verified with `go test ./...`, targeted Go vet, 148 frontend tests, production build, diff checks and five isolated Cypress checks using mocked widget data. The browser checks covered mobile layout, links, restricted access, unavailable host metrics and retry. A delivery test rendered a real PocketBase Pictures file into a CID while preserving the external URL and original draft. Live SMTP and S3 were not exercised.

---

## Part 1 — Fixes applied (committed in `d3047d2`)

| Area | Change | Files | Tests |
|---|---|---|---|
| **SES webhook** | Mandatory allowlist of SNS topic ARNs (`bounce.ses_topic_arns`, new textarea in Settings → Bounces, error state when empty). Applies to bounces, complaints, subscription confirmations **and SES inbound "Received" mail**, which previously reached the inbox with **no signature check at all**. Also: SNS SignatureVersion 2 (SHA-256) support, mutex on the cert cache (concurrent-map crash), failed certs no longer cached as `nil`, 10s HTTP timeout, `UnsubscribeConfirmation` no longer re-subscribes, SubscribeURL host checked, configuration-set complaints (`eventType`) classified as complaints. Startup logs a warning when SES is on but no ARN is configured. | `internal/bounce/webhooks/ses.go`, `internal/bounce/bounce.go`, `cmd/bounce.go`, `cmd/init_messengers.go`, `models/settings.go`, `frontend/src/views/settings/bounces.vue`, `frontend/src/views/Settings.vue`, `i18n/en.json` | `ses_test.go`: allowlist, empty list, tampered message, sig v2, unknown version, config-set complaint, unsubscribe confirmation |
| **Client IP** | `clientIP()` now uses PocketBase `re.RealIP()` (honours Settings → Trusted proxy). Opt-in IP and open-tracking IP use it; raw `X-Forwarded-For` reads removed. Fixes IPv6 `[` truncation and header spoofing. | `cmd/pbhttp.go`, `cmd/public.go` | covered by existing cmd tests |
| **TrackLink** | Shorthand regex accepts `%` (percent-encoding) and `\p{M}` (combining marks). Rich-text editor only appends `@TrackLink` to http(s) links and never twice. | `models/common.go`, `frontend/src/components/RichtextEditor.vue` | `models/common_test.go` |
| **POP bounces** | SMTP `5.6.x` (content/media errors) classified as soft. | `internal/bounce/mailbox/pop.go` | `classify_test.go` |
| **Campaign clone** | Clone now copies `attribs` (preheader, batching, user attribs) using a raw, non-camelCased fetch, drops legacy `drip_automation`, and starts as an unscheduled draft. | `frontend/src/views/Campaigns.vue`, `frontend/src/api/index.js` | — (frontend build passes) |
| **Altcha** (from verification) | Challenges expire after 10 min; verification checks expiry; each solved challenge is accepted **once** (atomic reservation). Previously one solve could be replayed forever. | `internal/captcha/captcha.go` | `captcha_test.go`: single-use, 20-way concurrent replay, expired |
| **Media headers** (from verification) | `/uploads/*` and the S3 proxy send `Content-Security-Policy: …; sandbox` and `X-Content-Type-Options: nosniff` (same as PocketBase file serving). | `cmd/init_fs.go`, `cmd/media.go` | — |
| **Import / list permissions** (from verification) | Import requires `list:manage` on every target list; blocklist mode and "overwrite user info" require `lists:manage_all`; scoped users must pick a list. Bulk "add/remove/unsubscribe to lists" now requires **manage** (not get) on target lists. | `cmd/import.go`, `cmd/subscribers.go` | `cmd/import_perms_test.go` (10 cases) |

`go test ./...` passes; `vite build` passes; frontend unit tests pass.

> ⚠️ **Action needed before deploying:** your settings have SES enabled. After this change SES notifications (bounces **and** inbound mail) are rejected until you add the SNS topic ARN(s) in Settings → Bounces. Also confirm PocketBase **Settings → Trusted proxy** headers are right for production (the local DB has `CF-Connecting-IP`), since opt-in/open IPs now come from it.

---

## Part 2 — Verification results

| Item | Verdict | Detail | Recommendation |
|---|---|---|---|
| Signed links in subscriber emails | **Implemented in Phase 7** | HMAC-SHA256 covers the route, identifiers, management mode and opt-in list selection. | Review the rollout notes above. |
| Altcha replay | ❌ → **fixed** | See Part 1. | — |
| Current password for password/email change | **Fixed in Phase 5** | See the completion log for the new verification and sign-in flow. | Verify SMTP and root URL before rollout. |
| Rate limits on login / 2FA / forgot | **Fixed in Phase 6** | Application limits cover custom authentication routes and native user password login. | Check trusted proxy settings and shared-IP traffic. |
| Security headers on uploaded media | ⚠️ → **fixed** | PocketBase file routes were fine; listpocket's own `/uploads` FileServer and S3 proxy sent none. Exploitable if the extension allowlist includes html/svg or `*`. | — |
| List-permission gaps (import, updates) | ❌ → **fixed** | Import had no list checks at all; target-list mutations accepted `list:get`. | Also noticed: `FilterListsByPerm(Get\|Manage)` only checks the *get* perm when both bits are set (a manage-only list is dropped). Low impact, worth a follow-up. |

Also found while verifying: **`getCampaign` camelCases user attribs** (`{"my_key":1}` shows up as `myKey` in the campaign editor and is saved back renamed). Only `channel_fields` and headers are exempt. Fix by exempting all of `.attribs.*` and converting the editor's batching reads to snake_case. **S**

---

## Part 3 — Plan: Sending ("Senders" feature + related)

### 3.1 Senders — Complete in phase 9

- Settings → General stores ordered `app.from_emails`. Startup wraps an existing `app.from_email` and keeps that field synchronized with the first address for compatibility. Existing SMTP-specific defaults still apply.
- The campaign picker combines global and enabled SMTP addresses. Custom addresses and template expressions are supported. The form warns about disabled routes, fallback and an empty default pool.
- The `email` messenger matches the rendered mailbox, then its exact domain, then chooses randomly among default servers. Configuration order breaks ties. A named messenger bypasses routing. Disabled servers are never loaded.
- Settings → SMTP controls `in_default_pool` per server. Excluded servers still handle matching routes and explicit selections. An unmatched address with no default server returns a delivery error.

### 3.2 Opt-in confirmation throttling — Complete in Phase 6

Settings → Privacy exposes `privacy.optin_throttle_minutes` (default 30, range 1–1440). The shared opt-in hook allows at most three confirmations per normalized email address in a rolling 24-hour window. It reserves a slot before queuing delivery, so failed attempts also count. Repeated public requests keep the pending response. Explicit admin resends report throttling. The public form and JSON subscription endpoint share an IP limit.

### 3.3 Inline (CID) images — Complete in phase 10

- Enable **Embed images inline** in the campaign content editor or set `attribs.embed_images` to `true`. Both test and regular SMTP deliveries rewrite eligible rendered `<img src>` values and attach the corresponding MIME parts.
- PocketBase Pictures URLs must match the configured root URL or be root-relative. Collection, record and stored filename must match. Registered legacy media URLs remain supported. PNG, GIF, WebP and JPEG content is read through a bounded stream. External and unsupported images, missing files and images beyond the budget keep their original URLs.
- Each campaign run or test batch caches up to 1 MiB of image data before encoding, with at most 256 distinct URL lookups. Each message attaches only the images it references. Repeated references share one Content-ID.
- Conversion happens after rendering for delivery. Stored templates, previews, archives and browser views keep the provider URLs.

### 3.4 `campaigns:send` permission — Complete in phase 8

- Campaign management plus send permission is required for tests, starts, scheduling, resuming, recovery and editing scheduled content. Scoped senders need access to every targeted list.
- New campaigns always start as drafts. Editing a draft cannot change its status. Managers can still pause, cancel or unschedule without send access.
- Workflow and assistant approvals check the selected campaign, including edits. Delayed execution checks the approved target and reloads the approver’s current permissions.
- The admin UI refreshes permissions on startup and hides delivery actions from draft editors. See migration 68 rollout above.

---

## Part 4 — Plan: Admin UI

### 4.1 Settings search — Complete in phase 12

- Search translated labels, help text, section names and field identifiers before opening a tab. Declared plugin fields are included. Custom plugin tabs can be found by title. The index excludes saved values and secrets.
- Select a result or use the arrow keys and Enter to open its tab, scroll to the field and highlight it. Escape dismisses results. SMTP results use server position. Hidden fields lead to their prerequisite where available without changing any settings.
- Share a query or a selected field using a link such as `/admin/settings?q=allowlist#privacy-domain-allowlist`. Search text is visible in the URL.
- AI Builder model choices and timeout moved from General to AI. They still save separately from the assistant defaults.
- When adding a field, pair its `data-setting` anchor with the label and hint in `frontend/src/views/settings/search.mjs`.

### 4.2 Filters and sort in the URL — **M (2 days)**
- One composable `useRouteQuery(schema)` that two-way-binds `{page, per_page, query, order_by, order, status, tags, list_id, …}` to `$route.query` with `router.replace`.
- Apply to Subscribers, Campaigns, Lists, Templates, Users, Bounces, Inbox.
- Make column headers sort links (upstream does `?order_by=email&order=asc`); today our headers are not sortable controls.
- Dashboard counters become links to the filtered views (upstream: "727 Blocklisted" → `/subscribers?status=blocklisted`).

### 4.3 List overview page + list analytics — **M–L (3–4 days)**
Upstream's list page (`/lists/:id`) has View/Edit tabs; View shows type/opt-in/tags/IDs, 4 stat cards (subscribers / confirmed / unconfirmed / unsubscribed, each linking to the filtered subscriber view), a subscriptions-vs-unsubscriptions line chart, campaign views chart, and the list's campaigns table.
- Backend: `GET /mailapi/lists/:id/analytics?from&to&interval` → daily buckets from `subscriber_lists.created/updated` (status transitions) and campaign views for campaigns targeting the list. Add indexes if needed.
- Frontend: new `ListOverview.vue`; current `ListForm.vue` becomes the Edit tab.

### 4.4 Bulk clear open/click activity — **S (1 day)**
`DELETE /mailapi/subscribers/:id/activity/{views|clicks}` and a bulk variant by selection/query; buttons on the contact activity tab and a bulk action on Subscribers. Permission `subscribers:manage`. Useful for GDPR requests.

### 4.5 Generated avatars — **S (½ day)**
Initials + deterministic hue from the record ID, in a shared `<entity-avatar>` used in Subscribers, Lists, Campaigns, Users, and the contact page. Grey "disabled" style for blocklisted/disabled records.

### 4.6 Media tags — Complete
JSON tags on the PocketBase `pictures` collection, with editing, search and exact tag filtering in the grid and editor picker. `PUT /mailapi/pictures/:id/tags` requires `media:manage` and accepts up to 50 tags of 64 characters each. An empty array clears tags.

---

## Part 5 — Visual review: listmonk v7 beta vs listpocket

Compared at 1280×800 on beta.listmonk.app (demo data) and a passive local copy of your data. Screenshots:
- upstream: `/Users/dani/.t3/userdata/browser-artifacts/browser-screenshot-beta-listmonk-app-*.png`
- listpocket: `/Users/dani/.t3/userdata/browser-artifacts/browser-screenshot-localhost-*.png`

### Where listpocket is ahead
- Far richer navigation and scope (Agent, Inbox, Boards, Tasks, Workflows, Approvals) with grouped sections and a "Jump to…" search.
- Dashboard tiles have more breakdown (opt-in types, unsubscribes) and a friendly empty state.
- Campaign rows show sent/clicks/unique opens + rate inline; SMS campaign entry point.
- Copy-to-clipboard affordances on emails, names and subjects.

### Where upstream is ahead (and worth copying)
1. **Density.** Upstream rows are ~68 px vs our 101–106 px; 10+ subscribers visible vs ~5. Vuetify defaults (36 px icon buttons, 48 px inputs, card-in-card search panels) cost a lot of space. Use `density="compact"` on tables/inputs and drop the bordered search card.
2. **Table overflow.** At 1280 px our Subscribers table (994 px) and Lists table (964 px) are wider than the 953 px container: the action column is clipped and a horizontal scrollbar appears. On a 390 px phone every list view is a sideways-scrolling table. Upstream fits at 1280 and collapses better on mobile. Fix: move per-row actions into a ⋮ menu (upstream does this), let name/email columns flex, and use a stacked card layout below `md`.
3. **Subscription status at a glance.** Upstream shows each list chip with a ✓ / ? / × status icon; ours shows plain list chips ("Properties", "Events") with no status.
4. **Linkable everything.** Upstream's counts, statuses, tags and list chips are links to filtered views; most of ours are static text (see 4.2).
5. **List detail page** (see 4.3). Ours goes straight to an edit form.
6. **Settings search** (see 4.1). Also our General tab ends with "AI Builder" and then "Language", which reads as misplaced; move AI Builder to the AI tab.
7. **Dashboard** · Completed in phase 19. Recent campaigns and System appear below the charts, subject to permissions.

### Bugs spotted in listpocket during the review
- **Lists table: "Created" column is empty for every list**, and "Updated" is empty for some (Test List, NMM Members).
- **Untranslated i18n keys** used as accessible names on list row actions: `campaigns.new` and `globals.buttons.import` (missing from `en.json`). Page `<title>` briefly shows `menu.overview` / bare `listpocket` before the language pack loads.
- **Nested interactive elements:** the campaign name link contains a Copy `<button>` (button inside `<a>`), so copying can also navigate and screen readers announce it oddly.
- **Pagination shown** on a 5-row Lists page.
- **Hyphenated help text** in Settings ("dis-played", "unsub-scription"): CSS `hyphens: auto` on hint text; set `hyphens: manual` there.
- "Subscribers all" column header on Lists only shows the unsubscribed count — rename (e.g. "Unsubscribed") or show the full breakdown.
- Campaigns: a **Draft** shows "Clicks 2 / opens 2" with "Sent 0" (likely test sends counted as campaign activity) — worth checking whether test-send tracking should be excluded.

### Suggested UI order
1. Bug list above (½–1 day, mostly small).
2. Table density + overflow + row ⋮ menus (1–2 days) — biggest visible improvement.
3. Settings search (4.1).
4. URL filters/sort + linkable counts (4.2).
5. List overview (4.3), then avatars, clear activity, media tags.

---

## Part 6 — Rich-text editor: TinyMCE vs upstream's Squire

**Upstream (v7):** replaced TinyMCE with [Squire](https://github.com/fastmail/Squire) (`squire-rte`, MIT, Fastmail's editor) + DOMPurify, wrapped in a `<richtext-editor>` web component (`static/admin/assets/js/richtext-editor.js` ~1,000 lines, `richtext/table.js`, `richtext/data.js`, `richtext.css`). Their own code re-implements what TinyMCE plugins gave them: block formats, align/indent, lists, colours, link dialog with `@TrackLink` toggle, anchors, image dialog (float/size, double-click to edit), resizable images, tables, find/replace, emoji + special-char grids, word count, source view with beautify, Ctrl+V paste of images/files straight into media, shortcuts.

**Pre-migration baseline:** TinyMCE **8.11** (`license_key: 'gpl'`) with 16 plugins, lazy-loaded on editor pages only. Measured build: **~1.5 MB raw / ~480 KB gzip** across 20 chunks (core 171 KB gz, theme 144 KB gz, emoji DB 29 KB gz, …). Upstream's replacement is roughly 40–50 KB gzip including their own code.

**Bug found and fixed now:** our toolbar still used TinyMCE 5 names (`formatselect styleselect fontsizeselect`, `fontsize_formats`). TinyMCE 6+ renamed them (`blocks styles fontsize`, `font_size_formats`) and silently drops unknown items, so the **paragraph/heading, styles and font-size dropdowns were missing** from the toolbar. Fixed in `RichtextEditor.vue`.

Follow-up in `d3047d2`
- `insert HTML` and "apply source" now use the component’s own editor instance.
- Vendored language packs in `frontend/public/static/tinymce/lang` now include 31 TinyMCE 8 translations.
- Each TinyMCE major has broken config silently (as above); upgrades need a manual audit.

### Options

| | Keep TinyMCE (fixed) | Port upstream's Squire editor |
|---|---|---|
| Editor payload | ~480 KB gz (lazy) | ~40–50 KB gz |
| Effort | done | **M–L, ~4–6 days** |
| Licence | GPL key; fine for an AGPL project | MIT + MPL/Apache; no key |
| Features | Everything today | Same set upstream ships; some (tables, find) are simpler |
| Go-template safety | Our `encodeGoTemplates`/`verify_html:false` path, proven | Must re-verify `{{ }}` survives DOMPurify + Squire (text and `href`); keep our encode/decode wrapper |
| Coupling to replace | `getAssistantSelection`, `mceInsertContent`, `setContent`, `.tox` styles in `style.scss`, 5 call sites (Campaign, TemplateForm, Editor, EmailComposeModal, HtmlVariableDialog) | — |
| Extras gained | — | Ctrl+V image paste to media, lighter DOM, styling under our control |

### Phase 18 — Migrate to Squire · Complete

Replace TinyMCE across the app with Squire and DOMPurify. Estimated effort is 4–6 days. Keep TinyMCE available during development until the compatibility checks pass. Existing campaign and template HTML must remain usable without a database migration.

- [x] **18.1 · Establish a baseline.** Use synthetic fixtures covering existing campaigns, templates, Go template expressions in text and attributes, tracked links, tables, floated images and inline styles. Record current output and bundle size.
- [x] **18.2 · Port the editor.** Adapt upstream’s editor, helpers and CSS with attribution. Preserve the Vue component’s props, events and methods, including per-instance focus, selection and HTML insertion. Use Vuetify theme tokens and translated controls.
- [x] **18.3 · Restore editing workflows.** Cover formatting, links and tracking, tables, images, source editing, find and replace, undo and redo, and the AI assistant. Connect pasted images to the PocketBase `uploadPicture` client and preserve draft content on upload failure.
- [x] **18.4 · Verify compatibility and HTML safety.** Test Go template encoding and decoding, `@TrackLink`, and rendered email output. Sanitize pasted and edited HTML, including source-mode changes. Verify unsafe scripts, event handlers and URL schemes are removed. Opening and saving an unchanged document must preserve its original bytes.
- [x] **18.5 · Check every integration.** Exercise Campaign, TemplateForm, Editor, EmailComposeModal and HtmlVariableDialog. Check two simultaneous editors, keyboard navigation, translated labels, dark mode and mobile layouts.
- [x] **18.6 · Switch and clean up.** Once the checks pass, remove TinyMCE dependencies, language packs and obsolete `.tox` styles. Run frontend tests and a production build, verify TinyMCE is absent from the output, and record the measured bundle size and verification results in the completion log.
