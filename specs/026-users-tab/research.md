# Phase 0 Research: Operator Dashboard — Users Tab

**Feature**: `026-users-tab` | **Date**: 2026-07-01 | **Spec**: [spec.md](./spec.md) | **Plan**: [plan.md](./plan.md)

This tab is a **presentation layer** over already-delivered contracts, so there are **no open technology questions** — the stack is pinned by epic #16 and delivered by `020-frontend-scaffold`, and the API surface is fixed by `023-bff-users` + `022-bff-meta-identity`. The research below (a) records how the tab reuses existing scaffold seams, (b) settles the two genuinely-new UI patterns and the one new plumbing seam, and (c) **resolves two concrete spec ↔ BFF-contract gaps** discovered while grounding the plan against the real endpoints (R7, R8).

Format per decision: **Decision / Rationale / Alternatives considered**.

---

## R1 — Mutation transport boundary (`apiMutate`)

**Decision**: Add `src/lib/api/mutate.ts` exporting `apiMutate<T>(url, { method, body?, schema?, sensitive? })`. It performs `fetch(url, { method, headers, body })`, and on a non-2xx response parses the repo error envelope `{ error, message, details? }` and throws an `HttpError` carrying `status`, `code` (the envelope `error`), and the human `message`. On 2xx: `204` → resolve `void`; otherwise, if a `schema` is given, `schema.safeParse` the body and return the typed value. When `sensitive: true`, **no raw payload is ever logged** (on either success or a parse failure) — the security-critical difference from the GET `fetcher`.

**Rationale**: The scaffold `fetcher` is **GET-only** (`fetch(url)`, no method/body) and it `console.error(raw, issues)` on Zod failure — which would leak a raw `key`/`secret` for the two secret-bearing creates. The tab is overwhelmingly mutations, needs meaningful failure text (FR-020 surfaces the BFF `message`), and MUST never log secrets (FR-023, SC-003/SC-007). A dedicated write seam keeps transport in `lib/api` (Principle III) and keeps the well-tested read boundary unchanged.

**Alternatives considered**: (a) Extend the existing `fetcher` with a method/body — rejected: it would entangle the read hook path and the secret-safe logging rule with the widely-used GET boundary. (b) Inline `fetch` in each mutation function — rejected: violates Principle III and duplicates error-envelope handling. (c) Use SWR Mutation (`useSWRMutation`) — rejected: adds a hook-shaped API where a plain async function is simpler and easier to unit-test; SWR is still used for reads + `mutate()` revalidation.

---

## R2 — Notify + revalidate convention (`runMutation`)

**Decision**: A thin helper `runMutation({ action, run, revalidate, successMessage, onSuccess })` that: `await run()` → on success shows a green Mantine notification and calls the provided `revalidate()` (an SWR `mutate` for the affected key) then `onSuccess?`; on failure shows a red notification using the `HttpError.message` (envelope text) or a generic fallback, and does **not** apply any optimistic success state. Callers pass the SWR `mutate` from the relevant `useValidatedSWR`/`useClientDetail` hook.

**Rationale**: FR-020 (every mutation → success/failure notification), FR-021 (every mutation → revalidate the affected view), FR-022 (consistent states), SC-006 (100%). Centralizing the convention guarantees uniformity and makes US8 testable in one place.

**Alternatives considered**: Per-component ad-hoc `try/catch` + `notifications.show` + `mutate` — rejected: invites drift and missed cases (violates SC-006's "100%"). SWR global `onSuccess`/`onError` — rejected: those fire for reads too and can't express per-action success copy.

---

## R3 — One-time secret-display pattern (`OneTimeSecretDialog`)

**Decision**: A shared `src/components/OneTimeSecretDialog.tsx`. The raw secret is passed in as a prop and held only where the creation flow keeps it — transient React state in the owning section — and rendered in a **high-contrast** Mantine block with a copy button. A Checkbox "I have saved this key/secret" gates the "Done" button (disabled until checked). Dismiss (Done, Escape, backdrop) is blocked until acknowledged; on close the owner clears the secret state so it is unmounted and unrecoverable. The secret is **never** placed in the SWR cache, `localStorage`, URL, or any log.

**Rationale**: FR-011/FR-012/FR-013 (API keys), FR-015 (credentials use the identical pattern), FR-023 (never retained elsewhere), SC-003 (0% recoverable after dismiss), SC-004 (ack gate 100%). The spec explicitly makes this tab the **home** of the pattern for dashboard-wide reuse (AC-06/AC-08) → shared location.

**Alternatives considered**: Reveal inline in the section list — rejected: risks re-display and accidental persistence. Store the secret in SWR so it survives a re-render — rejected: directly violates FR-013/FR-023 (cache is recoverable). Auto-dismiss on timer — rejected: could dismiss before the operator saves it; the ack gate is the spec's chosen mechanism.

---

## R4 — Typed-confirmation pattern (`TypedConfirmationDialog`)

**Decision**: A shared `src/components/TypedConfirmationDialog.tsx` taking an `expected` string, a label/prompt, and an `onConfirm`. The confirm button stays disabled until the typed input **exactly equals** `expected` via strict `===` (no `.trim()`, no case-folding). Used with a fixed word (e.g. `REVOKE`) for revoke-all (FR-017) and with the client's exact `displayName` for delete (FR-018/FR-019).

**Rationale**: FR-017/018/019, SC-005 (exact text required in 100% of attempts), and the edge case "any mismatch (including trailing whitespace or wrong case for delete) leaves the confirm control disabled." A single component guarantees identical, testable gate semantics for both call sites and for reuse by #35/#36.

**Alternatives considered**: Case-insensitive/trimmed match — rejected: the spec edge case explicitly requires trailing whitespace and wrong case to keep the control disabled. Separate bespoke dialogs per call site — rejected: duplicates a security gate and its tests.

> A third, lighter `ConfirmDialog` (plain "are you sure?" with a confirm button, **no typed string**) covers revoke-role, revoke-path-rule, and revoke-api-key (FR-024 requires *a* confirmation, not a typed one, for these).

---

## R5 — List filter state (reuse scaffold `useFilterState`)

**Decision**: Reuse `src/lib/url/filterState.ts` unchanged. Define the list filter as `{ name: string; status: string[] }` with defaults `{ name: '', status: [] }` and a matching Zod schema (`status` items ∈ `active|suspended|deleted`). The URL query string is the single source of truth (shareable/bookmarkable); `name` search combines with the `status` filter (FR-003).

**Rationale**: FR-003 (name search + exact status filter, combinable, explicit empty state). The scaffold helper already omits defaults for clean links, round-trips arrays as repeated params, and never throws on a malformed URL — exactly the semantics needed.

**Alternatives considered**: Local component state for filters — rejected: breaks shareable links and duplicates the URL (the scaffold's Principle-III boundary says the URL is the source of truth). A new filter helper — rejected: the existing one already covers it.

---

## R6 — Pagination strategy

**Decision**: Use **cursor-based** paging. The list request sends `pageSize` (default 50) and, for pages after the first, the opaque `cursor`; the response's `nextCursor` drives "Next". Maintain a small in-memory **cursor stack** (the sequence of cursors visited) so "Previous" pops back. An empty `nextCursor` disables "Next". Page size is fixed at the default for the first cut (a size selector is a trivial later add).

**Rationale**: The BFF supports `cursor` and `offset` as **mutually exclusive** (users-api.md); `nextCursor` is the primary forward signal and keyset paging is the scalable choice for large client sets (SC-001 "large list"). A cursor stack gives correct back-navigation without offset math.

**Alternatives considered**: Offset paging with numbered pages — rejected: less scalable, and the downstream keyset ordering is by `created_at` (not offset-stable under concurrent inserts). Infinite scroll — rejected: the spec describes a paged table with explicit paging.

---

## R7 — GAP: `activeSessionCount` is not in the list payload

**Context**: Spec **FR-001** requires the list table to show an **active-session count** per client. But `023-bff-users` `ClientSummary` (the list item) is a lean projection of `id, displayName, status, createdAt, updatedAt` **only** — `activeSessionCount` exists **only** on the composite `ClientDetail` (`GET /api/users/{clientId}`), where it is an expensive windowed/paged derivation.

**Decision**: Render the active-session-count **column** (to honor FR-001's column set) but source it honestly:
1. **Primary (this feature)**: display it as a non-blocking placeholder (em-dash `—` with a tooltip "Open the client to see active sessions") in the list, and show the **authoritative** count on the detail page's Sessions sub-section (which *does* have it). The list stays fast (one call, no N+1 fan-out).
2. **Recommended follow-up (out of scope, flagged as a risk)**: extend the BFF list projection to include `activeSessionCount` (it already computes it for detail). File this as a small `023`-adjacent BFF enhancement so the list column becomes live without an N+1.

**Rationale**: The tab is presentation-only and MUST NOT invent a per-row fan-out to the detail endpoint (that would be an N+1 against an already-expensive windowed count — a performance and cost regression, and it contradicts the lean-list design decision recorded in `023` data-model §1.1). Showing the column with a clear placeholder keeps the UI faithful to FR-001's layout while being honest about the data source, and the detail page fully satisfies the operator's need to see the count.

**Alternatives considered**: (a) Per-row detail fetch to populate the column — rejected: N+1 over a paged list, each call fanning out windowed session counting; violates Principle II (simple/production-grade) and SC-001's speed goal. (b) Omit the column — rejected: contradicts FR-001. (c) Block the feature on the BFF change — rejected: out of scope for this presentation-only tab; captured instead as a recommended follow-up + risk.

> **Risk logged**: until the BFF list projection is extended, the list's active-session count is a placeholder, not a live value. Tracked in plan risks; recommend a follow-up BFF issue.

---

## R8 — GAP: the list endpoint has no `sort` parameter

**Status (2026-07-01)**: **Resolved** in wave-3 integration (`029-wave3-integration`). `GET /api/users` now accepts `sortBy`/`sortDir`; the BFF forwards to client-admin; `internal/admin/postgres/client_repo.go` applies allow-listed `ORDER BY` via the OFFSET branch when a non-default sort is requested. Frontend column headers update the SWR key to refetch server-sorted pages.

**Original context**: Spec **FR-002** requires the table to "support sorting by its supported columns." The BFF list endpoint (`GET /api/users?pageSize=&cursor=&offset=&status=&name=`) exposed **no `sort` query parameter** (grep of `023` confirmed none), and downstream ordering was a fixed keyset (`created_at ASC`).

**Original decision**: Implement **client-side sorting of the currently-loaded page** (Mantine `Table` column headers toggling asc/desc over the in-memory rows of the current cursor page) for the sortable columns (display name, status, created-at, updated-at). Do **not** claim global cross-page server sort. Document server-side sort as a follow-up BFF enhancement (add a `sort` param) if global ordering across the full set is later required.

**Original rationale**: With no server `sort` param and keyset (cursor) paging, honest client-side sort of the loaded page was the realizable behavior without a BFF change (presentation-only constraint). It satisfied the operator's within-page sorting need and kept interaction snappy. Combined with search/filter (which *do* narrow server-side), the operator could locate a client quickly (SC-001).

**Alternatives considered**: (a) Fetch all pages then sort client-side — rejected: unbounded memory/latency on large sets; defeats paging. (b) Send an unsupported `sort` param and hope — rejected: the BFF would 400 (`validation_failed`) on unknown query. (c) Drop sorting — rejected: contradicts FR-002.

> ~~**Risk logged**: sorting is within-loaded-page only until a BFF `sort` param exists.~~ **Closed** — server-side sort shipped (allow-listed columns: `displayName`, `status`, `createdAt`, `updatedAt`).

---

## R9 — Role picker source

**Decision**: Populate the Roles sub-section assign-picker from `GET /api/roles` (`022-bff-meta-identity` — `{ roles: [{ id, name, createdAt }] }`), **not** any `/api/users/*` route. Assign sends `{ roleId }` to `POST /api/users/{clientId}/roles`.

**Rationale**: `022` `meta-endpoints.md` explicitly designates `/api/roles` as the assignable-role catalog for the Users tab (AC-02), a faithful read-through mirror of the upstream catalog. The BFF sets `assignedBy` from operator identity, so the dashboard sends only `roleId` (users-api.md US4).

**Alternatives considered**: Deriving the picker from a client's already-assigned roles — rejected: that is the wrong set (you can only assign roles the client lacks). Hardcoding roles — rejected: the catalog is dynamic and owned upstream.

---

## R10 — Copy-to-clipboard affordance

**Decision**: A shared `CopyableId` using `@mantine/hooks` `useClipboard` (already a dependency). List rows show a **truncated** id with a copy button; the detail header shows the **full** id with a copy button. Copy triggers a brief confirmation (checkmark / tooltip flip) (FR-004, edge case "copy affordance").

**Rationale**: FR-004 requires copying the **full** identifier from both truncated (list) and full (detail) presentations with brief confirmation. `useClipboard` provides `copy()` + a `copied` flag with a reset timeout — exactly this UX, no new dep.

**Alternatives considered**: Raw `navigator.clipboard` — rejected: `useClipboard` already wraps it with the `copied` state and is the Mantine-idiomatic choice.

---

## R11 — Timestamp formatting

**Decision**: Format `createdAt`/`updatedAt` (and any `expiresAt`) with **Day.js** (already a dependency), using a consistent human format and preserving the raw RFC3339 in a title/tooltip for precision.

**Rationale**: Consistency with the scaffold's chosen date lib; no new dependency. Sorting (R8) uses the raw ISO string comparison, which is lexicographically correct for RFC3339 UTC.

**Alternatives considered**: `Intl.DateTimeFormat` directly — acceptable but Day.js is already present and idiomatic here.

---

## R12 — Testing strategy

**Decision**: Vitest 4 + Testing-Library + user-event, stubbing global `fetch` (as `tests/lib/fetcher.test.ts` already does) to return the documented BFF success/error shapes. One integration spec per user story under `tests/features/users/`, plus unit specs for `apiMutate` (happy / error-envelope / **secret no-log**) and for each shared pattern component. Routing-dependent components render inside `MemoryRouter`. Security assertions explicitly check that a stubbed secret value never appears in the SWR cache, `localStorage`, or `console`.

**Rationale**: Matches the scaffold's established, working test harness and satisfies the bounded Principle-I deviation (C1): per-story end-to-end coverage against realistic (stubbed) contract shapes, with the full-stack Testcontainers suite owned by #38.

**Alternatives considered**: Playwright/Cypress e2e now — rejected: no live BFF at this layer; heavier harness belongs to #38. MSW instead of `fetch` stubs — reasonable, but the repo already standardized on `vi.stubGlobal('fetch', …)`; staying consistent reduces harness surface.

---

## Summary of decisions

| # | Topic | Decision |
|---|---|---|
| R1 | Mutation transport | `apiMutate` in `lib/api/mutate.ts`; error-envelope → `HttpError`; `sensitive` no-log |
| R2 | Feedback+freshness | `runMutation` convention: await → notify → SWR `mutate()` |
| R3 | One-time secret | Shared dialog; secret only in transient state; ack gate; unrecoverable on dismiss |
| R4 | Typed confirmation | Shared dialog; strict `===`; word for revoke-all, display name for delete; plus lighter `ConfirmDialog` |
| R5 | List filters | Reuse `useFilterState` `{ name, status[] }`; URL is source of truth |
| R6 | Pagination | Cursor-based next/prev with a cursor stack |
| R7 | **GAP** count-in-list | Column shown as placeholder; authoritative count on detail; recommend BFF list follow-up (risk) |
| R8 | ~~**GAP** sorting~~ **Resolved** | Server-side `sortBy`/`sortDir` on `GET /api/users` (wave-3 integration) |
| R9 | Role picker | `GET /api/roles` (`022`); assign sends `{ roleId }` |
| R10 | Copy affordance | `@mantine/hooks` `useClipboard` (no new dep) |
| R11 | Timestamps | Day.js (no new dep) |
| R12 | Testing | Vitest + Testing-Library, stubbed `fetch`, per-story specs; full-stack = #38 |

**No `NEEDS CLARIFICATION` remain.** The R7 spec↔contract gap is resolved with a presentation-only decision and logged as a risk with a recommended BFF follow-up; **R8 (sort) is resolved** via server-side `sortBy`/`sortDir` (wave-3 integration).
