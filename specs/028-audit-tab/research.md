# Research: Operator Dashboard — Audit Tab

**Feature**: 028-audit-tab | **Date**: 2026-07-01 | **Input**: [spec.md](./spec.md) | [plan.md](./plan.md)

The spec's Assumptions declare the stack and upstream contracts **settled** (scaffold #33/020, BFF audit #29/025, BFF meta/identity #30/022). There are therefore **no `[NEEDS CLARIFICATION]` on the stack**. Research here resolves the remaining **design** questions: how the tab realizes each capability on the existing seams, and how it reconciles two spec expectations with the actual BFF contract (the missing total count and the live-tail cursor seed). Each decision uses **Decision / Rationale / Alternatives considered**.

---

## R1 — Feature module placement

**Decision**: Add a self-contained module at `web/dashboard/src/features/audit/`. Replace the empty `src/routes/AuditRoute.tsx` placeholder with a thin entry that renders `<AuditPage/>` from the module. Do **not** touch `src/app/routes.tsx`, `src/lib/*`, or any sibling tab.

**Rationale**: Keeps the scaffold's router table and the three shared seams unchanged; isolates the tab from the concurrently-authored Users (#34) and Sessions (#35) tabs (the only cross-tab coupling is the URL contract). A `features/<tab>/` folder is a conventional, additive React layout that each sibling tab can adopt independently without collision.

**Alternatives considered**:
- *Put everything in `src/routes/AuditRoute.tsx`* — rejected: one giant file violates Principle III layer separation and is untestable per concern.
- *Add tab code under `src/lib/`* — rejected: `src/lib` is the generic, tab-agnostic plumbing (scaffold contract); tab-specific schemas/hooks belong to the feature.

---

## R2 — Cursor pagination

**Decision**: Use `useSWRInfinite` (from `swr/infinite`, already installed) with a `getKey(pageIndex, previousPage)` that returns the `/api/audit/events?…` URL carrying the previous page's `next_cursor` as `cursor`; the page fetcher is the **shared** `fetcher(url, AuditEventsResponseSchema)` so every page crosses the same Zod boundary. Pages accumulate ("Load more"); stop offering more when the latest page's `next_cursor === ""`. Fixed `page_size=50` (FR-005). Backward mode ⇒ newest-first, `(timestamp DESC, id DESC)` — supplied by the BFF/auditor.

**Rationale**: `useSWRInfinite` is purpose-built for cursor pagination, already in the dependency tree (zero new deps), and preserves the validated-boundary invariant by reusing `fetcher`. Accumulate-and-"Load more" matches the opaque backward-cursor walk and guarantees no dup/skip because each page continues from the prior `next_cursor` (SC-003).

**Alternatives considered**:
- *Manual cursor + `useState` accumulation calling `fetcher` directly* — works but re-implements SWR's caching/revalidation/dedup; more code, no benefit.
- *Offset/page-number pager* — rejected: the BFF is cursor-only; there is no offset param, and offsets would drift as new events arrive.
- *A new `useValidatedSWRInfinite` in `src/lib`* — rejected as speculative (Principle IV); the tab can call `useSWRInfinite(getKey, url => fetcher(url, schema))` inline.

---

## R3 — "Result count" with no server-side total

**Decision**: Display the count of **currently-loaded** events, plus a "+ more" / "load more" affordance while `next_cursor` is non-empty; always display `elapsed_ms` from the latest response. Document that there is no server grand-total.

**Rationale**: `GET /api/audit/events` returns `{ items, next_cursor, elapsed_ms }` — **no total-count field** (verified against `specs/025-bff-audit/contracts/bff-audit-api.md` and the 016 downstream contract). FR-006 ("result count and elapsed time") is honored by the loaded-count + more-indicator + `elapsed_ms`; a true grand total would require a BFF/auditor change (out of scope, spec says upstream contracts are fixed).

**Alternatives considered**:
- *Client-side count-all by walking every page before rendering* — rejected: defeats pagination, unbounded latency/memory, contradicts streaming/paged intent.
- *Fabricate an estimate* — rejected: would be a silent inaccuracy (constitution V).

**Risk**: Low. Flagged in plan Assumptions & Risks; if a real total is later mandated it is an upstream change, not a tab change.

---

## R4 — Time-range model (24h default, 7-day cap)

**Decision**: Represent the time range in the URL as a `range` preset param — `1h | 6h | 24h | 7d | custom` (default `24h`) — plus optional `start`/`end` (RFC3339) used only when `range=custom`. At query/export time, resolve the preset to concrete RFC3339 `start`/`end` (Day.js) sent to the BFF. Enforce the **7-day cap client-side**: a custom span `end - start > 7 days` (and any preset already ≤ 7d) is rejected before building the request, with a clear inline message; exactly-7-days is allowed.

**Rationale**: A relative default (`now-24h`) cannot be stored as a static URL default, so a preset token keeps links clean and shareable while remaining relative; custom ranges store explicit timestamps for exact reproducibility (FR-004). Client-side capping satisfies FR-003/FR-011 ("rejected with a clear message and NOT queried/exported"); the BFF `window_too_large` relay remains a backstop. `@mantine/dates` provides the custom date-time range control.

**Alternatives considered**:
- *Always store absolute `start`/`end` in the URL* — rejected: a shared link would freeze "last 24h" to a stale absolute window; presets keep shared links live.
- *Rely only on the BFF cap* — rejected: violates FR-003 (must not query) and gives a worse UX (round-trip + relayed error instead of an inline block).

---

## R5 — URL filter-state synchronization

**Decision**: Reuse the scaffold's `useFilterState(schema, defaults)` with an `AuditFilter` Zod object covering all 11 filters (`actor_type, actor_id, actor_name, action, target_type, target_id, target_name, result_status, correlation_id, source_service`, plus `range`/`start`/`end`) and page cursor state kept out of the URL. Filter param names match the BFF/auditor canonical names 1:1 so a URL maps directly to a query. Malformed/unknown values degrade per-field: `parseFilters` already runs `safeParse` per field and drops values that don't validate; unknown params are ignored.

**Rationale**: FR-004 (URL round-trip + cross-tab deep links) is exactly what `filterState.ts` provides; matching the canonical param names means a deep link from the Sessions tab ("View audit events" with `target_type`/`target_id` or `correlation_id`) needs no translation. Per-field `safeParse` gives the FR-004 / edge-case "degrade gracefully on unknown/invalid filter values" behavior for free (SC-002).

**Alternatives considered**:
- *Custom query-string codec* — rejected: duplicates the tested scaffold helper.
- *Store filters in component state only* — rejected: breaks bookmark/share/deep-link (FR-004).

---

## R6 — Live tail (forward `after_id`)

**Decision**: A dedicated `useLiveTail` hook (not SWR `refreshInterval`) that, when enabled: seeds the forward marker from the **current view's `next_cursor`** and then, on a ~2s `setInterval`, issues `GET /api/audit/events?…&after_id=<marker>` (same active filters), receives strictly-newer events oldest-first, **prepends** them, and advances the marker to the response's `next_cursor` (which, in forward mode, echoes the marker on an idle poll). The tab maintains a `Set` of shown event ids and **prepends only ids not already present** (dedupe backstop). A `setTimeout` disables the tail after **10 minutes**; re-enabling restarts both the interval and the 10-minute window. Opening the drawer / Copy JSON does not touch the tail's timers.

**Rationale**: Forward `after_id` is the auditor's live-tail mechanism (016 contract); polling ~2s meets SC-004 ("within ~2s"). The 016 doc's seed guidance (use a backward `next_cursor`, which marks the oldest page item) is **ambiguous** for "prepend only genuinely new events"; making **dedupe-by-id** the correctness guarantee makes the tail robust regardless of exact seed/echo semantics (no dup, no reorder — FR-010 / spec Edge Cases). Cursors are opaque, so the client cannot mint a marker from an event id — it must chain server tokens, which this design does.

**Alternatives considered**:
- *SWR `refreshInterval` on the events key* — rejected: it replaces the page data on each tick; it cannot prepend/accumulate or preserve scroll and existing rows (FR-010 "without clearing or reordering").
- *WebSocket/SSE* — rejected: the BFF exposes neither; polling is the delivered contract.
- *Trust the cursor chain without dedupe* — rejected: the seed ambiguity could re-surface already-shown events; dedupe removes that risk.

**Risk**: Low, backstopped by dedupe. Flagged in plan Assumptions & Risks.

---

## R7 — Streaming export (CSV / JSONL)

**Decision**: `triggerExport(filters, format)` first re-validates the 7-day cap (block with a clear notification and **no** download if exceeded — FR-011/SC-005). Otherwise it builds `GET /api/audit/events/export?format=<fmt>&<resolved filters>` and triggers a **native browser download** via a transient `<a href download>` element whose `download` attribute is `audit-<YYYYMMDD-HHMMSS>-<format>.<ext>` (Day.js timestamp; `.csv`/`.jsonl`). It does **not** `fetch` the body into a `Blob`.

**Rationale**: Anchor-`href` navigation lets the browser stream the response straight to disk, so a very large export starts immediately and is never buffered in the tab (US4 "streams rather than requiring the whole result set to be assembled first"; SC-005). The `download` attribute overrides the server's fallback `Content-Disposition` filename with the required client pattern; this override works because `/api/*` is same-origin (nginx proxy). This is the one place the tab performs a browser navigation instead of going through the SWR fetch boundary — documented as an intentional Principle-III exception (it is a download, not a data read into the app).

**Alternatives considered**:
- *`fetch` → `res.blob()` → `URL.createObjectURL`* (the prototype's `downloadBlob`) — rejected: buffers the entire result set in memory, defeating streaming and risking OOM on large exports.
- *Streams API + `showSaveFilePicker`* — rejected: non-universal browser support; unnecessary complexity for a same-origin attachment.

---

## R8 — Event drawer, Copy JSON, group-by-correlation-id

**Decision**: Mantine `Drawer` (right side, keyboard-dismissable) opened on row select. It renders **all** event fields flattened into a key/value list — including nested `actor`/`target`/`result`/`source` (as dotted keys) and each `metadata` entry — plus a "Copy JSON" action that copies `JSON.stringify(event, null, 2)` and a "Group by correlation ID" action that sets the `correlation_id` filter to the event's `correlationId` (updating the URL, which re-queries). A copy-correlation-id affordance appears both in the table cell and the drawer.

**Rationale**: Directly satisfies FR-007/FR-008/FR-009 and US2. Reusing the URL filter as the group-by mechanism means "group by correlation ID" is itself a shareable/bookmarkable view (SC-007) and reuses the same query path — no separate code path.

**Alternatives considered**:
- *Modal instead of drawer* — rejected: the spec (and prototype) specify a side drawer; a drawer preserves the table context.
- *A distinct grouped-render mode (like the prototype's client-side grouping)* — rejected: re-querying with `correlation_id` uses the server's authoritative correlation set (surfaces the full pair even if not on the current page) and stays consistent with the filter model.

---

## R9 — Saved views (operator-scoped, browser-local)

**Decision**: Persist an array of `SavedView { id, name, filters }` in `localStorage` via the scaffold `preferences` helper, under a key scoped to the operator: `audit-saved-views:<operatorScope>` (the helper namespaces it to `ak-audit-saved-views:<scope>`), where `<operatorScope>` is the `/api/me` `email` (or `name` when email is empty). CRUD: save (capturing the current `AuditFilter`), apply (write filters → URL in one action), rename, delete. Name collision on save → **reject with a clear message** (deterministic; requires a unique name). All reads/writes go through the never-throwing preference helpers (graceful degradation).

**Rationale**: FR-012/US5 require operator-scoped, browser-local, never-server persistence; the scaffold helper already provides namespaced, degradation-safe storage. Keying by the `/api/me` identity guarantees a different operator does not see another's views (SC-006). Reject-on-collision is the simplest predictable policy the spec allows ("overwrite or reject with a clear message") and avoids ambiguous duplicates.

**Alternatives considered**:
- *Overwrite on collision* — acceptable per spec but chosen against as the default because silent overwrite is more surprising than a clear "name in use" message; can be revisited in implementation if UX prefers a confirm-overwrite.
- *Server-side saved views* — rejected: FR-012 forbids server sync.
- *Global (non-scoped) key* — rejected: would leak views across operators (SC-006).

---

## R10 — Clipboard affordances

**Decision**: Use `@mantine/hooks` `useClipboard` for correlation-id and Copy-JSON actions; on success show a brief Mantine success notification, on failure (clipboard unavailable / permission denied) show a clear error notification. Never show a false success.

**Rationale**: FR-014 and the "copy without clipboard access" edge case require explicit success/failure feedback. `useClipboard` exposes copied/error state and integrates with the notification surface already provided by the scaffold.

**Alternatives considered**:
- *Raw `navigator.clipboard.writeText` without feedback* — rejected: could appear to succeed on failure (violates the edge case + constitution V).

---

## R11 — Loading / empty / error states + retry

**Decision**: A small shared `states.tsx` presenter set (Loading, Empty, Error-with-retry) used across the table, pagination, live tail, and drawer. Derive them from SWR's `isLoading`/`error` and `useSWRInfinite`'s paging state; retry calls `mutate()`. Empty (`items: []`) renders an explicit "no events" state, never an error. Because the 7-day cap is enforced client-side, a `window_too_large` response should not occur; any other backend 4xx/5xx (incl. `502 upstream_unavailable`) renders the retry-able error state with a generic message.

**Rationale**: FR-013/SC-008 require consistent loading/empty/error states with retry across every surface. The scaffold's `fetcher` throws `HttpError`/`ValidationError`, giving SWR an `error` to branch on; `mutate()` is the natural retry.

**Alternatives considered**:
- *Parse and surface each downstream `error` code (`invalid_cursor`, etc.) individually* — deferred: since the tab controls cursors and enforces the cap, these are unexpected; a generic retry message is sufficient. Enriching the shared `fetcher` to attach the parsed `{error,message}` body is possible but would modify a shared scaffold file — out of scope unless a story needs a specific code surfaced.

---

## R12 — Testing strategy

**Decision**: Per-user-story Vitest + Testing-Library specs under `web/dashboard/tests/features/audit/` (mirrors 020's `tests/` layout). Stub the network at `global.fetch`; wrap components in `MantineProvider` + a memory router (as `appshell.test.tsx` does) and reset the SWR cache per test (`SWRConfig` with `provider: () => new Map()`). Use fake timers for live-tail interval/auto-off. Authoring order: filter/URL round-trip → pagination → drawer → live tail → export → saved views, each test written before its unit (TDD). The Principle-I Testcontainers deviation is the documented, 020-precedent C1; full-stack e2e is the epic integration effort.

**Rationale**: Matches the scaffold's established test conventions and the constitution's Test-First principle (adapted). Fetch-stubbing keeps tests deterministic and hermetic; fake timers make the 10-minute auto-off testable in milliseconds.

**Alternatives considered**:
- *MSW (Mock Service Worker)* — viable and cleaner for many stubs, but adds a dev dependency and setup; direct `fetch` stubbing is sufficient and dependency-free (Principle II). Can be adopted later if stub volume grows.
- *Playwright e2e in this feature* — rejected: no e2e harness is pinned by #16 for the tabs; full-stack coverage is the epic integration effort.

---

## Resolved unknowns summary

| # | Question | Resolution |
|---|---|---|
| R1 | Where does the tab live? | `src/features/audit/`; thin `AuditRoute` entry |
| R2 | How to paginate the cursor API? | `useSWRInfinite` reusing the shared validated fetcher |
| R3 | How to show a "result count" with no total? | loaded-count + "more" indicator + `elapsed_ms` |
| R4 | How to model the 24h default / 7-day cap in the URL? | `range` preset + custom `start`/`end`; client-side cap |
| R5 | How to sync 11 filters to the URL + deep link? | scaffold `useFilterState` + `AuditFilter` schema; per-field degrade |
| R6 | How does live tail work + stay correct? | forward `after_id` chain, ~2s, prepend, dedupe-by-id, 10-min auto-off |
| R7 | How to stream the export with a custom filename? | native `<a download>` navigation + client 7-day block |
| R8 | Drawer + Copy JSON + group-by-cid? | Mantine Drawer, flattened kv, `useClipboard`, `correlation_id` filter |
| R9 | Saved views storage + scoping? | `preferences` localStorage, keyed by `/api/me` identity; CRUD; reject dup names |
| R10 | Clipboard success/failure feedback? | `useClipboard` + notifications |
| R11 | Loading/empty/error/retry? | shared `states.tsx`, SWR `isLoading`/`error`/`mutate` |
| R12 | Test approach? | per-story Vitest + Testing Library, fetch-stubbed, fake timers |

No `[NEEDS CLARIFICATION]` remain. Ready for Phase 1 design artifacts.
