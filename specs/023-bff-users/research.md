# Phase 0 Research: Operator Dashboard BFF — Users Endpoints

**Feature**: `023-bff-users` | **Date**: 2026-06-22 | **Spec**: [spec.md](./spec.md)

This document resolves the open design questions for the Users slice of the
`dashboard-api` BFF. Each decision is recorded as **Decision / Rationale /
Alternatives considered** and feeds [plan.md](./plan.md), [data-model.md](./data-model.md),
the [contracts/](./contracts/), and [quickstart.md](./quickstart.md).

There are **no remaining `[NEEDS CLARIFICATION]` items** — every Technical
Context unknown is resolved below.

---

## R1 — Service identity, package layout, and dependency on the BFF foundation (#30 / `022-bff-meta-identity`)

**Decision**: This slice ships HTTP endpoints into the **existing `dashboard-api`
BFF service skeleton** that is delivered by the meta/identity foundation
(GitHub issue #30, branch `022-bff-meta-identity`). The deployable binary is
`cmd/dashboard-api` (listening on `:8084`, matching `DASHBOARD_API_URL`'s default
`http://dashboard-api:8084` pinned by `020-frontend-scaffold`). The Go package
root is `internal/bff/` with the established layered layout
(`domain` → `service` → `transport/http` + `client/{admin,session}`), mirroring
the `secret-broker` service (which is the closest existing analog — it is the
only service that already fans out to **both** `client-admin` and
`session-manager` over HTTP).

The clear scope split between the foundation (#30) and this slice (#27):

| Concern | Owner |
|---|---|
| `cmd/dashboard-api` skeleton, config loader, OTel bootstrap, graceful shutdown | Foundation #30 |
| Inbound operator-identity extraction (dashboard `X-Forwarded-*` → `operator.Identity` in ctx) | Foundation #30 |
| Outbound identity threading helper (re-emit `X-Agentkeeper-Operator-*` + `X-Correlation-Id` downstream) | Foundation #30 |
| Operator-intent audit emitter helper (paired-audit primitive) | Foundation #30 |
| Base downstream HTTP client (`internal/bff/client/{admin,session}`) + health wiring | Foundation #30 |
| Base router, middleware chain, response/error envelope, `/healthz` | Foundation #30 |
| **Users domain DTOs, `client-admin`/`session-manager` method calls, `/api/users/*` handlers, composite detail aggregation, per-verb operator-intent audit, one-time-secret handling, revoke-all-sessions** | **This slice #27** |

**Rationale**: The spec states this slice "depends on the BFF meta/identity
foundation (#30)" and is a "thin fan-out". Re-deriving the service skeleton here
would duplicate #30 and violate Constitution §II (Simple, Production-Grade
Design). Naming the binary `dashboard-api` matches the frontend's
`DASHBOARD_API_URL` default and the issue title `[dashboard-api]`; naming the
package `internal/bff` keeps it distinct from the `web/dashboard` SPA and is
consistent with the `0xx-bff-*` branch family.

**Sequencing / integration note**: `022-bff-meta-identity` and `023-bff-users`
are developed in parallel worktrees. The `023` implementation lands **on top of**
`022` (the `023` branch is merged/rebased after `022`). Until then, `023` code
references foundation seams that compile only once `022` is merged. `tasks.md`
(next step) MUST order a "rebase onto #30" prerequisite before the
implementation tasks.

**Alternatives considered**:
- *Frontend calls `client-admin` / `session-manager` directly (no BFF)* —
  rejected: leaks internal service topology to the browser, cannot enforce the
  operator-intent audit/redaction guarantees server-side, and cannot perform the
  composite aggregation (US2) in one round trip.
- *Reuse `secret-broker` as the BFF* — rejected: `secret-broker` is an
  agent-facing data-plane service with a different threat model; the operator
  dashboard is a separate control-plane surface.
- *Package name `internal/dashboard`* — rejected: collides conceptually with
  `web/dashboard`; `internal/bff` is unambiguous.

---

## R2 — Route surface and `/api/` prefix

**Decision**: Register the Users routes under **`/api/users`** on the
`dashboard-api` router (the BFF serves the literal `/api/...` path; the
`020-frontend-scaffold` nginx sidecar reverse-proxies same-origin `/api/*`
straight through to `DASHBOARD_API_URL` **without** stripping the prefix).
Concrete surface:

| Method | Path | Story | Audit |
|---|---|---|---|
| `GET` | `/api/users` | US1 | none (read) |
| `GET` | `/api/users/{clientId}` | US2 | none (read) |
| `POST` | `/api/users` | US3 | `client.create` |
| `DELETE` | `/api/users/{clientId}` | US3 | `client.delete` |
| `POST` | `/api/users/{clientId}/roles` | US4 | `role.assign` |
| `DELETE` | `/api/users/{clientId}/roles/{roleId}` | US4 | `role.revoke` |
| `POST` | `/api/users/{clientId}/path-rules` | US4 | `path_rule.grant` |
| `DELETE` | `/api/users/{clientId}/path-rules/{ruleId}` | US4 | `path_rule.revoke` |
| `POST` | `/api/users/{clientId}/api-keys` | US5 | `api_key.create` |
| `DELETE` | `/api/users/{clientId}/api-keys/{keyId}` | US5 | `api_key.revoke` |
| `POST` | `/api/users/{clientId}/credentials` | US5 | `credential.create` |
| `POST` | `/api/users/{clientId}/sessions/revoke-all` | US6 | `session.revoke_all` |

**Rationale**: `020-frontend-scaffold` pins the SPA to call same-origin `/api/*`
and proxy to `dashboard-api`; the `020` `COMPLETE_REVIEW.md` left the
prefix-pass-through-vs-strip question open. The 023 spec explicitly states
`/api/users/*`, so we pin **pass-through** (nginx `proxy_pass` keeps the path).
Revoke-all-sessions is modeled as an explicit sub-action `POST
.../sessions/revoke-all` (verb-as-resource) rather than `DELETE
.../sessions`, because it returns a body (`revokedCount`) and is a bulk command,
not idempotent deletion of a single addressable resource.

**Alternatives considered**:
- *Strip `/api/` at nginx, serve `/users/*` on the BFF* — rejected: contradicts
  the 023 spec's `/api/users/*` wording and adds a rewrite rule. The
  reconciling note will be added to the `020` contract if needed, but 023 owns
  the BFF-side path.
- *`DELETE /api/users/{clientId}/sessions`* — rejected: needs a response body for
  the revoked count, which is unconventional for `DELETE`.

---

## R3 — "Shared correlation" linking the operator-intent event to the service event (FR-010, SC-001)

**Decision**: The shared correlation is the **W3C trace ID** of the inbound BFF
request, surfaced two ways:

1. The BFF starts (or continues) a request span; it sets the operator-intent
   audit event's `CorrelationID` field to the active **trace ID** (falling back
   to a fresh `uuid.NewString()` only when no valid span context exists).
2. Every downstream call propagates **W3C trace context** (the existing
   `otelhttp` transport injects `traceparent`), so the underlying
   `client-admin` / `session-manager` request span — and its child `audit.emit`
   span — live inside the **same trace**. Both the operator-intent event and the
   downstream service event are therefore correlated under one trace ID with
   **zero changes to the downstream services**.
3. As an additive convergence aid, the BFF also forwards an explicit
   `X-Correlation-Id: <trace-id>` header (reusing the header name already used by
   `secret-broker`'s correlation middleware). Downstream services that stamp this
   header into their audit event's `CorrelationID` field (receive-side, mirroring
   the operator-identity header contract in `019-operator-identity`) then carry
   the identical value at the field level. This forwarding is owned by the
   foundation's outbound-identity helper (#30); 023 only ensures the correlation
   value is generated once per action and passed to that helper.

**Rationale**: The current `client-admin` and `session-manager` audit emitters
do **not** populate `CorrelationID` from any header (verified in
`internal/admin/service/audit_emitter.go` and
`internal/session/service/audit_emitter.go`). Requiring them to do so would push
work into downstream services and break the "thin fan-out" constraint. Anchoring
the correlation on the **trace ID** satisfies SC-001 ("both events sharing one
correlation") through the trace graph that the platform already emits
(Constitution §V — Observability), needs no downstream change, and still stamps
the BFF event's `CorrelationID` field. The forwarded header is a forward-compatible
hook, not a dependency for the in-scope guarantee.

**Alternatives considered**:
- *BFF-generated UUID forwarded via header, requiring downstream to stamp it* —
  rejected as the *primary* mechanism: it makes SC-001 depend on a downstream
  code change outside this slice's scope. Kept as the optional convergence aid
  (item 3).
- *Persist the linkage only in BFF event metadata (e.g., `downstream_event_id`)* —
  rejected: the downstream event ID is server-assigned and not returned to the
  BFF on the existing endpoints, so the BFF cannot capture it without a response
  shape change downstream.

---

## R4 — Two-event ordering and downstream-failure semantics (FR-012, US3 AS-3, SC-002)

**Decision**: For every mutating action the BFF:

1. Generates the correlation ID (R3) and reads the operator identity from
   context (R7) **before** the downstream call.
2. Executes the downstream fan-out call(s).
3. Emits **exactly one** operator-intent event **after** the downstream call
   returns (success or failure), with `Result.Status`:
   - `success` when the downstream call(s) succeeded,
   - `error` when a downstream call failed (transport error or non-2xx),
   - `denied` reserved for an explicit downstream authorization denial
     (e.g., 403), distinct from generic error.
4. Maps the BFF HTTP response from the downstream outcome (success status or an
   upstream-failure status per R6).

The operator-intent event is emitted on **both** paths (success and failure), so
a downstream failure never suppresses the intent record (FR-012 / SC-002). The
emit is best-effort and MUST NOT change the HTTP outcome of the action (an audit
write failure is logged + counted, never surfaced to the operator), consistent
with the existing `auditEmitter.Emit` (void) pattern.

**Rationale**: Emitting after the call lets the event carry the real outcome
(US3 AS-3). Single-event-per-action keeps the two-event invariant exact (one BFF
intent + one downstream service event). Best-effort emit matches every existing
emitter in the repo and Constitution §V (errors handled explicitly, never
silently dropped — failures are logged + metered).

**Alternatives considered**:
- *Emit intent before the call, then a second "result" event* — rejected:
  produces three events per action and complicates the SC-001 pairing.
- *Block the response on a successful audit write* — rejected: couples operator
  UX latency/availability to the audit sink; contradicts the established
  best-effort emitter contract.

---

## R5 — Composite client-detail aggregation (US2, FR-003, SC-005)

**Decision**: `GET /api/users/{clientId}` composes five parts from existing
downstream reads, fetched **concurrently** via `errgroup` after the path
`clientId` is validated:

| Part | Downstream call | Source of truth |
|---|---|---|
| client record + roles + path-rules | `GET {client-admin}/v1/clients/{clientId}` | `clientProfileResponse` (already includes `roles` + `pathRules`) |
| API keys | `GET {session-manager}/v1/api-keys?client_id={clientId}` | `listAPIKeysResponse` |
| active-session count | `GET {session-manager}/v1/sessions?client_id={clientId}&status=active&start=&end=` (bounded ≤7-day `created_at` windows, paged, see R8) | derived count |

The client profile fetch is the **anchor**: a `404` from it maps to `404` on the
detail (the client does not exist), and the other sub-fetches are not surfaced.
Roles and path-rules require **no extra call** — they are already embedded in the
client-admin profile response.

**Rationale**: Reusing the client-admin profile shape (the same one
`013-clients-list-endpoint` reuses) gives roles + path-rules for free and keeps
one canonical client representation. Concurrency bounds detail latency to ~1 RTT
instead of 3 serial RTTs while keeping per-request work proportional to the
client's own resources (Constitution §II).

**Alternatives considered**:
- *Sequential sub-fetches* — rejected: 3× latency for no benefit.
- *A new downstream "client detail" aggregate endpoint* — rejected: pushes
  composition into a backend service; the BFF exists precisely to aggregate.

---

## R6 — Partial-failure behavior for the composite detail (spec edge case "to be finalized in planning")

**Decision**: **Fail closed, surface the failure** — the detail endpoint never
returns a partial profile. Resolution rules:

- Client-profile fetch `404` → BFF `404 not_found`.
- Any sub-fetch (profile non-404 error, API-keys, or session-count) returns a
  transport error or a non-2xx → BFF `502 upstream_error` (or `503
  upstream_unavailable` when the upstream is unreachable / times out), with the
  failing upstream named in the error `message` and recorded on the span. No
  audit event (reads never audit, FR-014).
- All five parts succeed → `200` with the full composite (SC-005).

**Rationale**: SC-005 requires "all five parts … for 100% of existing clients";
silently dropping a failed part would violate it and could mislead an operator
into thinking, e.g., a client has zero API keys when the keys service was simply
down. Constitution §V forbids best-effort masking of failures. Surfacing a clear
upstream error is the explicit, honest outcome.

**Alternatives considered**:
- *Return `200` with `partial: true` and null sections* — rejected: invites the
  operator to act on incomplete security-relevant data (e.g., believing no keys
  exist) and violates SC-005.
- *Treat empty sub-results as failures* — rejected: an empty keys list or zero
  active sessions is a valid, successful `200` (US2 AS-2).

---

## R7 — Operator attribution and downstream identity threading (FR-015)

**Decision**: Every mutating downstream call is attributed to the acting
operator:

1. The BFF reads `operator.Identity` from the request context (populated by the
   foundation #30 from the dashboard's forwarded identity).
2. On each downstream call the foundation's outbound helper sets
   `X-Agentkeeper-Operator-Name` / `X-Agentkeeper-Operator-Email`
   (the `019-operator-identity` receive-side contract), so the **downstream**
   service event is attributed to the operator.
3. The BFF's own operator-intent event derives its `Actor` from
   `operator.Identity.Attribution()` (`actorType=operator`, `actorID/Name` from
   the operator name/email; falling back to `system` attribution when identity
   is absent — the existing `pkg/operator` semantics).
4. For the two `client-admin` mutations whose request bodies carry an actor
   string — `assignedBy` (role assign) and `createdBy` (path-rule grant) — the
   BFF populates them from the operator identity (name, else email, else
   `"operator"`), so the downstream record names the operator even on fields that
   pre-date header-based identity.

**Rationale**: Reuses the already-shipped `pkg/operator` + `019` header contract;
no new identity model (spec Assumptions). Filling `assignedBy`/`createdBy` from
the operator closes the gap where those two endpoints require an explicit actor
string in the body.

**Alternatives considered**:
- *Hard-code `assignedBy="dashboard"`* — rejected: loses operator attribution
  that FR-015 mandates.

---

## R8 — Active-session count without a dedicated count endpoint (US2, FR-003)

**Hard downstream constraint (verified in `internal/session/domain/session_list.go`
+ `internal/session/transport/http/session_list_handler.go`)**: the
`session-manager` list endpoint is **not** an open-ended filter. Its
`SessionFilter.Validate()` makes `start` **and** `end` (RFC3339) **mandatory**,
rejects any window whose span exceeds **7 days** (`MaxListWindow = 7 * 24h`,
error `"time range must not exceed 7 days"`), and the window applies to the row's
**`created_at`** column. The keyset cursor is ordered
`(client_id ASC, created_at DESC, id ASC)`. Therefore a call of the naive form
`GET /v1/sessions?client_id=&status=active&cursor=` (no `start`/`end`) returns
**`400 validation_failed`** — which, because the composite detail fails closed
(R6), would turn **every** `GET /api/users/{clientId}` into a `502`, breaking
FR-003 and SC-005. The count derivation MUST supply a bounded, ≤7-day
`created_at` window on every page.

**Decision**: Derive the active-session count by iterating **consecutive,
non-overlapping ≤7-day `created_at` windows**, walking backward from "now" to a
configurable **lookback horizon**, and within each window paging
`GET {session-manager}/v1/sessions?client_id={clientId}&status=active&start={windowStart}&end={windowEnd}&cursor={nextCursor}`
via the returned `nextCursor`, summing page lengths across all windows. Concretely:

1. `end₀ = now (UTC)`, `start₀ = end₀ - window` where `window ≤ 7d`
   (`bff.active_session_count_window`, default `168h`); successive windows step
   back by `window` until reaching `now - lookback`
   (`bff.active_session_count_lookback`, default `720h` / 30d).
2. Each list page sets `limit = DefaultPageSize` (50) and walks `nextCursor`
   until empty, bounded by a per-window page cap
   (`bff.active_session_count_max_pages`, default `20`).
3. Sum the active sessions returned across every window/page ⇒
   `activeSessionCount`.
4. Set **`capped = true`** (surfaced as `activeSessionCountCapped` + a span/log
   marker) when either a per-window page cap is hit **or** the oldest window
   (`start = now - lookback`) still returns active rows — i.e. there may be
   active sessions whose `created_at` predates the horizon, so the sum is a
   lower bound.

This **preserves the "active session count" semantics** (a true count of the
client's active sessions) for the overwhelmingly common case while keeping the
work bounded: worst case `ceil(lookback / window) × max_pages × DefaultPageSize`
(default `ceil(30/7)=5 × 20 × 50 = 5000` sessions) before `capped` is reported.

**Why the lookback horizon is sound (and where it is honest about its limit)**:
an active session's `expires_at` is bounded by the session TTL, but
`RefreshExpiry` extends `expires_at` while leaving `created_at` fixed — so a
continually-refreshed long-lived session *could* have a `created_at` older than
the default 30-day horizon. That rare case is exactly what the `capped` marker
makes explicit (the count is a documented lower bound, never a silent
undercount), satisfying Constitution §V (no silent masking). Operators can widen
`bff.active_session_count_lookback` if their session TTL/refresh policy warrants.

**Rationale**: The spec Assumptions state the downstream endpoints "exist" and
this slice is a thin fan-out, so we compose from the existing list endpoint
rather than adding a count endpoint to `session-manager`. The windowing is forced
by the endpoint's mandatory `start`/`end` + 7-day `created_at` cap (above), not a
stylistic choice; the lookback horizon + per-window page cap bound worst-case
work (Constitution §II) and the `capped` marker keeps an over-horizon count
honest.

**Alternatives considered**:
- *Naive `client_id`+`status=active` with `cursor` and no window* — rejected:
  returns `400` (mandatory `start`/`end`), which cascades to a `502` on the whole
  detail. This is the C1 defect being corrected.
- *Redefine the metric as "active sessions created within window W"* — rejected
  as the primary model: it would silently change the meaning of
  `activeSessionCount` and mislead operators; the windowed-sum + `capped` marker
  keeps the true-count semantics with an explicit lower-bound signal instead.
- *Add `GET /v1/sessions/count?client_id=…` to session-manager* — rejected:
  out of scope (downstream change); revisit as a follow-up optimization if
  detail latency becomes a problem.
- *Single-page / single-window count* — rejected: undercounts clients with more
  than one page or whose active sessions span more than one ≤7-day `created_at`
  window, violating "active-session count" accuracy.

---

## R9 — One-time secret display and redaction (US5, FR-009/FR-013, SC-003/SC-004)

**Decision**: For `POST .../api-keys` and `POST .../credentials` the raw secret
(`key` / `secret`) flows **straight from the downstream response into the BFF
HTTP response body and nowhere else**. Hard guarantees enforced in code:

- The raw secret is **never** logged: these two routes opt out of any
  request/response **body** logging; the standard middleware logs request
  metadata only (method, path, status, latency, operator-present), never bodies.
- The raw secret is **never** placed on a span/trace attribute.
- The operator-intent audit event carries **only non-secret identifiers**:
  - API key → `Target{Type: "api_key", ID: <keyID>}` plus metadata
    `{"prefix": <keyPrefix>}`.
  - Credential → `Target{Type: "client", ID: <clientID>}` plus metadata
    `{"credential_id": <credentialID>}`.

**Critical implementation note (sanitizer interaction)**: `pkg/audit.Sanitize`
redacts any **metadata key** containing `secret`, `token`, `password`, or
**`key`** (case-insensitive), and redacts string field **values** containing
those substrings. Therefore the operator-intent event MUST:
- put the API-key id in `Target.ID` (Target.ID is **not** scanned by Sanitize),
  **not** in metadata under a `*key*` name;
- use metadata key **`prefix`** (not `key_prefix`/`api_key_prefix`, which contain
  `key` and would be redacted to `[REDACTED]`);
- use metadata key **`credential_id`** (no sensitive substring) for credentials.
This keeps legitimate non-secret identifiers intact while the sanitizer remains a
defense-in-depth backstop against accidental secret leakage.

**Rationale**: SC-003 requires zero raw secret values in logs/traces/audit and
SC-004 requires exactly-once return. Sourcing the secret directly from the
downstream response and never re-storing it gives exactly-once by construction.
The sanitizer note prevents a real, subtle bug where the intended non-secret
identifiers would themselves be redacted, which would make the audit trail
useless for these high-risk actions.

**Alternatives considered**:
- *Let the BFF re-mint or cache the secret* — rejected: the BFF stores no data
  (spec) and caching a secret would break exactly-once + redaction.
- *Rely solely on `Sanitize` for redaction* — rejected: redaction must be by
  construction (never write the secret); `Sanitize` is the backstop, not the
  primary control.

---

## R10 — Testing strategy (Constitution §I)

**Decision**:
- **Unit (handler)** — `internal/bff/transport/http`: each handler tested with a
  mocked Users service for request parsing, status mapping, and (for reads)
  no-audit assertions.
- **Unit (service)** — `internal/bff/service`: fan-out orchestration with mocked
  `client-admin` / `session-manager` ports + a mock audit emitter; asserts
  paired-audit emission with the correct verb + correlation, downstream-failure
  still emits intent (FR-012), composite aggregation + partial-failure (R6), and
  the redaction guarantees (R9) — including that the secret never appears in the
  emitted event and that `prefix`/`credential_id` survive `Sanitize`.
- **Unit (client)** — `internal/bff/client/{admin,session}`: request shape +
  header threading (operator + correlation) + response decode against
  `httptest.Server`, including non-2xx → typed error.
- **System** — `tests/system/us{1..6}_bff_users_*_test.go` (`//go:build system`)
  with Testcontainers running Postgres + `client-admin` + `session-manager` +
  `dashboard-api`, one end-to-end test per user story, asserting the two-event
  trail (BFF intent + downstream event sharing a correlation/trace), one-time
  secret return with redacted audit, and revoke-all counts.

**Rationale**: Matches the existing repo test taxonomy (handler/service/client
unit tests beside code + `tests/system` story tests) and Constitution §I
(test-first, ≥1 system test per story).

**Alternatives considered**: none — this is the established pattern.

---

## R11 — Language, dependencies, tooling

**Decision**: Go 1.26+ (per `go.mod`). **No new external dependencies** — reuse
`chi`, `viper`, `zap`, OTel SDK, `google/uuid`, `golang.org/x/sync/errgroup`
(promoting it to a **direct** `require` adds **no new module** — `golang.org/x/sync`
is already a transitive dependency in `go.sum`; this is a `go.mod` require-line
move, not a new download), `testify`, Testcontainers-go. Build/test/lint via the
existing `make` targets; add a
`dashboard-api` Docker target + `cmd` entry to the Makefile/Dockerfile and a
`deploy/kustomize/dashboard-api/base` manifest set (foundation #30 likely creates
the base; this slice keeps it in sync if route/health changes require it).

**Rationale**: Constitution §Technical Standards pins the toolchain; the BFF is a
plain chi HTTP service like the others, so no new deps are warranted.

**Alternatives considered**:
- *Add a typed downstream SDK / codegen* — rejected: YAGNI for a handful of
  endpoints; hand-written clients match the existing `internal/broker/client`
  pattern.
