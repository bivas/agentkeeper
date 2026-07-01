# Data Model: Operator Dashboard — Audit Tab

**Feature**: 028-audit-tab | **Date**: 2026-07-01 | **Input**: [spec.md](./spec.md) | [plan.md](./plan.md) | [research.md](./research.md)

This feature introduces **no database and no server-side persistence**. The "data model" is the set of **client-side TypeScript/Zod shapes** the tab defines. Persistent state lives only in the **URL query string** (filter state, shareable) and **`localStorage`** (saved views, operator-scoped). Wire shapes are **validated at the fetch boundary** with Zod (scaffold `fetcher`), so the runtime types are the Zod-inferred types.

All shapes live in `web/dashboard/src/features/audit/schemas.ts` (Zod) and `filters.ts` (filter/time-range logic), except where noted.

> Domain schemas for `AuditEvent` and the filter set were **deliberately deferred by the scaffold** (`specs/020-frontend-scaffold/data-model.md` §Deferred → "Audit tab (#36)"). This feature supplies exactly those schemas plus its saved-view shape — no new generic plumbing.

---

## 1. AuditEvent (wire → validated, read-only)

The immutable audit record the tab displays, relayed verbatim by `GET /api/audit/events` from `client-auditor` (016 shape). Zod-validated at the boundary; never mutated.

| Field | Type | Notes |
|---|---|---|
| `id` | string (UUID) | stable identity; used as the React key **and** the live-tail dedupe key (R6) |
| `timestamp` | string (RFC3339) | rendered absolute + relative-time tooltip (FR-007); parsed with Day.js |
| `schemaVersion` | string | e.g. `"1.0"`; shown in the drawer |
| `action` | string | e.g. `secret.read` |
| `actor` | object | `{ id, type, name, roles: string[] }` — `type` drives the actor type indicator (FR-007) |
| `target` | object | `{ id, type, name }` (fields may be absent for some events) |
| `result` | object | `{ status, reason? }` — `status` drives the result badge (FR-007) |
| `source` | object | `{ service, instance? }` — `service` is the `source_service` filter value |
| `correlationId` | string | truncated + copyable in the table; powers group-by-correlation (FR-009) |
| `metadata` | record<string, unknown> | free-form key/value; flattened into the drawer (FR-008) |

**Zod sketch** (illustrative, not final code):

```text
AuditActor   = z.object({ id: z.string(), type: z.string(), name: z.string(), roles: z.array(z.string()).optional() })
AuditTarget  = z.object({ id: z.string(), type: z.string(), name: z.string() }).partial().optional()
AuditResult  = z.object({ status: z.string(), reason: z.string().optional() })
AuditSource  = z.object({ service: z.string(), instance: z.string().optional() })
AuditEvent   = z.object({ id, timestamp, schemaVersion, action, actor: AuditActor,
                          target: AuditTarget, result: AuditResult, source: AuditSource,
                          correlationId: z.string(), metadata: z.record(z.unknown()).optional() })
```

**Validation rules**: A response event failing `AuditEvent` parse triggers the scaffold boundary behavior (Mantine notification + `console.error(rawPayload, issues)` + SWR `error`); it is **never** rendered (FR-013, constitution V). Optional/absent nested fields render as "—" in table/drawer.

**State transitions**: None — immutable, read-only (FR-015).

---

## 2. AuditEventsResponse (wire → validated)

The body of `GET /api/audit/events`, relayed unchanged from the auditor.

| Field | Type | Notes |
|---|---|---|
| `items` | `AuditEvent[]` | this page's events; backward mode newest-first, forward (live-tail) oldest-first |
| `next_cursor` | string | opaque continuation token; `""` = no more (backward) / echoes marker (forward). See §6. |
| `elapsed_ms` | number | server-measured query duration; shown per result set (FR-006) |

> **No `total` field.** FR-006's "result count" is derived client-side as the number of loaded events, with a "+ more" indicator while `next_cursor !== ""` (research R3). There is no server grand total.

**Empty result**: `{ items: [], next_cursor: "", elapsed_ms: n }` → explicit empty state, not an error (FR-013 / spec Edge Cases).

---

## 3. AuditFilter (URL-synced, per-view)

The eleven structured filters (FR-001) that define a query, mirrored to the URL (FR-004) via the scaffold `useFilterState`. Ten are exact-match strings; the eleventh is the time range (§4). **No free-text field** (FR-002).

| URL param | Type | Default | Maps to (BFF/auditor) |
|---|---|---|---|
| `actor_type` | string | `""` (omitted) | `actor.type` exact |
| `actor_id` | string | `""` | `actor.id` exact |
| `actor_name` | string | `""` | `actor.name` exact |
| `action` | string | `""` | `action` exact |
| `target_type` | string | `""` | `target.type` exact |
| `target_id` | string | `""` | `target.id` exact |
| `target_name` | string | `""` | `target.name` exact |
| `result_status` | string | `""` | `result.status` exact |
| `correlation_id` | string | `""` | `correlationId` exact (group-by target) |
| `source_service` | string | `""` | `source.service` exact |
| `range` / `start` / `end` | see §4 | `range=24h` | resolved → `start`,`end` (RFC3339) |

**Rules**:
- Param names are the **canonical** BFF/auditor names 1:1 → a URL maps directly to a query with no translation (enables cross-tab deep links, FR-004).
- Default/empty values are **omitted** from the URL (scaffold `serializeFilters`), keeping links clean.
- Unknown/malformed values **degrade per-field** — `parseFilters` `safeParse`s each field and drops invalid ones; unknown params are ignored (FR-004 / edge case).
- Filters combine with **AND** (BFF/auditor semantics).
- **Cursor state is NOT in the URL** — pagination is session-local (opaque tokens would pollute shareable links and are stale-prone).

**State transitions**: `setFilters(next)` writes to the URL (React Router `useSearchParams`, `replace: true`); reload/share re-reads identical state; applying a saved view or "group by correlation id" is just a `setFilters` call.

> **Correlation Group** (spec Key Entities): not a distinct shape — it is realized implicitly as the result set of an `AuditEventsResponse` (§2) query with `correlation_id` set to a single value. "Group by correlation ID" (FR-009) is simply `setFilters({ ...filters, correlation_id: event.correlationId })` followed by the normal query re-run; a correlation id with one matching event returns that one event, not an error (spec Edge Cases).

---

## 4. TimeRange (part of AuditFilter; resolved to `start`/`end`)

| Aspect | Rule |
|---|---|
| URL shape | `range` ∈ `{1h, 6h, 24h, 7d, custom}` (default `24h`); when `range=custom`, `start` + `end` (RFC3339) are also present |
| Resolution | at query/export time, presets resolve to `end = now`, `start = now - preset` (Day.js); `custom` uses the stored `start`/`end` |
| Cap (FR-003/FR-011) | `end - start ≤ 7 days` — enforced **client-side** before any query/export; exactly 7 days allowed; > 7 days rejected with a clear message and **not** sent |
| Default | absent `range` ⇒ `24h` (last 24 hours, FR-003) |

**Validation**: `validateRange(filter) → { start, end } | { error }`. Called before building the events key **and** before export (single source of truth).

---

## 5. SavedView (localStorage-persisted, operator-scoped)

A named filter combination the operator reuses (FR-012, US5). Stored via the scaffold `preferences` helper.

| Field | Type | Notes |
|---|---|---|
| `id` | string | generated (e.g. `crypto.randomUUID()`); stable across rename |
| `name` | string | operator-supplied; unique within the operator's list (collision → reject, R9) |
| `filters` | `AuditFilter` | the captured 11-filter set incl. time range (preset or custom) |

**Storage**:
- Key: `audit-saved-views:<operatorScope>` (helper namespaces to `ak-audit-saved-views:<scope>`), where `<operatorScope>` = `/api/me` `email` (or `name` if email empty).
- Value: `SavedView[]` (JSON).
- All access via `getPreference`/`setPreference`/`removePreference` (never throw; graceful degradation).

**Operations & transitions**:
- `save(name)` → append if name unused (else reject with message) → persist.
- `apply(view)` → `setFilters(view.filters)` (URL updated in one action).
- `rename(id, name)` → update name (unchanged filters) → persist.
- `delete(id)` → remove → persist.
- Persist across sessions for the same operator in the same browser; **never** sent to the server (FR-012); invisible to a different operator identity (SC-006).

---

## 6. Cursor / LiveTailState (in-memory, session-local)

Pagination and live-tail bookkeeping — never persisted, never in the URL.

| Aspect | Rule |
|---|---|
| Backward paging | `useSWRInfinite`; page N+1 key carries page N's `next_cursor` as `cursor`; stop when `next_cursor === ""` (R2, FR-005) |
| Live-tail marker | forward `after_id`; seeded from the current view's `next_cursor`; advanced to each poll's `next_cursor` (echoes marker when idle) (R6) |
| Interval | ~2000 ms `setInterval` while enabled (FR-010, SC-004) |
| Auto-off | `setTimeout` 10 min (600000 ms); re-enable restarts interval + window (FR-010) |
| Dedupe | `Set<id>` of shown event ids; prepend only ids not already present (no dup/reorder) |
| Filter coupling | each poll rebuilds the events URL with the **current** `AuditFilter` (filters stay in effect, FR-010) |
| UI independence | opening the drawer / Copy JSON does not reset the interval or the 10-min window (spec Edge Cases) |

**State**: `{ enabled: boolean, marker: string, seenIds: Set<string>, startedAt: number }`.

---

## 7. Operator (wire → validated; scope source only)

From `GET /api/me` (022 contract), used **only** to scope saved-view storage (§5). Not used for authorization.

| Field | Type | Notes |
|---|---|---|
| `name` | string | display name; fallback scope key when `email` is empty |
| `email` | string | preferred scope key; may be `""` |

`Operator = z.object({ name: z.string(), email: z.string() })`. `operatorScope = email || name || "anonymous"`.

---

## 8. ExportRequest (transient; not a stored entity)

Describes an export trigger (US4). No response model — the browser streams the file to disk (R7).

| Field | Type | Notes |
|---|---|---|
| `format` | `'csv' \| 'jsonl'` | → `format` query param + file extension |
| `filters` | `AuditFilter` | resolved to the same `start`/`end` + field filters as the on-screen query (FR-011) |
| `filename` | string | `audit-<YYYYMMDD-HHMMSS>-<format>.<ext>` (Day.js), applied via the anchor `download` attribute |

**Rule**: `triggerExport` calls `validateRange` first; if the range exceeds 7 days it **blocks with a clear error and no download** (FR-011/SC-005).

---

## Relationships

```text
URL query params  ──parseFilters──>  AuditFilter  ──validateRange──> {start,end}
        ▲                                  │
   serializeFilters                        ├─ buildEventsKey(cursor|after_id) ─> useSWRInfinite / useLiveTail
        │                                  │        │ fetcher(url, AuditEventsResponseSchema)  [validated boundary]
   setFilters(next) <── apply(view) ──┐    │        ├─ valid   → AuditEventsResponse.items : AuditEvent[]  → table / prepend
        │                             │    │        └─ invalid → notification + console.error → SWR error → retry state
   group-by-cid / saved view ─────────┘    │
                                           └─ buildExportUrl(format) ─> <a download="audit-<ts>-<fmt>.<ext>">  (native stream)

GET /api/me → Operator → operatorScope ─┐
                                        └─ ak-audit-saved-views:<scope>  <──setPreference/getPreference──>  SavedView[]
```

---

## Deferred / out of scope

| Shape | Reason |
|---|---|
| Server-side total count | Not provided by the BFF/auditor; derived client-side (R3). Upstream change if ever needed. |
| Server-side saved views | FR-012 forbids server sync. |
| Users/Sessions domain schemas | Owned by sibling tabs #34/#35. |
| Audit write/mutation shapes | Tab is read-only (FR-015). |
