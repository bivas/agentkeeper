# Contract: Revoke correlation-id propagation & Event B stamping

**Feature**: `031-revoke-correlation-id` | **Emitter**: session-manager via `pkg/audit`

Defines how session-manager sources the correlation id for the
`session.revoke` audit event (**Event B**) it emits from
`DELETE /v1/sessions/{sessionId}`, and how that id pairs with the dashboard's
operator-intent event (**Event A**, delivered by `024-bff-sessions`). Uses the
existing `audit.Event` shape — **no schema change** (`pkg/audit`, FR-005). This
contract documents already-implemented behavior; the feature's job is to
guarantee it with tests. Cross-reference:
`specs/024-bff-sessions/contracts/operator-intent-audit.md`.

## Inbound correlation surface (session-manager)

Resolved once per request by the shared `pkg/httpmw.CorrelationID` middleware
(mounted in `internal/session/transport/http/routes.go`), stored in the request
context via `operator.WithCorrelationID`.

| Step | Rule |
|---|---|
| 1. Preferred header | `X-Correlation-Id` (sanitized) |
| 2. Fallback header | `X-Request-Id` (sanitized) — the surface the dashboard revoke path forwards (FR-001) |
| 3. Fallback mint | fresh UUID v4 when both are absent/invalid |
| Sanitization | `SanitizeOperatorValue`: trim; reject `> 128` bytes and non-printable ASCII; whitespace-only ⇒ absent |
| Multiple values | `http.Header.Get` returns the first value deterministically |
| Response echo | resolved id echoed on `X-Correlation-Id` |

> Ordering note: `RequestID` middleware runs **before** `CorrelationID` and
> normalizes/validates `X-Request-Id` (regenerating when absent/invalid, same
> 128-byte printable bound), so the `X-Request-Id` fallback always sees a valid
> value.

## Event B field rules (session-manager `session.revoke`)

```text
audit.Event{
  SchemaVersion: "1.0",
  Action:        "session.revoke",
  Actor:         operator.FromContext(ctx).Attribution()  → {Type, ID, Name},
  Target:        {Type: "session", ID: sessionId},
  Result:        {Status: "success"},
  Source:        {Service: "session-manager"},
  CorrelationID: operator.CorrelationIDFromContext(ctx),   // ← the only sourcing change
  Metadata:      { "client_id": "<uuid>", ["idempotent": "true"] },
}
```

| Rule | Value |
|---|---|
| `CorrelationID` when caller propagated a valid id | that exact value (equals Event A's — FR-002/FR-003) |
| `CorrelationID` when absent/empty/invalid | self-generated UUID (unchanged from pre-feature — FR-004) |
| Every other field | unchanged (FR-005) |
| Stamping vs. revoke outcome | independent; stamping/emission never fails or alters the revoke (FR-006) |

## The two paired events

| | Event A — dashboard-api operator-intent | Event B — session-manager (this feature) |
|---|---|---|
| `Action` | `session.revoke` | `session.revoke` |
| `Source.Service` | `dashboard-api` | `session-manager` |
| `Target` | `{session, sessionId}` | `{session, sessionId}` |
| `CorrelationID` | shared id (inbound/minted `X-Request-Id`) | **same shared id** (adopted from `X-Request-Id`) |

The shared correlation id is the join key: Event A sets it and forwards it
downstream as `X-Request-Id`; Event B adopts it. This closes Assumption A2 of
`024-bff-sessions`.

## Stamping decision table

| Inbound on revoke request | Event B emitted? | Event B `CorrelationID` |
|---|---|---|
| Valid `X-Request-Id` (or `X-Correlation-Id`) | yes (200) | the propagated value |
| Absent | yes (200) | self-generated UUID |
| Empty / whitespace-only | yes (200) | self-generated UUID (treated as absent) |
| Oversized / non-printable | yes (200) | self-generated UUID (sanitized/regenerated; revoke never fails) |
| Idempotent revoke (already revoked) | yes (200, `metadata.idempotent=true`) | the propagated value (or fallback) |
| Unknown session id | **no** (404, no `session.revoke` event) | — (nothing stamped) |
| Audit write fails | best-effort (logged + counted) | revoke outcome unchanged (FR-006) |

## Delivery

Event B is written through the same `pkg/audit` path (file sink, optionally
wrapped with a best-effort HTTP sink to client-auditor). A best-effort HTTP-sink
failure never fails the revoke once the file sink accepted the event; emit
failures are logged (`session.audit.emit_failed`) and counted
(`session_audit_emit_total{status=failure}`) — no dropped audit outcome
(Principle V).

## Acceptance mapping

| Criterion | Verified by |
|---|---|
| SC-001 / FR-002 / FR-003 (paired events share one correlation id, same target) | US1 system test: dashboard revoke ⇒ Event A + Event B carry identical `CorrelationID` and same `session` target (unconditional) |
| SC-002 / FR-004 (no regression for direct callers) | US2 test: revoke with no `X-Request-Id` ⇒ Event B `CorrelationID` non-empty & self-generated; empty/blank treated as absent |
| SC-003 / FR-008 (retrievable joined pair) | US1 system test reads both JSONL records by the shared id |
| SC-004 / FR-006 (revoke outcome unchanged; best-effort) | idempotent-stamped + emit-failure-does-not-fail-revoke assertions |
| FR-007 (P3 consistency) | revoke-by-client under a propagated id stamps it (shared context path) |
