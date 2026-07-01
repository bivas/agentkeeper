# Data Model: Operator Dashboard — Sessions Tab

**Feature**: `027-sessions-tab` | **Date**: 2026-07-01

This feature introduces **no database and no server-side persistence**. Its "data model" is (a) the **Zod schemas** the tab validates BFF responses against at the fetch boundary, and (b) the small **client-side state shapes** the tab holds (URL-synced filters/view + one `localStorage` preference). All session data lives in the BFF/backend; the tab is a pure presentation layer (spec Assumptions).

Feature-specific schemas live in `web/dashboard/src/features/sessions/api/schemas.ts` and are consumed by `useValidatedSWR`/`apiMutate` — components never see unvalidated data (constitution III; scaffold fetch-boundary contract). The one platform-level exception is `ErrorEnvelope` (§6): it is defined in `web/dashboard/src/lib/api/errors.ts` (Principle III/IV — a shared transport seam must not depend on a feature) and re-exported from `schemas.ts` for feature-internal convenience. Field names mirror the delivered BFF contracts (`specs/024-bff-sessions`, `specs/023-bff-users`, `specs/014-sessions-list-endpoint`).

---

## 1. ClientSessionGroup (grouped-read row — delivered by `024`)

One aggregated summary row per client (US1 / FR-001…FR-003). Source: `GET /api/sessions` → `groups[]` (`specs/024-bff-sessions` `ClientSessionGroup`).

| Field | Type | Required | Notes |
|---|---|---|---|
| `clientId` | string (UUID) | yes | Group key / owning client. |
| `clientName` | string | yes | Display name; BFF **falls back to `clientId`** when unresolved (024 R5). |
| `sessionCount` | integer ≥ 1 | yes | Count of that client's sessions in the resolved view. |
| `earliestCreatedAt` | string (RFC 3339) | yes | `min(createdAt)` across the group. |
| `latestExpiresAt` | string (RFC 3339) | yes | `max(expiresAt)`. |
| `latestActivityAt` | string (RFC 3339) | yes | `max(lastActivityAt)`. |
| `latestRotationAt` | string (RFC 3339) | yes | `max(lastActivityAt)` proxy (024 Assumption A1). **Displayed only when `sessionCount > 1`** (FR-003). |

**Display rules**: rendered as one expandable summary row per client (FR-001/FR-002). `clientName` + `clientId` both shown. Timestamps formatted absolute + relative (Day.js).

---

## 2. SessionItem (individual session — **assumed** flat read; see Risk R2 / Research R2)

Individual session shown when a group is expanded (US2) and in the drawer (US6). **Not returned by the merged BFF grouped read** — pinned here as the contract the tab is built against, sourced from the recommended flat read `GET /api/sessions?...&group=false` and mirroring the session-manager list item (`specs/014-sessions-list-endpoint`) plus the required `apiKeyPrefix`.

| Field | Type | Required | Notes |
|---|---|---|---|
| `sessionId` | string (UUID) | yes | Displayed **truncated** with a copy affordance; raw value copyable (FR-005, edge case "copy affordance"). |
| `clientId` | string (UUID) | yes | Owning client (group key). |
| `status` | `SessionStatus` | yes | `active` / `expired` / `revoked` (see §3). |
| `createdAt` | string (RFC 3339) | yes | Shown **absolute + relative** (FR-006). |
| `expiresAt` | string (RFC 3339) | yes | Shown **absolute + live countdown** (FR-006, R8). |
| `lastActivityAt` | string (RFC 3339) | yes | Last-activity time. |
| `apiKeyPrefix` | string \| null \| absent | no | Non-secret key prefix (e.g. `ak_live_abc`). **Blank when null/absent** — never a placeholder/partial secret (FR-005, FR-007, FR-021). |
| `revokedAt` | string \| null | no | Present in the 24h view for revoked sessions; not required for rendering. |

**Validation**: `apiKeyPrefix` is `z.string().nullish()` and rendered as empty string when nullish (FR-007). `sessionId`/`clientId` validated as non-empty strings (UUID-shaped). No token hash is ever present or expected (FR-021).

---

## 3. SessionStatus (enum)

| Value | Meaning | Appears in |
|---|---|---|
| `active` | Live session | active-only view **and** 24h view |
| `expired` | Past `expiresAt` | 24h view only |
| `revoked` | Cut off (by operator/system) | 24h view only |

`z.enum(['active','expired','revoked'])`. Drives the status `Badge` color and the 24h status multi-select options (FR-008, FR-017).

---

## 4. GroupedSessionsPage / ClientSessionsPage (response envelopes)

| Schema | Shape | Source |
|---|---|---|
| `GroupedSessionsPage` | `{ groups: ClientSessionGroup[], nextCursor: string }` | `GET /api/sessions` (024). `[]` groups = valid empty state (not an error); `nextCursor: ""` on last page. |
| `ClientSessionsPage` | `{ sessions: SessionItem[], nextCursor: string }` | assumed flat read `GET /api/sessions?...&group=false` (R2). Same paging/empty semantics. |

---

## 5. RevokeSessionResult / RevokeAllResult (mutation responses)

| Schema | Shape | Source | Drives |
|---|---|---|---|
| `RevokeSessionResult` | `{ sessionId: string, status: 'revoked' }` | `DELETE /api/sessions/{sessionId}` (024) | success notification + revalidate (FR-011, FR-019) |
| `RevokeAllResult` | `{ clientId: string, revokedCount: number }` | `POST /api/users/{clientId}/sessions/revoke-all` (023) | "Revoked N sessions" notification (FR-013); `revokedCount: 0` still success |

---

## 6. ErrorEnvelope (platform error shape)

The shared BFF error body parsed by `apiMutate` on non-2xx (all BFF contracts).

| Field | Type | Notes |
|---|---|---|
| `error` | string | Machine code (`validation_failed`, `not_found`, `upstream_error`, `gateway_timeout`, `conflict`, …). |
| `message` | string | Human message → surfaced in the failure notification (FR-019). |
| `details` | `{ field?: string, message: string }[]` | Optional per-field validation details. |

`z.object({ error: z.string(), message: z.string(), details: z.array(...).optional() })`. If a non-2xx body is not a valid envelope, fall back to `HttpError(status, url)` (scaffold `errors.ts`).

---

## 7. FilterState (URL-synced view + filters)

Consumed by the scaffold's `useFilterState(schema, defaults)` (`src/lib/url/filterState.ts`). Single source of truth = the URL query string (FR-018).

| Field | Type | Default | URL param | Rules |
|---|---|---|---|---|
| `view` | `'active' \| 'recent24h'` | `'active'` | `view` | Governs the read window/status (R3) and whether the status filter is available (FR-008). |
| `client_id` | string | `''` | `client_id` | Set by the searchable client filter; narrows the view to one client (FR-017). Empty = all. |
| `status` | `SessionStatus[]` | `[]` | `status` (repeatable) | **Only meaningful/rendered in `recent24h`**; ignored/cleared in `active` (FR-017, edge case). Empty = all statuses in view. |

**Serialization**: defaults are omitted from the query string (clean links); `status` serializes as repeated params. `parseFilters` restores typed values, falling back to defaults for absent/invalid params (never throws). Round-trip: opening a shared URL restores the same view + filters (FR-018 / SC-008). A filter matching nothing → valid empty state (edge case "deep link to a stale view").

---

## 8. RefreshPreference (localStorage-persisted)

The operator's auto-refresh cadence (US5 / FR-009, FR-010). Persisted via the scaffold's `preferences.ts` (graceful degradation).

| Aspect | Value |
|---|---|
| Storage key | `ak-sess-refresh` (`getPreference('sess-refresh', …)` — helper prepends `ak-`) |
| Value | one of `5000 \| 15000 \| 30000 \| 60000 \| 0` (ms; `0` = **Manual**) |
| Default | `15000` (15s) |
| Validation | If the stored value is not an allowed choice, fall back to `15000`. |
| Effect | Passed as SWR `refreshInterval`; `0` disables polling (Manual → explicit refresh only). |

Options list = `runtime.ts` `liveRefreshChoicesMs` (`[5000,15000,30000,60000]`) + Manual. Restored on revisit/reload (FR-010 / SC-005).

---

## 9. Transient UI state (in-memory, not persisted)

| State | Shape | Purpose |
|---|---|---|
| `expandedClientIds` | `Set<string>` | Which groups are expanded (US2). Each expanded group drives a `useClientSessions(clientId)` read. |
| `drawerSessionId` | `string \| null` | Open session drawer target (US6). |
| `revokeTarget` | `{ kind: 'session', sessionId } \| { kind: 'client', clientId, clientName } \| null` | Active confirm dialog target (US3). |
| `revokeAllTyped` | `string` | Text typed into the per-client typed-confirmation field; confirm enabled iff `=== clientName` (case/whitespace-sensitive, R7). |
| `now` | epoch ms | 1s tick for live countdowns (R8); does not trigger re-fetch. |

---

## Relationships

```text
FilterState (URL)  ──view/client_id/status──▶  SWR key (query string)  ──▶  GET /api/sessions
        │                                                                    └▶ GroupedSessionsPage.groups[] : ClientSessionGroup
        ▼
expand group (clientId) ──▶ useClientSessions ──▶ GET /api/sessions?...&group=false ──▶ ClientSessionsPage.sessions[] : SessionItem
        │
        ├─ SessionRow: truncated sessionId (copy) · status Badge · created(abs+rel) · expires(abs+countdown) · apiKeyPrefix(blank if none)
        └─ click ──▶ SessionDrawer(sessionId): full detail + Revoke + "View audit events"
                                                        │                       └──▶ /audit?target_id={sessionId}&target_type=session
                                                        ▼
revoke one  ─ apiMutate DELETE /api/sessions/{id} ─▶ RevokeSessionResult ─▶ notify + mutate() read keys
revoke all  ─ apiMutate POST  /api/users/{clientId}/sessions/revoke-all ─▶ RevokeAllResult ─▶ "Revoked N" + mutate()

RefreshPreference (ak-sess-refresh) ──▶ SWR refreshInterval (0 = Manual)
```

---

## Deferred / not owned by this feature

| Shape / concern | Owner |
|---|---|
| Individual-session read + `apiKeyPrefix` field on the wire | Sessions BFF `#28` (Risk R2/R3) — tab consumes the pinned `SessionItem` schema |
| Per-session dedicated rotation timestamp | session-manager / `#28` (024 Assumption A1) — group-level proxy used |
| Audit event filtering/rendering for the drill-down target | Audit tab `#36` (this tab only produces the target-scoped URL) |
| Operator identity / attribution of revokes | operator-identity foundation + BFF (forwarded headers; the tab sends none) |
