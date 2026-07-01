# Contract (consumption): Audit tab → BFF `/api/audit/*`

**Feature**: 028-audit-tab | **Direction**: this tab is a **client** of the BFF | **Server contract (source of truth)**: `specs/025-bff-audit/contracts/bff-audit-api.md` (which fans out to `client-auditor` 016/017). This file records **what the Audit tab sends and what it relies on** — it does not redefine the server contract.

All requests are same-origin `GET`s to `/api/...` (nginx proxies to `dashboard-api:8084`). Every JSON response crosses the scaffold's **validated fetch boundary** (`src/lib/api/fetcher.ts` → Zod `safeParse`); a response that fails validation is never rendered (notification + log + SWR error). The tab is **read-only** (FR-015) — only these `GET`s and `GET /api/me` are issued; no mutation.

---

## 1. `GET /api/audit/events` — query / page / live-tail

### Request the tab issues

Query string built from `AuditFilter` (data-model §3) using the **canonical** param names (no renaming):

| Param | When sent | Source |
|---|---|---|
| `start`, `end` | **always** (RFC3339) | resolved from the `range` preset or custom range (data-model §4); `end - start ≤ 7d` guaranteed client-side |
| `actor_type`, `actor_id`, `actor_name`, `action`, `target_type`, `target_id`, `target_name`, `result_status`, `correlation_id`, `source_service` | only when non-empty | the corresponding filter control / URL param |
| `page_size` | always `50` | fixed page size (FR-005) |
| `cursor` | backward paging only | previous page's `next_cursor` (via `useSWRInfinite`) |
| `after_id` | live-tail only | forward marker (data-model §6); mutually exclusive with `cursor` |

Example (first page): `GET /api/audit/events?start=2026-06-30T14:00:00Z&end=2026-07-01T14:00:00Z&actor_type=agent&result_status=denied&page_size=50`

Example (live-tail poll): `GET /api/audit/events?start=…&end=…&after_id=<opaque>&page_size=50`

### Response the tab expects (`200 OK`)

Validated against `AuditEventsResponseSchema`:

```json
{ "items": [ /* AuditEvent[] */ ], "next_cursor": "<opaque|''>", "elapsed_ms": 12 }
```

- `items` — full `AuditEvent` shape (data-model §1). Backward mode: newest-first. Forward mode: oldest-first (for prepend).
- `next_cursor` — opaque; `""` ⇒ no more (backward) or echoes the marker on an idle forward poll.
- `elapsed_ms` — shown as the query elapsed time (FR-006). **No `total` field** — result count is derived client-side (research R3).
- **Empty match** → `200 { items: [], next_cursor: "", elapsed_ms }` → explicit empty state (FR-013).

### Tab-side handling of these dependencies

| The tab relies on | Behavior |
|---|---|
| Cursor opacity | never parsed/minted; passed back verbatim as `cursor`/`after_id` |
| Stable ordering `(timestamp DESC, id DESC)` | backward paging correctness (no dup/skip, SC-003) |
| Forward `after_id` returns only strictly-newer, ascending | prepend in order; dedupe-by-id backstop (R6) |
| `elapsed_ms` present on every response | result-set metadata (FR-006) |

### Errors the tab tolerates

The 7-day cap is enforced **client-side** (never sends `end-start>7d`), so `window_too_large`/`invalid_time_range` from the query path are not expected in normal use. Any `4xx`/`5xx` (incl. `502 upstream_unavailable`) surfaces the **retry-able error state** (`mutate()` to retry), never a silent failure (FR-013 / SC-008). The tab does not depend on the specific `error` code strings for the query path (it treats them as a generic load failure) — consistent with the server contract's note that the two endpoints use different vocabularies.

---

## 2. `GET /api/audit/events/export` — streaming export

### Request the tab issues

Triggered by a **native browser download** (transient `<a href download>` navigation, R7), **not** `fetch` — so the body streams straight to disk.

| Param | When sent | Source |
|---|---|---|
| `format` | **always** `csv` \| `jsonl` | the chosen export action |
| `start`, `end` + the 10 field filters | same as §1 (minus `cursor`/`after_id`/`page_size`) | current `AuditFilter` — export honors the exact on-screen filters (FR-011, SC-005) |

Example: `GET /api/audit/events/export?format=csv&start=…&end=…&actor_type=agent`

### Response the tab relies on (`200 OK`, streamed)

- Streamed body (chunked; no `Content-Length`) — the browser writes it to disk incrementally (US4 "streams rather than assembling first").
- `Content-Type` `text/csv; charset=utf-8` (csv) / `application/x-ndjson` (jsonl) and the server fallback `Content-Disposition` are preserved by the BFF; the tab **overrides the filename** client-side via the anchor `download` attribute: `audit-<YYYYMMDD-HHMMSS>-<format>.<ext>` (FR-011). (Same-origin ⇒ the override applies.)
- Empty result → still `200` (header-only CSV / empty JSONL) → a normal (empty) file.

### Tab-side guards (before any request)

| Guard | Behavior |
|---|---|
| 7-day cap | `validateRange` runs first; if `end-start>7d`, **block with a clear error and start no download** (FR-011, SC-005). This is the primary gate; the BFF `window_too_large` relay is a backstop. |
| Format | only `csv`/`jsonl` are offered (no way to send an unsupported format). |
| Mid-stream failure | if the BFF aborts the stream (its documented mid-stream behavior), the browser shows a broken/incomplete download — the tab does not present it as a completed export. |

---

## 3. `GET /api/me` — operator identity (scope only)

Fetched via `useValidatedSWR('/api/me', OperatorSchema)`. Used **only** to derive `operatorScope` for saved-view storage keys (data-model §5/§7) — **never** for authorization (the mesh/BFF owns that). Response: `{ "name": string, "email": string }`. If unavailable, saved views fall back to a neutral scope and reconcile once identity resolves; they never leak across operators.

---

## 4. Contract test checklist (drives the tab's Vitest specs)

- [ ] Query request includes `start`/`end` + `page_size=50` and only the non-empty field filters, using canonical names (US1).
- [ ] `200 { items, next_cursor, elapsed_ms }` renders the table; `elapsed_ms` + loaded-count shown (FR-006).
- [ ] Backward paging sends the prior `next_cursor` as `cursor`; accumulates without dup/skip; stops on `next_cursor === ""` (SC-003).
- [ ] `200 { items: [] }` → explicit empty state, not an error (FR-013).
- [ ] Any non-2xx → retry-able error state; `mutate()` re-requests (SC-008).
- [ ] Malformed event payload → boundary notification + no render (constitution V).
- [ ] Live-tail sends `after_id` (not `cursor`), keeps current filters, prepends only new ids (R6).
- [ ] Export navigates to `/api/audit/events/export?format=…&<filters>` with the download filename `audit-<ts>-<format>.<ext>`; range > 7d blocks with no navigation (SC-005).
- [ ] `/api/me` result scopes the saved-views storage key (SC-006).
