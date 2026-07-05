# Quickstart & Validation: Real Per-Session Rotation Timestamp (`rotatedAt`)

**Feature**: `032-session-rotated-at` | **Date**: 2026-07-02

Runnable validation that (a) session-manager persists and exposes a real
per-session `rotatedAt`, and (b) the dashboard-api BFF computes
`latestRotationAt = max(rotatedAt)` — with no response-shape change and no
activity-proxy fallback. Field/endpoint shapes live in
[`contracts/`](./contracts/); entity/column rules live in
[`data-model.md`](./data-model.md); design rationale in
[`research.md`](./research.md). This guide does **not** contain implementation
code — that belongs to `tasks.md` / implementation.

## Prerequisites

- Go 1.26+, Docker (for Testcontainers), `make` (repo dev tools bootstrap via
  `make tools`).
- Migration `004_sessions_rotated_at` present under
  `internal/session/postgres/migrations/` (applied automatically by the
  session-manager startup migration path).

---

## Scenario 1 — session-manager exposes real `rotatedAt` (US1 · FR-001…FR-006)

**Goal**: A rotation successor carries a real `rotatedAt` on the reads; an
initial/never-rotated session is empty; the single-session read agrees with the
list; all prior fields/shape are unchanged.

Steps (against a running session-manager + PostgreSQL):

1. **Create an initial session** — `POST /v1/sessions` **without**
   `rotatesFromSessionId`. Note `sessionId` = `A`.
2. **List** — `GET /v1/sessions?...` including `A`. **Expect**: `A.rotatedAt` is
   `null` (never rotated) and all existing fields are present and unchanged
   (FR-005, FR-006). → US1-AS2, US1-AS4.
3. **Rotate** — `POST /v1/sessions` **with** `rotatesFromSessionId: A`. Note the
   new `sessionId` = `B` (the successor).
4. **List** — **Expect**: `B.rotatedAt` is non-null and equals `B.createdAt`
   (reflects the rotation), and is **distinct** from `B.lastActivityAt` after a
   subsequent validate advances activity (FR-001, FR-002). → US1-AS1.
5. **Get** — `GET /v1/sessions/B`. **Expect**: `rotatedAt` equals the value from
   the list read (FR-004). → US1-AS3.

**Pass**: `A.rotatedAt == null`; `B.rotatedAt == B.createdAt` and later `!=`
`B.lastActivityAt`; list and get agree; no other field changed.

See [`contracts/session-manager-sessions-api.md`](./contracts/session-manager-sessions-api.md).

---

## Scenario 2 — BFF `latestRotationAt = max(rotatedAt)` (US2 · FR-007, FR-008, FR-011)

**Goal**: The grouped view reports the real latest rotation per client, differing
from the activity proxy when they diverge, with an unchanged response shape and no
audit event on the read.

Steps (against BFF + session-manager + client-admin + client-auditor):

1. Seed one client with several sessions, at least two of which are rotation
   successors with **known, differing** `rotatedAt` values; ensure the client's
   latest activity time differs from its latest rotation time.
2. `GET /api/sessions` (default trailing 7-day window, `status=active`).
3. **Expect**:
   - `group.latestRotationAt == max(rotatedAt)` across that client's sessions
     (FR-007, FR-011). → US2-AS1.
   - `latestRotationAt != latestActivityAt` when the two diverge — i.e. rotation
     is real, not the proxy (FR-007). → US2-AS2.
   - The response has the **same fields in the same structure** as pre-feature
     (compare to the `024` grouped shape) (FR-008, SC-003). → US2-AS3.
   - **No** audit event is emitted for the read (FR-008).

**Pass**: `latestRotationAt` equals the seeded `max(rotatedAt)`, diverges from
`latestActivityAt`, shape unchanged, zero audit events.

See [`contracts/bff-grouped-sessions-api.md`](./contracts/bff-grouped-sessions-api.md).

---

## Scenario 3 — never-rotated group → empty, no proxy (US3 · FR-009, FR-010)

**Goal**: A group whose sessions were never rotated reports an empty
`latestRotationAt` (never the activity proxy); a mixed group uses the max over
populated values only; the field stays present.

Steps:

1. Seed a client whose sessions were **all** created without rotation
   (`rotatedAt == null` for each).
2. `GET /api/sessions`. **Expect**: that group's `latestRotationAt == ""`
   (present but empty) and **not** equal to `max(lastActivityAt)` (FR-009). →
   US3-AS1, US3-AS3.
3. Seed a second client with a **mix** of rotated and never-rotated sessions.
   **Expect**: `latestRotationAt == max(rotatedAt over the rotated ones)`, ignoring
   the null ones (FR-010). → US3-AS2.

**Pass**: never-rotated group → `""` (not proxy, field present); mixed group →
max over populated only.

---

## Automated gates (constitution §Delivery Workflow)

Run from the worktree root; these are the gates the feature must pass:

```bash
make fmt          # gofmt + goimports
make lint         # golangci-lint
make test-unit    # unit tests (incl. internal/session/... and internal/dashboard/...)
make test-system  # Testcontainers system suite (//go:build system) — US1/US2/US3 end-to-end
make vulncheck    # govulncheck
make build        # compiles all services (incl. session-manager + dashboard-api)
```

Scoped fast loops during development:

```bash
make test-unit-session      # unit tests for internal/session/...
make test-dashboard-api     # unit tests for internal/dashboard/...
make test-system-session    # system tests filtered to Session*
```

**Mapping**: Scenario 1 ↔ `tests/system/us1_session_rotated_at_test.go`;
Scenario 2 ↔ `tests/system/us2_bff_latest_rotation_test.go`; Scenario 3 ↔
`tests/system/us3_bff_never_rotated_test.go` (one system test per user story,
research [R6](./research.md)); plus updated unit tests in
`internal/session/...` and `internal/dashboard/sessions/group_test.go` (the
former proxy assertion `latestRotationAt == max(lastActivityAt)` becomes the real
`max(rotatedAt)` semantics).

## Success criteria coverage

| Success criterion | Validated by |
|---|---|
| SC-001 (real `rotatedAt` for rotated sessions) | Scenario 1 |
| SC-002 (`latestRotationAt = max(rotatedAt)`) | Scenario 2 |
| SC-003 (grouped shape unchanged) | Scenario 2 |
| SC-004 (`024` A1 proxy caveat no longer applies) | Scenarios 2 + 3 |
| SC-005 (never-rotated → empty end-to-end, zero proxy) | Scenario 3 |
| SC-006 (end-to-end propagation covered by tests) | Scenarios 1–3 (system tests) |
