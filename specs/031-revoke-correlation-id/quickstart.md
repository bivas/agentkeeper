# Quickstart & Validation: session-revoke correlation-id stamping

**Feature**: `031-revoke-correlation-id`

Runnable validation that a session revoke carrying a known `X-Request-Id` emits a
`session.revoke` audit event (**Event B**) stamped with the **matching**
`correlationId`, and that a revoke with no propagated id keeps the existing
self-generated behavior. See
[`contracts/revoke-correlation.md`](./contracts/revoke-correlation.md) for the
field rules and decision table this validates.

## Prerequisites

- Go 1.26.2+ (`go.mod`), Docker running (Testcontainers), repo `make` targets.
- No new dependencies, config keys, or deployment changes are required.

## Automated validation (authoritative)

Each user story is independently runnable via the `//go:build system` suite.

```bash
# Unit: emitter stamps CorrelationID from context; empty when absent
make test-unit
# or, focused:
go test ./internal/session/service/... -run TestAuditEmitter
go test ./pkg/httpmw/... -run TestCorrelationID

# System (Testcontainers): joined-pair + no-regression + consistency
make test-system
# or, focused (build tag required):
go test -tags system ./tests/system/ -run 'TestUS2_BFFSessionRevoke|TestUS1_RevokeByID|TestUS4_RevokeByClient'
```

Full gate before completion (constitution Delivery Workflow):

```bash
make fmt && make lint && make test && make test-system && make vulncheck
```

### Scenario 1 — Joined revoke trail (US1 / P1 → SC-001, FR-002/003, SC-003)

- **Given** an active session and a dashboard-driven revoke.
- **When** the downstream `DELETE /v1/sessions/{id}` carries `X-Request-Id: <id>`.
- **Then** Event A (`source=dashboard-api`) and Event B (`source=session-manager`)
  both have `Action=session.revoke`, the same `Target={session, sessionId}`, and
  **identical, non-empty** `CorrelationID == <id>`.
- **Test**: `tests/system/us2_bff_session_revoke_test.go` — the Event-B check is
  **unconditional** (`assert.Equal(t, requestID, eventB.CorrelationID)` and
  `eventA.CorrelationID == eventB.CorrelationID`); plus a session-manager-local
  single-session stamp assertion in `tests/system/us1_session_revoke_by_id_test.go`.

### Scenario 2 — No regression for direct callers (US2 / P2 → SC-002, FR-004)

- **Given** a single-session revoke with **no** `X-Request-Id` supplied.
- **When** session-manager processes the revoke.
- **Then** it succeeds and Event B carries a **self-generated, non-empty**
  `CorrelationID` unrelated to any caller value; an **empty/blank** value is
  treated as absent (same fallback).
- **Test**: no-`X-Request-Id` and blank-value variants in
  `tests/system/us4_session_revoke_test.go` / `us1_session_revoke_by_id_test.go`.

### Scenario 3 — Consistency across mutations (US3 / P3 → FR-007)

- **Given** another operator-attributable mutation (e.g. revoke-by-client) invoked
  with a propagated `X-Request-Id`.
- **Then** its audit event(s) also carry that correlation id; without one,
  behavior is unchanged.
- **Test**: `tests/system/us4_session_revoke_test.go` (revoke-by-client audit).

## Manual validation (optional, illustrative)

Against a running session-manager (`:8080` by default) with an active session
`$SID`:

```bash
# 1. Revoke with a known correlation id
curl -i -X DELETE "http://localhost:8080/v1/sessions/$SID" \
  -H "X-Request-Id: demo-corr-12345"

# 2. Inspect the audit JSONL sink (path per service config) and confirm Event B:
#    {"action":"session.revoke","source":{"service":"session-manager"},
#     "target":{"type":"session","id":"<SID>"},"correlationId":"demo-corr-12345", ...}
```

- **Expected**: `correlationId` equals `demo-corr-12345`.
- **Absent-id variant**: repeat without `-H "X-Request-Id: ..."` and confirm
  `correlationId` is a non-empty UUID (self-generated, unrelated).
- **Unknown-id variant**: `DELETE /v1/sessions/<random-uuid>` returns `404` and
  emits **no** `session.revoke` event (nothing stamped).

## Success signals

- All focused unit/system tests above pass; full `make` gate is green.
- A dashboard revoke yields exactly one Event A + one Event B sharing one
  `correlationId` and one `session` target (SC-001/SC-003).
- Direct callers see byte-for-byte pre-feature correlation behavior (SC-002).
- Revoke success/failure outcomes are unchanged (SC-004).
