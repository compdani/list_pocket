# Remaining Performance Optimizations

This document tracks the verified performance items from the full-stack audit that remain after the first optimization pass.

Pass 2 status markers: `[x]` done, `[~]` partially done (see "Pass 2 Deferrals" at the bottom), `[-]` intentionally skipped.

---

## 1. High-Impact Items Not Yet Implemented

### Database & SQLite

1. [x] **Inbound email & SMS webhook full-table scans on `subscribers`**
   - `internal/core/inbound_email.go:319-344` (`MatchSubscriberByInboundEmail`): `WHERE LOWER(email) = ?` defeats `idx_subs_email` (BINARY collation), scanning `subscribers` on every inbound email.
     - **Fix:** Add an expression index `subscribers(lower(email))` (or query exact lowercased `email` if normalized on write, while preserving case-insensitive compatibility via expression index).
   - `internal/core/inbound_sms.go:276-349` (`MatchSubscriberByInboundSMS`) & `internal/core/subscribers.go:1238-1268` (`getSubscribersByNormalizedPhonesSQLite`): 6× nested `REPLACE(COALESCE(phone, ''), ...)` defeats `idx_subs_phone` and scans `subscribers` on every inbound SMS / WhatsApp lookup.
     - **Fix:** Add a normalized digits column or SQLite expression/generated index on stripped phone digits (plus last-10 suffix if needed) and query it directly.

2. [x] **Bulk subscriber update duplication & row-by-row PocketBase writes**
   - `cmd/subscribers_bulk.go:65,79,137,152` & `internal/core/subscribers_bulk.go:41,128,149-195`:
     - Both `BulkUpdateSubscribers` and `BulkAddSubscribers` look up all emails for permission checks, and then `BulkUpdateSubscribersByEmail` runs the exact same lookup query a second time.
     - `bulkUpdateSubscriberTags` loops inside 100-row transactions running `tx.FindFirstRecordByFilter("subscribers", "email = {:email}", ...)` + `tx.Save(rec)` one-by-one (up to 10,000 queries for 5,000 contacts).
     - **Fix:** Pass pre-resolved subscriber records into the core method instead of re-querying, and batch-load records per chunk using `IN (...)` instead of per-row `FindFirstRecordByFilter`.

3. [x] **Unchunked & non-transactional bulk deletes**
   - `internal/core/campaigns.go:784-875` (`DeleteCampaign`, `DeleteCampaigns`): executes 8 separate autocommit `DELETE` statements per campaign outside any transaction.
   - `internal/core/campaigns.go:1978-1995` (`DeleteCampaignViews`, `DeleteCampaignLinkClicks`), `internal/core/subscriptions.go:163-176` (`DeleteUnconfirmedSubscriptions`), `internal/core/inbound_spam.go:614-661` (`DeleteSpamInboundEmails`): unbounded single-statement deletes or unbounded ID fetches + per-record autocommit deletes holding the SQLite writer lock.
   - **Fix:** Wrap `DeleteCampaign`'s deletes in a transaction (chunking large child table deletes), chunk `DeleteCampaignViews` / `DeleteCampaignLinkClicks` / `DeleteUnconfirmedSubscriptions` via `WHERE rowid IN (SELECT rowid FROM ... LIMIT 5000)`, and batch `DeleteSpamInboundEmails` (e.g., `LIMIT 200` + batched attachment fetch).

### Backend Pipelines & Concurrency

4. [x] **Campaign sending pipeline throughput bottlenecks**
   - `internal/manager/pipe.go:139-197, 248-249`:
     - `NextSubscribers` renders all 1,000 templates sequentially on a single goroutine before enqueueing to workers.
     - `afterBatch` blocks on `p.wg.Wait()` for every message in the 1,000-message batch before fetching the next batch (a single slow SMTP/HTTP recipient stalls all workers).
   - `internal/manager/manager.go:773-778` & `internal/campaignledger/sqlite.go:459-466`:
     - Every sent message commits an individual autocommit `UPDATE campaign_send_ledger SET status='sent' ...`, serializing all concurrent workers on SQLite's single writer lock.
   - **Fix:**
     - Batch `MarkCampaignLedgerSent` updates (flush buffered subscriber IDs per campaign every ~50–100 ms or ~50–200 items in a single SQLite transaction, flushing cleanly on batch/campaign completion and shutdown).
     - Move `msg.render()` into the worker pool (or parallelize rendering) and allow prefetching/pipelining without stalling all workers behind one slow tail message.

5. [x] **Unbounded in-memory caches (long-running process leaks)**
   - `internal/manager/manager.go:95, 844-899` (`Manager.links`): caches every tracked URL forever with no cap.
   - `internal/flow/tmpl/tmpl.go:29-49` (`cache`): caches every compiled expression forever with no cap.
   - `internal/flow/web/fetch.go:51-52, 192-208` (`Fetcher.robots`): caches every fetched origin forever with no cap and has a thundering herd on concurrent misses to the same origin.
   - **Fix:** Bound all three with a fixed-capacity LRU/evicting cache (e.g., 10k for `links`, 4k for `tmpl.cache`, 2k for `robots`) and deduplicate concurrent `loadRobots` fetches per origin with `singleflight`.

6. [x] **Synchronous SMTP sends blocking HTTP handlers**
   - `cmd/auth.go:354-361` (`AuthForgotPassword` — also introduces a timing side channel on email existence).
   - `cmd/public.go:732-748` (`SelfExportSubscriberData`).
   - `cmd/subscribers.go:1035` (`makeOptinNotifyHook` → `notifs.Notify` → `emailMsgr.Push` on double-opt-in signups).
   - **Fix:** Enqueue forgot-password, opt-in confirmation, and self-export emails asynchronously via `a.manager.PushMessage` / bounded background sender (preserving test behavior where tests assert email delivery).

---

## 2. Partially Addressed Items (Follow-Up Improvements)

1. [x] **Batch SQLite commits for open-tracking writes**
   - `cmd/tracking_async.go`, `cmd/public.go:643-695`: Open-tracking writes now run asynchronously off the HTTP thread, but each event still executes an individual SQLite autocommit `INSERT`.
   - **Fix:** Batch queued open-tracking events into short SQLite transactions (e.g., flush up to 100 events or every 100 ms, with `waitTracking()` draining cleanly on shutdown/tests).

2. [~] **`ListConversations` full-history scan**
   - `internal/core/conversations.go:110-209`: Now uses 2 passes instead of 3 (combining total + unread), but still unions and sorts all historical rows across `inbound_email_replies`, `inbound_sms_events`, and `channel_events` on every inbox page load.
   - **Fix:** Consider a denormalized `conversations` summary table updated on message ingest (or add partial index on `channel_events(occurred_at) WHERE campaign = '' AND address != ''` and optimize the CTE scan if keeping it query-based).

3. [x] **Public archive response/template caching**
   - `cmd/archive.go:193-276`, `cmd/public.go:188-237`: Archive listings (`renderBody == false`) now skip body loads/compilation, but `/archive/{id}`, `/archive.xml`, and `/m/{campID}/{subID}` still recompile Go templates + Markdown on every request.
   - **Fix:** Add an LRU cache for compiled campaign templates keyed by `(campaignID, updatedAt)` and/or short-TTL cached archive responses + `Cache-Control: public, max-age=300`.

4. [x] **AI Campaign Builder SSE push instead of 500 ms polling**
   - `cmd/ai_campaign_builder.go:838-916` (`StreamAICampaignBuilderJob`): Still polls `a.aiBuilder.Get(jobID)` on a 500 ms `time.Ticker` and delays the initial snapshot until the first tick.
   - **Fix:** Send the initial job snapshot immediately on connect and notify active SSE subscribers via per-job signal channels on state/progress updates (with a heartbeat ticker for keepalive).

5. [x] **Short-TTL cache in `mcpPolicies()`**
   - `cmd/mcp.go:88-115`: `mcpCallerUser` now uses `HydrateAuthRecord`, but `mcpPolicies()` still runs `a.pb.FindRecordById(collection, p.ID)` on every MCP tool call.
   - **Fix:** Cache active-user / super-admin policy checks with a short TTL invalidated via PocketBase `users` save/delete hooks.

---

## 3. Medium & Low-Impact Items Not Yet Implemented

### Database & SQLite

1. [x] **`QueryTransactionalMessages` query shape** (`internal/core/tx_messages.go:78-134`):
   - Always `LEFT JOIN templates` even when `search == ""`, and runs 4 correlated subqueries per row (3 separate scans of `tx_message_views` + 1 of `tx_link_clicks`).
   - **Fix:** Skip the `LEFT JOIN`/`WHERE` in the count query when `search == ""`, and batch-aggregate view/click counts for the page's message IDs in 2 grouped queries.
2. [x] **`QueryBounces` window function** (`internal/core/bounces.go:158-236`):
   - Still uses `COUNT(*) OVER()`, forcing full window materialization before `LIMIT`/`OFFSET` even though `bounces(created)` is now indexed.
   - **Fix:** Separate `COUNT(*)` from the paginated query so `ORDER BY b.created DESC LIMIT ? OFFSET ?` stops early on the index.
3. [x] **`getDashboardChartsSQLite` caching** (`internal/core/dashboard.go:39-132`):
   - Uncached 30-day `COUNT(DISTINCT ...)` aggregation over `campaign_views` on every dashboard load.
   - **Fix:** Cache chart data (following `stats_cache.go`, invalidated/TTL-bounded) and/or add covering index `campaign_views(created, campaign_id, subscriber_id, is_suspected_privacy_open)`.
4. [x] **`ListContactTasks` & `ListBoards`/`GetBoard`** (`internal/core/crm.go:272-301`, `internal/core/boards.go:163-221`):
   - `ListContactTasks` wraps `datetime(t.due_at)` in `ORDER BY` despite canonical UTC ISO timestamps; sort directly on `t.due_at`.
   - `ListBoards` runs N+1 `boardStages` queries and `GetBoard` runs N+1 stage card queries with per-card correlated `open_tasks` subqueries; batch-aggregate stage counts and `open_tasks`.
5. [x] **Vacuum cron no-op** (`cmd/maintenance.go:87-95`):
   - `PRAGMA incremental_vacuum(1000)` is a no-op under default `auto_vacuum = NONE`; add `PRAGMA wal_checkpoint(TRUNCATE)` alongside `PRAGMA optimize=0x10002` so WAL size is bounded.
6. [x] **Minor DB over-fetching**:
   - `internal/core/lists.go:100-152` / `cmd/lists.go:42-46`: skip `attachListSubscriberCounts` when `minimal=true` or on public list routes.
   - `internal/core/templates.go:54-75`: project columns without `body`/`body_source` when `noBody == true` (and clear `BodySource`).
   - `cmd/catalogs.go:35, 83-96`: query `SELECT tag FROM <collection> ORDER BY tag` instead of `FindAllRecords`, and add an index on `pictures(created)`.

### Backend Runtime & HTTP

7. [x] **`Manager.lifecycle.RLock()` held over I/O + `attachMedia` duplication** (`internal/manager/manager.go:249-296, 970-982, 1023-1042`):
   - Load attachments *before* acquiring `lifecycle.RLock()`, make `attachMedia` idempotent (`if len(c.Attachments) > 0 { return nil }`), and avoid holding `RLock` across blocking channel sends where possible.
8. [x] **Transactional email template recompilation** (`internal/txemail/sender.go:108-179`):
   - Clone pre-compiled cached templates instead of re-parsing from source on every send, and cache default from-email resolution instead of calling `GetSettings()` per send.
9. [x] **Plugin body triple-buffering & unbounded acquire wait** (`internal/plugins/host.go:241-268`, `internal/plugins/webhook.go:114-121`, `internal/plugins/messenger.go:47`):
   - Expose `bodyBase64` (and/or `body`) lazily on JS request/response objects instead of eagerly allocating `bytes` + `string` + `base64` on every up-to-10 MB fetch/webhook.
   - Pass a bounded context (with `acquireTimeout` + shutdown cancellation) in `plugins.Messenger.Push`.
10. [x] **Agent mentions & context loading** (`cmd/agent.go:139-233`, `cmd/ai_assistant.go:45-92`):
    - Cache the static assistant tool map once on `App` instead of rebuilding ~30 tool definitions on every call.
    - Run the 7 mention queries (and attached context refs) concurrently with bounded parallelism, and use lightweight projections instead of full `httptest` encode/decode round-trips where feasible.
11. [x] **Untracked goroutines & uninterruptible bounce scanner** (`internal/flow/agent/agent.go:79-90`, `internal/bounce/bounce.go:107-139`):
    - Tie `agent.Runner.Start` to an app-scoped context, WaitGroup, and concurrency semaphore.
    - Give `bounce.Manager` a clean `Stop()` channel/context, ticker-based scan loop, and non-blocking/timed enqueue.
12. [~] **Auth/user CRUD & misc HTTP polish**:
    - `internal/auth/auth.go:218-247, 346-467`: pass already-loaded `*pbcore.Record` through `LoginUser` → `IssueClientAuth` and use `HydrateAuthRecord` in `APIMiddlewareRE`.
    - `cmd/users.go:136-263`: avoid double bcrypt + triple `users` saves on `CreateUser`/`UpdateUser`.
    - `internal/flow/chatgpt/store.go:95-109`: cache OAuth credentials in memory under `RWMutex` until near expiry.
    - `cmd/updates.go:44-60`: use a timed `http.Client`, `defer resp.Body.Close()` immediately, and `io.LimitReader`.
    - `cmd/campaigns.go:70-86`, `cmd/templates.go:38-50`, `cmd/tx.go:43-60`: avoid map marshal/unmarshal round-trip in request binders, close multipart files per iteration, and call `defer re.Request.MultipartForm.RemoveAll()` in multipart upload handlers.

### Frontend (`frontend/`)

13. [x] **Plugin host blocking initial route navigation** (`frontend/src/router/index.js:277-282`, `frontend/src/pluginHost/index.js:88-148`):
    - `await ensurePluginsLoaded()` blocks `router.beforeEach` (downloading the 962 KB raw / 213 KB gzip Vuetify component shim) whenever any UI plugin exists.
    - **Fix:** Only await `ensurePluginsLoaded()` inside `router.beforeEach` when `to.matched.length === 0` (deep link to a plugin route); otherwise trigger plugin loading asynchronously after initial render.
14. [x] **Settings & Templates lazy loading + reactivity**
    - `frontend/src/views/Settings.vue:105-115, 412-417`: lazy-load the 11 settings tab components with `defineAsyncComponent` and replace per-keystroke `JSON.stringify(this.form) !== this.formCopy` with dirty tracking or debounced comparison.
    - `frontend/src/views/Templates.vue:208` & `TemplateForm.vue:239`: lazy-load `TemplateForm` and `AICampaignBuilderDialog` modals.
15. [x] **Lists & CampaignAnalytics network waste**
    - `frontend/src/views/Lists.vue:338-352`: stop firing a redundant `getLists({ minimal: true, per_page: 'all', status: 'active' })` on every pagination/sort/search; only refresh minimal lists after create/edit/delete mutations.
    - `frontend/src/views/CampaignAnalytics.vue:635-648`: avoid fetching full `getCampaign(id)` HTML bodies when loading campaigns from `?id=...` (use minimal campaign metadata), and consolidate/batch analytics requests where practical.
16. [~] **LogView & WorkflowRun render overhead**
    - `frontend/src/components/LogView.vue:5-14`: pre-parse lines in a `computed` instead of running `filter` + regex inline on every render, and virtualize large logs (`<v-virtual-scroll>`).
    - `frontend/src/views/WorkflowRun.vue:33-75`: compute `pretty(...)` (`JSON.stringify(..., null, 2)`) lazily only when a `<details>` block is toggled open.
17. [-] **Assets, fonts & unused dependencies**
    - `frontend/index.html:8`: avoid render-blocking `<link href="/custom.css">` when no custom CSS is configured (only emit/inject when non-empty).
    - `frontend/package.json`: remove unused dependencies (`vue-chartjs`, `prismjs`, `indent.js`, `@codemirror/language-data`) if confirmed unused by plugins/tests.
    - `frontend/src/assets/style.scss` & Inter WOFF2 fonts (200 KB): optionally prune dead legacy Bulma/Buefy rules and subset Inter WOFF2 with `unicode-range`.

---

## 4. Intentionally Kept As-Is (Reference)

These items from the original audit were deliberately preserved during pass 1 to avoid breaking tests or UX expectations:
- **Admin `per_page` cap:** Only public `/archive*` is capped at 50; admin lists still allow `per_page=100` (required by existing tests/tables).
- **`WorkflowBuilder.vue` sync deep watcher:** Kept synchronous so rapid edit + navigate doesn't skip saving.
- **`Editor.vue` sync `js-beautify`/`turndown`:** Kept because content-type conversion is synchronous (and editor view is lazy-loaded). Rich text was later migrated from TinyMCE to Squire + DOMPurify in `listpocket-backport-plan.md` Phase 18; the old TinyMCE note no longer applies.
- **`cmd/public.go:712` (`SelfExportSubscriberData`):** Runs a different query from `hasSubRE`.

---

## 5. Pass 2 Implementation Notes & Deferrals

Implemented (highlights):
- Indexes (`000066_perf_indexes_2`): `subscribers(lower(email))`, phone digit / last-10 expression indexes (queries share `phoneutil.SubscriberDigitsSQL` / `SubscriberLast10SQL` so the planner matches them), `pictures(created)`, covering `campaign_views(created, campaign_id, subscriber_id, is_suspected_privacy_open)`, partial `channel_events(occurred_at) WHERE campaign = '' AND address != ''`.
- Campaign pipeline: bounded parallel render-ahead (`internal/manager/render_ahead.go`), low-water pipelining in `afterBatch` (falls back to the full `wg.Wait` for batching, fetch failures, no-progress and final batches), and group-committed ledger `sent` marks (`internal/manager/ledger_batch.go` + `campaignledger.MarkSentBatch`). Each worker still blocks until its own row is committed, so `MarkSent` durability before completion / pause / shutdown is unchanged.
- Open tracking: rows prepared off-thread and committed by a single writer in transactions of up to 100 (per-row fallback on failure); `waitTracking()` still waits for every queued hit to be committed.
- Async mail: forgot-password, self-export and opt-in notification mail go through a bounded background sender (`cmd/mail_async.go`), drained on shutdown and in tests via `waitBackgroundMail()`.
- Generic bounded LRU (`internal/lru`) used for manager links, flow expression cache, robots cache (+ singleflight), compiled campaign templates, tx-email templates and MCP policy verdicts.

Deferred / partially done:
- **`ListConversations` summary table (§2.2):** only the partial `channel_events` index was added (the existing CTE predicates already match it). A denormalized `conversations` table needs ingest hooks across three tables plus a backfill migration and reconciliation for deletes; too much risk for this pass.
- **Archive `Cache-Control` (§2.3):** not added; public archive pages can be edited/hidden by admins and a 5-minute shared cache would serve stale content. The compiled-template LRU removes the recompile cost instead.
- **`lifecycle.RLock` across channel sends (§3.7):** kept; it is what makes `Close()` safe against sends on closed channels, and sends are already interruptible via `m.stop`. Attachment loading was moved out of the lock.
- **Agent context refs (§3.10):** still loaded sequentially because the char-limit cutoff depends on order; mention queries run concurrently. The `httptest` round-trip projections were left as-is.
- **Auth (§3.12):** `IssueClientAuth` reuses the upserted record. `LoginUser` record pass-through, `HydrateAuthRecord` in `APIMiddlewareRE`, and the `cmd/users.go` double bcrypt / triple save were left alone because they change security-sensitive auth semantics. The request-binder map round-trip in `cmd/campaigns.go` / `cmd/templates.go` was also not changed (it normalizes legacy field shapes).
- **LogView virtualization (§3.16):** lines are pre-parsed in a `computed`; `<v-virtual-scroll>` was not adopted because log lines wrap to variable heights and the view auto-scrolls to the bottom. WorkflowRun now renders (and `JSON.stringify`s) step bodies only while their `<details>` is open.
- **§3.17 skipped at the time:** `frontend/index.html` and `frontend/package-lock.json` had uncommitted edits during that pass, so custom.css injection and dependency removal were not attempted then. Those working-tree edits were later committed; re-check current usage before removing dependencies. Font/SCSS pruning was not attempted (visual regression risk with no measurable gate).
