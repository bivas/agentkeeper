# Research: Operator Dashboard — Sessions Tab

**Feature**: `027-sessions-tab` | **Date**: 2026-07-01

This tab builds on the delivered scaffold (`020-frontend-scaffold` — Vite 7 / React 19 / TS ~5.9 / Mantine v8 / Tailwind v4 / SWR / Zod v4 / React Router v7 / Vitest 4) and the delivered BFF slices (`024-bff-sessions`, `023-bff-users`). The spec is technology-agnostic and marks the upstream contracts as available; the two genuine unknowns it explicitly deferred to planning are the **per-client revoke route** and reconciling all endpoint shapes against the delivered BFF. Research resolves those plus the concrete frontend realizations of the technology-agnostic requirements.

Each decision uses: **Decision / Rationale / Alternatives considered.**

---

## R1 — Per-client "revoke all" endpoint reconciliation

**Decision**: Use **`POST /api/users/{clientId}/sessions/revoke-all`** → `200 { "clientId": "…", "revokedCount": <int> }` (delivered by the Users BFF, `specs/023-bff-users/contracts/users-api.md` §US6). `revokedCount` feeds the FR-013 "Revoked N sessions" notification. Zero active sessions → `revokedCount: 0` and the action still succeeds (edge case: per-client revoke finds zero remaining).

**Rationale**: The spec (Assumptions §"Per-client revoke endpoint shape") left this open: issue #35 named `DELETE /api/users/{clientId}/sessions`; epic #16 §2 (FR-055) named `DELETE /api/sessions/by-client/{clientId}`. Neither is the delivered public route. The merged BFF exposes the behavior as `POST …/sessions/revoke-all` returning the count — which is exactly what FR-012/FR-013 require (revoke all behind a typed confirmation, reporting the count). Downstream it maps to session-manager `DELETE /v1/sessions/by-client/{clientId}` (so the epic's route was the *internal* one). BFF status mapping: `200` success; `400` validation; `404` not_found; `403` denied; `502`/`503` upstream.

**Alternatives considered**: Calling either literal route from the issue/epic — *rejected*: neither is served publicly; using them would 404. Calling session-manager `DELETE /v1/sessions/by-client/{clientId}` directly — *rejected*: the SPA only ever calls same-origin `/api/*` (scaffold R6); the internal session-manager route is not browser-reachable and skips BFF operator-intent auditing.

---

## R2 — Individual-session read + `apiKeyPrefix` (BLOCKING upstream dependency)

**Decision**: The tab needs a per-client **individual-session** read for US2 (expand group → session rows) and US6 (drawer full detail). The merged Sessions BFF (`024`) exposes **only** the grouped aggregate read (`GET /api/sessions` → summary rows) and single-session revoke — no individual-session listing, and no `apiKeyPrefix` anywhere. Pin the exact `SessionItem` shape the tab requires (see [data-model.md](./data-model.md) §2) and adopt, as the **recommended BFF surface**, a *flat mode* of the existing endpoint:

```
GET /api/sessions?client_id={clientId}&group=false&status=…&start=…&end=…
→ 200 { "sessions": SessionItem[], "nextCursor": "" }
```

where `SessionItem = { sessionId, clientId, status, createdAt, expiresAt, lastActivityAt, apiKeyPrefix? }` (`apiKeyPrefix` optional/nullable → **blank** when absent). Treat this as a **named upstream dependency** to reconcile with the `#28` owner (the same reconciliation precedent the spec set for the revoke route). The tab is designed and unit/integration-tested against this schema with stubbed `fetch`; **the schema is the contract** until the BFF confirms/adds it.

**Rationale**: A group row carries only `sessionCount` + aggregate timestamps — you cannot enumerate individual sessions from a count. The underlying session-manager list item (`GET /v1/sessions`, `specs/014-sessions-list-endpoint`) already exposes `sessionId, clientId, status, createdAt, expiresAt, lastActivityAt, revokedAt` per session, so a flat pass-through is a minimal, low-risk BFF addition (mirrors the downstream shape). Reusing the existing endpoint with `group=false` keeps the public surface small versus adding a new route. `apiKeyPrefix` is additive and non-secret (FR-021). Designing the frontend against a pinned schema keeps this feature buildable and fully testable now and isolates the dependency to a single hook (`useClientSessions`).

**Alternatives considered**:
- *A new route `GET /api/clients/{clientId}/sessions`* — viable; rejected as the default only to minimize new public surface (a `group=false` flag on the existing route is smaller). Recorded as an acceptable substitute if the BFF owner prefers it — the tab's `useClientSessions` isolates the URL.
- *Have the frontend page the whole grouped window and reconstruct sessions* — impossible: the grouped read never returns sessions.
- *Block the feature until the BFF ships it* — rejected: the spec treats upstream contracts as available and invited endpoint reconciliation during planning; pinning the schema + flagging the dependency (top Risk R2) is the faithful path and unblocks frontend implementation + tests.
- *Fabricate a placeholder prefix* — rejected: violates FR-021/FR-007 (blank for non-key sessions, never a placeholder).

---

## R3 — View mode → grouped-read query mapping (US4 / FR-008)

**Decision**: Map the two views onto `GET /api/sessions` query parameters:

| View | Query | Notes |
|---|---|---|
| **Active only** (default) | `status=active` (BFF default; may be sent explicitly) | Only active sessions. |
| **Recent (24h)** | `status=active&status=expired&status=revoked&start={now−24h}&end={now}` | Rolling 24h window; all three statuses so expired/revoked appear with a visible status. |

`client_id` is appended when the client filter is set; `status` narrowing in the 24h view intersects the selected statuses with the three (see R9). `limit` uses the BFF default (50 groups); `cursor` is followed for "load more" if present.

**Rationale**: The BFF defaults `start=now−7d`, `end=now`, `status=active` and validates window ≤ 7 days (024 R2). A 24h window is well within bounds and is the exact spec semantics ("rolling 24 hours ending now"). Passing all three statuses in the 24h view satisfies FR-008/SC-006 (expired + revoked visible with status). Active-only relies on the BFF default but sending `status=active` explicitly makes the view self-describing in the shareable URL.

**Alternatives considered**: A dedicated `view=recent24h` BFF param — rejected: the BFF already expresses the window via `start`/`end` + `status`, so no new param is needed. Client-side filtering of a 7-day fetch down to 24h — rejected: wastes bandwidth and misrepresents counts.

---

## R4 — Auto-refresh cadence + persistence (US5 / FR-009, FR-010)

**Decision**: Drive polling with SWR's `refreshInterval` passed through the scaffold's `useValidatedSWR(key, schema, { refreshInterval })`. Options come from `runtime.ts` `liveRefreshChoicesMs = [5000, 15000, 30000, 60000]` plus **"Manual"**. Default **15s**. "Manual" → `refreshInterval: 0` (SWR disables polling) and data updates only on an explicit **Refresh** button (SWR `mutate()`), plus the scaffold's global `revalidateOnFocus`/`revalidateOnReconnect`. Persist the chosen interval to `localStorage` key **`ak-sess-refresh`** via `setPreference('sess-refresh', ms)` / `getPreference('sess-refresh', 15000)` (the helper prepends the `ak-` namespace). A thin `refreshPreference.ts` wraps this with validation (fall back to 15s if the stored value is not one of the allowed choices or `0`).

**Rationale**: SWR is the pinned polling mechanism (scaffold R3) and already exposes the `refreshInterval` seam (proven by `tests/lib/fetcher.test.ts` "forwards refreshInterval to SWR"). `preferences.ts` is the pinned persistence helper with graceful degradation. `ak-sess-refresh` is the exact key named in the spec Assumptions. Default 15s matches FR-009/SC-005.

**Alternatives considered**: A custom `setInterval` polling loop — rejected: reinvents SWR, loses dedupe/focus revalidation (Principle II). Persisting in the URL — rejected: refresh cadence is a per-operator preference, not shareable view state (that's what `localStorage` is for; the URL carries view + filters only).

---

## R5 — Mutation transport seam (US3 / US8 / FR-011, FR-012, FR-019)

**Decision**: Add one shared seam `src/lib/api/mutation.ts`:

```
apiMutate<T>(url: string, init: { method: 'POST' | 'DELETE'; body?: unknown }, schema?: ZodType<T>): Promise<T | void>
```

It `fetch`es with the method (JSON body when present), and on non-2xx parses the platform **error envelope** `{ error, message, details? }` into a typed `ApiError` (falling back to `HttpError` if the body is not an envelope); on 2xx it `schema.parse`es the body when a `schema` is given (else resolves `void`). Feature hook `useRevoke` calls it, then triggers SWR **`mutate()`** on the affected read key(s) so the view revalidates against the backend (FR-019), and raises a Mantine success/failure notification. On failure it never mutates optimistic "revoked" state (FR-019 / SC-004).

**Rationale**: The scaffold's `fetcher` is GET-only (read boundary). Both revoke stories need a validated write + revalidation; a single narrow seam at the transport layer satisfies Principle III/IV and is reusable by sibling tabs. Parsing the documented error envelope (present across BFF contracts) yields the "meaningful message" FR-019 requires instead of a generic failure.

**Alternatives considered**: Inline `fetch` in components — rejected: violates the scaffold's Principle-III rule that components never fetch. SWR mutation libraries / `useSWRMutation` — acceptable but heavier; a plain helper + `mutate()` is simpler and dependency-free (Principle II). Optimistic UI updates — rejected for destructive actions: FR-019 requires revalidation to the real backend state and no stale "revoked" presentation.

---

## R6 — Client filter option source (US7 / FR-017)

**Decision**: Populate the searchable client `Select` from the **currently loaded session groups** (`clientId` → `clientName`), de-duplicated and sorted by name. Selecting a client sets the `client_id` filter (which also re-scopes the read; R3/R9).

**Rationale**: The tab is a presentation layer over Sessions data; the grouped read already returns `clientName` per group, so deriving options needs no extra call and no coupling to the Users tab/BFF. It is sufficient to narrow the current view (a client with no sessions in the window has nothing to filter to anyway → resolves to a valid empty state, matching the "deep link to a stale view" edge case).

**Alternatives considered**: Fetch the full roster from `GET /api/users` (023) — rejected as the default (adds a dependency + a second data source) but recorded as the fallback if product later wants to filter to clients with zero current sessions. Free-text client-id entry — rejected: worse UX than a searchable select and error-prone.

---

## R7 — Typed-confirmation gate for per-client revoke-all (US3 / FR-012)

**Decision**: For "Revoke all", the confirm button stays **disabled** until the operator types the client's **display name** exactly. Matching is **case- and whitespace-sensitive** (`typed === clientName`, no trim) so any mismatch — trailing whitespace or wrong case — keeps it disabled (edge case: "typed-confirmation mismatch"). The single-session revoke uses a normal (non-typed) explicit confirmation (FR-011/FR-014).

**Rationale**: Tying the confirmation word to the specific client (not a generic literal) makes an incident-time "revoke all" resistant to acting on the wrong client and satisfies "type the exact required confirmation word." Exact-match with no normalization directly implements the edge-case requirement.

**Alternatives considered**: A fixed literal like `REVOKE` — simpler but weaker (doesn't bind to the client); rejected. Client identifier (UUID) — rejected: awkward to type and less human-verifiable than the name. Trimming/normalizing input — rejected: the spec explicitly wants trailing whitespace / wrong case to keep the control disabled.

---

## R8 — Live countdown + relative timestamps (US2 / FR-006)

**Decision**: Use **Day.js** (installed) for absolute formatting and `fromNow()` relative time, and a single **1-second `useInterval` tick** (`@mantine/hooks`) to recompute expiry countdowns for visible rows **without re-fetching**. When a countdown reaches zero, the row shows "expired" locally; the authoritative status change lands on the next data refresh (edge case: "expiry during viewing").

**Rationale**: Day.js is the pinned date lib (scaffold). A shared 1s tick decouples the visual countdown from the (5–60s) data cadence — cheap, and avoids hammering the BFF. Recomputing from `expiresAt` each tick keeps countdowns correct across refreshes.

**Alternatives considered**: Re-fetching every second to drive countdowns — rejected: wasteful and independent of the operator's chosen cadence. Per-row timers — rejected: one shared interval is simpler and sufficient.

---

## R9 — URL / filter state sync (US7 / FR-018)

**Decision**: Reuse the scaffold's `useFilterState(schema, defaults)` with a Sessions `FilterState`:

```
{ view: 'active' | 'recent24h',  client_id?: string,  status?: SessionStatus[] }
defaults = { view: 'active', client_id: '', status: [] }
```

`serializeFilters` omits defaults (clean links); `view` + `client_id` + `status` round-trip through the query string. The **`status` multi-select is only rendered/active in the 24h view**; in active-only it is hidden and any `status` param is ignored/cleared (edge case: "status filter outside the 24h view"). Opening a shared URL restores the exact view + filters; a filter that matches nothing resolves to a valid empty state (edge case: "deep link to a stale view").

**Rationale**: `useFilterState` is the pinned URL-sync seam (scaffold R8) with proven round-trip semantics and default-omission. Keeping the URL the single source of truth (no duplicate component state) is the scaffold's rule and gives FR-018/SC-008 for free.

**Alternatives considered**: Bespoke query-param handling — rejected: duplicates the delivered helper. Storing filters in `localStorage` — rejected: filters are shareable view state (URL), not per-operator preferences.

---

## R10 — Confirmation dialogs + drawer primitives (US3 / US6)

**Decision**: Use Mantine **`Modal`** (from `@mantine/core`) for both confirm dialogs and Mantine **`Drawer`** for the session detail panel. Copy affordance = `CopyButton` + `useClipboard` with a brief "Copied" confirmation. No `@mantine/modals` (`ModalsProvider`) — it is **not** an installed dependency and adding it would violate the zero-new-deps constraint.

**Rationale**: `@mantine/core` (installed) already provides `Modal`, `Drawer`, `SegmentedControl`, `Select`, `MultiSelect`, `Badge`, `Alert`, `Skeleton`, `CopyButton`. This covers every UI need with zero new deps (epic #16 / scaffold Assumption). Standard keyboard-dismissable modals/drawers satisfy the spec's "standard web UX defaults" (except the typed-confirmation gate, which intentionally restricts the per-client revoke).

**Alternatives considered**: `@mantine/modals` for `modals.openConfirmModal` — rejected: not installed (new dep). A custom dialog — rejected: reinvents `Modal`.

---

## R11 — Test strategy (constitution I, adapted)

**Decision**: One Vitest + Testing-Library spec per user story under `tests/features/sessions/`, authored before the module it covers (TDD). Reuse the scaffold's test conventions verbatim: wrap in `MantineProvider` + `@mantine/core/styles.css`, `createMemoryRouter`/`MemoryRouter` for routing, `SWRConfig({ provider: () => new Map(), dedupingInterval: 0 })` to isolate cache, and **stub `fetch`** (`vi.stubGlobal('fetch', …)`) returning payloads shaped by the delivered/assumed BFF contracts. Assert notifications via `vi.spyOn(notifications, 'show')`. Coverage via `test:coverage`. Full-stack Testcontainers integration remains epic sub-issue **#38** (inherited bounded deviation C1).

**Rationale**: This is the exact pattern the scaffold's `tests/lib/fetcher.test.ts` and `tests/app/appshell.test.tsx` already establish, so tests are consistent and require no new harness. Per-story files keep each user story independently testable (constitution mandatory rule).

**Alternatives considered**: MSW for network mocking — nice but **not installed** (new dev dep) and unnecessary given `fetch` stubbing already works in the scaffold; rejected to preserve zero-new-deps. Playwright E2E — out of scope; belongs to #38.

---

## Decision → requirement traceability

| Decision | Requirements / stories addressed |
|---|---|
| R1 per-client revoke route | FR-012, FR-013 · US3 |
| R2 individual-session read + prefix | FR-004, FR-005, FR-006, FR-007, FR-015 · US2, US6 (top Risk) |
| R3 view → query mapping | FR-008 · US4 · SC-006 |
| R4 polling + persistence | FR-009, FR-010 · US5 · SC-005 |
| R5 mutation seam + revalidation | FR-011, FR-014, FR-019 · US3, US8 · SC-003, SC-004 |
| R6 client filter source | FR-017 · US7 |
| R7 typed-confirmation gate | FR-012 · US3 · SC-003 |
| R8 countdown + relative time | FR-006 · US2 |
| R9 URL/filter sync | FR-017, FR-018 · US7 · SC-008 |
| R10 dialogs/drawer primitives | FR-011, FR-012, FR-015, FR-005 (copy) · US3, US6 |
| R11 test strategy | constitution I; every US independent test |
| (cross-cutting) states + no-secrets | FR-020, FR-021 · SC-009 |
