# Implementation Plan: Real Per-Session Rotation Timestamp (`rotatedAt`)

**Branch**: `032-session-rotated-at` | **Date**: 2026-07-02 | **Spec**: [`spec.md`](./spec.md)

**Input**: Feature specification from `/specs/032-session-rotated-at/spec.md`

## Summary

Replace the dashboard's **latest-rotation proxy** with a real, end-to-end
rotation timestamp. Today the Operator Dashboard grouped-sessions view reports
`latestRotationAt = max(lastActivityAt)` because session-manager exposes no
dedicated per-session rotation timestamp (recorded as Assumption A1 / SC-001 of
`024-bff-sessions`). This feature closes that gap in two sequenced parts within
one spec:

- **(a) session-manager** — add a nullable `rotated_at` column and surface it as
  a per-session `rotatedAt` (RFC 3339, nullable) on the session list read
  (`GET /v1/sessions`) and single-session read (`GET /v1/sessions/{sessionId}`).
  A rotation is the README's **Ephemeral Session Rotation**: the atomic swap of
  an old session for a new one at the ~80% TTL threshold. In the live system the
  swap is performed by the secret-broker's rotation loop, which mints a
  **new session** via `POST /v1/sessions` and swaps to it client-side (the old
  session is abandoned to expire). session-manager therefore stamps `rotated_at`
  on the **newly-created successor session** (equal to its creation time) when a
  create is signalled as a rotation via a new **optional** `rotatesFromSessionId`
  field; ordinary (initial) creates leave `rotated_at` NULL. See research
  [R1](./research.md).
- **(b) dashboard-api BFF** — switch the grouped-sessions aggregation from
  `max(lastActivityAt)` to `max(rotatedAt)` over each client's sessions
  (ignoring sessions with no rotation timestamp), with **no change to the
  response shape**. When a group has no rotated session, `latestRotationAt` is
  empty and is **never** back-filled with the activity proxy.

Technical approach (from research): the change is **additive and
backward-compatible** at every layer — a nullable DB column, an optional request
field, a nullable response field mirroring the existing `revokedAt`, and a
pure in-memory aggregation switch on the (stateless) BFF. No new external
dependencies, no new datastore, no new authorization model, no API version bump
(additive within `/v1`, consistent with `014`/`024`). The secret-broker is wired
to populate `rotatesFromSessionId` in its rotation loop so the production path
records real rotations (justified in Complexity Tracking). See
[`research.md`](./research.md) for every decision.

## Technical Context

**Language/Version**: Go 1.26+ (per `go.mod` → `go 1.26.2`; latest stable per
constitution §Technical Standards).

**Primary Dependencies**: existing repo deps only — chi (HTTP router), viper
(config), zap (structured logging), OpenTelemetry SDK (metrics/traces), cobra
(CLI), `google/uuid`, pgx/v5 + pgxpool (PostgreSQL), golang-migrate/v4
(embedded `iofs` migrations), `pkg/audit` (audit emission), testify +
Testcontainers-go (tests). **No new external dependencies.**

**Storage**: PostgreSQL (session-manager's existing `sessions` table). One new
**nullable** column `rotated_at TIMESTAMPTZ` (default NULL) added by migration
`004_sessions_rotated_at`. No new index (the column is neither filtered nor
ordered on). The BFF remains **stateless** — it owns no storage.

**Testing**: Go `testing` + `testify` unit tests (TDD, table-driven);
Testcontainers-go system tests (`//go:build system`) standing up real
session-manager + PostgreSQL + client-admin + client-auditor (and the
dashboard-api BFF process) — one per user story.

**Target Platform**: Linux containers on Kubernetes (session-manager +
dashboard-api). No deployment topology change; the migration runs via the
existing session-manager migration path on startup.

**Project Type**: Multi-service Go monorepo (backend web-services). This feature
touches session-manager (`internal/session/**`), dashboard-api BFF
(`internal/dashboard/sessions/**`), and — for the live rotation path — the
secret-broker session client/rotator (`internal/broker/**`).

**Performance Goals**: Negligible — no p99 latency regression on `GET
/v1/sessions` (or the BFF's `GET /api/sessions`) versus the existing load-test
baseline. One nullable column adds no measurable cost to existing
keyset-paginated scans; aggregation is the same O(n) min/max pass the BFF
already performs (one extra max over `rotatedAt`). No new SLO beyond that
existing baseline.

**Constraints**: Strictly **additive** — all existing session fields and both
response shapes (session-manager list/get and BFF grouped) are unchanged apart
from the new/re-sourced field (FR-006, FR-008, SC-003). `rotatedAt` is
**nullable**: empty until a real rotation, never substituted with activity /
creation / expiry time (FR-005). The BFF must never fall back to the activity
proxy for `latestRotationAt` (FR-009). No new authorization model (spec
Assumption).

**Scale/Scope**: 1 DB migration; 1 nullable domain field; ~2 session-manager
response fields; 1 optional create-request field; 1 BFF aggregation switch;
small broker wiring. ~3 components, all additive.

**Key dependencies & assumptions**:
- **D1 (in-scope, production-path)** — In the live system the rotation swap is
  driven by the secret-broker (`internal/broker/identity/session_rotator.go`),
  which rotates by calling `POST /v1/sessions` and swapping client-side; it never
  calls the `Refresh` endpoint. For real rotations to populate `rotatedAt` in
  production (FR-012), the broker's rotation create must carry the outgoing
  session id as `rotatesFromSessionId`. This is a small, additive wiring change
  and is **in scope** (see Complexity Tracking C1).
- **A1 (closed by this feature)** — `024-bff-sessions` Assumption A1 / SC-001
  (`latestRotationAt` sourced from `max(lastActivityAt)` because no downstream
  `rotatedAt` existed) is exactly the gap this feature fills; on completion the
  proxy caveat no longer applies (FR-013, SC-004).
- **A2 (non-blocking)** — Additive field is invisible to existing consumers that
  do not read `rotatedAt` (FR-006); no coordinated deploy is required beyond the
  normal "downstream-before-consumer" ordering (session-manager (a) lands before
  the BFF switch (b), spec §Assumptions "Internal sequencing").

## Constitution Check

*GATE: evaluated before Phase 0 and re-evaluated after Phase 1 design.*

| Principle | Verdict | Evidence |
|---|---|---|
| **I. Test-First Delivery** | ✅ PASS | TDD throughout: failing unit tests precede code for the nullable domain field, repo persist/scan + rotation stamping, service rotation-vs-initial create, transport JSON (`rotatedAt` present + null), and the BFF `max(rotatedAt)` accumulator (empty-when-none, mixed populated/empty). One Testcontainers **system test per user story** with realistic deps (US1 session-manager+Postgres; US2/US3 BFF+session-manager+client-admin+client-auditor). See research [R6](./research.md). |
| **II. Simple, Production-Grade Design** | ✅ PASS | Simplest truthful design: one nullable column, one optional additive request field, one nullable response field (mirrors existing `revokedAt`), one in-memory aggregation switch. No new deps, datastore, service, or abstraction. The single non-trivial choice (stamp the successor session, signalled by the broker) is justified in research [R1](./research.md) + Complexity Tracking. |
| **III. Explicit Layer Boundaries** | ✅ PASS | Change lands per layer: schema (`postgres/migrations`), domain field (`domain/session.go`), business rule (`service/session_service.go`), transport mapping (`transport/http/*`). Rotation aggregation stays in the dashboard application layer (`internal/dashboard/sessions`), **not** in session-manager domain. No business logic added to handlers or SQL adapters. |
| **IV. Interface-Driven Composition** | ✅ PASS | Reuses existing seams: `domain.SessionRepository`, `domain.SessionService`, the BFF `SessionLister`. Signatures are extended at those existing boundaries (no speculative new interface). The broker `SessionClient` seam already exists and is extended, enabling fakes in unit tests. |
| **V. Security, Errors, Observability** | ✅ PASS | `rotatesFromSessionId` is validated to belong to the **same authenticated client** — no cross-client rotation stamping (research [R5](./research.md)). Nullable `rotatedAt` handled explicitly at every layer; never silently coerced to an activity/creation value (FR-005). Rotation is observable: `session.create` audit event enriched with `rotated_from_session_id` metadata + a rotation metric label. The BFF surfaces empty rotation truthfully rather than masking it with the proxy (FR-009, Principle V). |
| **Technical Standards** | ✅ PASS | Go + chi + viper + zap + OTel + cobra + testify + Testcontainers; golang-migrate embedded migrations; `make` gates (`fmt`/`lint`/`test`/`test-system`/`vulncheck`); K8s-deployable via the existing startup migration path. No new deps → `go mod tidy` is a no-op for direct requires. |

**Initial gate (pre-Phase 0)**: PASS — the only open item was the stamping
mechanic, which the spec explicitly delegated to planning ("Stamping semantics
resolved in planning") and which is resolved in research [R1](./research.md).

**Post-design gate (after Phase 1)**: PASS — the Phase 1 design introduces no new
violations. One justified complexity (the broker wiring) is recorded below.

## Project Structure

### Documentation (this feature)

```text
specs/032-session-rotated-at/
├── plan.md              # This file (/speckit-plan output)
├── research.md          # Phase 0 — decisions R1–R6
├── data-model.md        # Phase 1 — Session.rotated_at + BFF entities
├── quickstart.md        # Phase 1 — runnable end-to-end validation
├── contracts/           # Phase 1
│   ├── session-manager-sessions-api.md   # additive rotatedAt on /v1/sessions{,/{id}} + rotatesFromSessionId
│   └── bff-grouped-sessions-api.md        # latestRotationAt switched to max(rotatedAt) (shape unchanged)
└── tasks.md             # Phase 2 — created by /speckit-tasks (NOT here)
```

### Source Code (repository root)

```text
internal/session/                                  # (a) session-manager
├── postgres/
│   ├── migrations/
│   │   ├── 004_sessions_rotated_at.up.sql          # ADD COLUMN rotated_at TIMESTAMPTZ NULL
│   │   └── 004_sessions_rotated_at.down.sql        # DROP COLUMN rotated_at
│   └── session_repo.go                             # INSERT/SELECT/scan + rotation stamping
├── domain/
│   ├── session.go                                  # + RotatedAt *time.Time
│   ├── repository.go                               # SessionRepository (Create carries rotation intent)
│   └── service.go                                  # SessionService.Create signature (rotatesFrom)
├── service/
│   └── session_service.go                          # stamp rotated_at on rotation create + audit/metric
└── transport/http/
    ├── handler.go                                  # createSessionRequest.rotatesFromSessionId; getSessionResponse.rotatedAt
    └── session_list_handler.go                     # listSessionItem.rotatedAt

internal/dashboard/sessions/                        # (b) dashboard-api BFF
├── types.go                                        # DownstreamSession.RotatedAt *string
└── group.go                                        # latestRotationAt = max(rotatedAt); empty when none

internal/broker/                                    # (D1) live rotation path
├── identity/
│   ├── types.go                                    # SessionClient.CreateSession signature
│   └── session_rotator.go                          # pass current session id as rotatesFrom on rotate()
└── client/session/
    └── client.go                                   # createSessionRequest.rotatesFromSessionId

tests/system/                                       # one system test per user story
├── us1_session_rotated_at_test.go                  # US1 — rotate → list/get expose rotatedAt (distinct from activity)
├── us2_bff_latest_rotation_test.go                 # US2 — grouped latestRotationAt = max(rotatedAt)
└── us3_bff_never_rotated_test.go                   # US3 — never-rotated group → empty latestRotationAt (no proxy)
```

**Structure Decision**: Multi-service Go monorepo. Part (a) lives entirely under
`internal/session/**` respecting the existing transport→service→domain→postgres
layering; part (b) is the in-memory aggregation switch in
`internal/dashboard/sessions/**`; the production rotation signal is wired through
the existing `internal/broker/**` session client/rotator seam. Migrations follow
the established numbered, embedded (`//go:embed migrations/*.sql`) golang-migrate
convention (next number `004`).

## Complexity Tracking

| Violation | Why Needed | Simpler Alternative Rejected Because |
|-----------|------------|-------------------------------------|
| **C1 — Touch a third component (secret-broker) beyond "session-manager + a small BFF follow-up"** | In production the rotation swap is orchestrated by the broker via `POST /v1/sessions` (never `Refresh`). Without the broker passing `rotatesFromSessionId`, session-manager cannot distinguish an initial create from a rotation, so real rotations would never populate `rotatedAt` and FR-012 (end-to-end) would fail in production. The wiring is additive and minimal (one optional field, populated only in the rotation path). | *Map rotation to the existing `Refresh` endpoint* — rejected: the broker mints a **new token** per rotation (forward secrecy) via Create and never calls Refresh, so stamping on Refresh would record nothing → a hollow feature (research [R1](./research.md)). *Server-side inference* ("client already has an active session ⇒ rotation") — rejected: the domain permits multiple concurrent active sessions per client (`RevokeByClient` revokes *all* active), so inference would mis-stamp (research [R1](./research.md)). |
