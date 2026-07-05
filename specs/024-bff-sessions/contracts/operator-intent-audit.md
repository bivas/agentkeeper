# Contract: Operator-Intent Audit Event (paired revoke trail)

**Feature**: `024-bff-sessions` | **Emitter**: dashboard-api (BFF) via `pkg/audit`

Defines the BFF-side audit record produced by `DELETE /api/sessions/{sessionId}`
and how it pairs with the underlying session-manager `session.revoke` event
(FR-005/FR-006/FR-007). Uses the existing `audit.Event` shape — **no schema
change** (`pkg/audit/event.go`).

## The two events

| | Event A — BFF operator-intent | Event B — underlying service event |
|---|---|---|
| Emitter | dashboard-api (this slice) | session-manager (Wave 1, unchanged) |
| `Action` | `session.revoke` | `session.revoke` |
| `Source.Service` | `dashboard-api` | `session-manager` |
| `Target` | `{type: session, id: sessionId}` | `{type: session, id: sessionId}` |
| `Actor` | `operator.Attribution()` (operator / system) | operator (when headers threaded — R9) / system |
| `CorrelationID` | shared correlation id (minted/inbound `X-Request-Id`) | same shared id (Assumption A2 CLOSED by `031-revoke-correlation-id` (issue #42) — stamped via `pkg/httpmw/correlation.go` + `internal/session/service/audit_emitter.go`) |
| `Result.Status` | `success` / `error` reflecting real outcome | downstream's own result |

The **shared correlation id** is the join key (R6). The BFF sets it on Event A and
sends the same value downstream as `X-Request-Id`.

## Event A field rules

```text
audit.Event{
  SchemaVersion: "1.0",
  Action:        "session.revoke",
  Actor:         operator.FromContext(ctx).Attribution()  → {Type, ID, Name},
  Target:        {Type: "session", ID: sessionId},
  Result:        {Status: success|error, Reason: <set on error>},
  Source:        {Service: "dashboard-api"},
  CorrelationID: <shared correlation id>,
  Metadata:      { "downstream_status": "<int>", ["idempotent": "true"] },
}
```

| Rule | Value |
|---|---|
| Actor type | `operator` when identity present, else `system` (reuses `pkg/operator`, `019`) |
| `actor.id` | never empty (operator name/email, or `system`) |
| Result on downstream `200` | `success` |
| Result on downstream `5xx`/timeout/transport | `error` + `Result.Reason` (e.g. `upstream_unavailable`) |
| `metadata.downstream_status` | the raw downstream HTTP status as a string |
| `metadata.idempotent` | `"true"` when the downstream reported an already-revoked (idempotent) revoke |

## Emission decision table (R7)

| Path | Emit Event A? | Result.Status |
|---|---|---|
| Downstream `200` (fresh/idempotent) | **yes** | `success` |
| Downstream `5xx` / timeout / transport error | **yes** | `error` |
| Downstream `404` (unknown id) | **no** (no real target — mirrors `015`) | — |
| BFF `400` (malformed id, no downstream call) | **no** | — |

## Delivery

Event A is written through the same `pkg/audit` path the platform uses: a durable
file sink, optionally wrapped with a best-effort HTTP sink to client-auditor via
`audit.NewMultiAuditor` (`cmd/*/main.go` `newAuditor` pattern). A best-effort HTTP
sink failure never fails the request once the file sink has accepted the event; an
emit failure is logged + counted but the operator-intent record is durably
persisted (Principle V — no dropped audit outcome).

## Acceptance mapping

| Criterion | Verified by |
|---|---|
| SC-002 (paired events, one shared correlation, session target) | US2 system test reads Event A (BFF) + Event B (session-manager) JSONL and asserts shared correlation + session target |
| SC-003 (failure still records operator-intent with truthful result) | US2 failure-variant system test asserts Event A `result=error` + `downstream_status` |
| SC-004 (operator identity conveyed downstream) | US2 system test asserts session-manager Event B is operator-attributed |
| FR-006 (no silent success) | unit test: downstream `5xx` ⇒ Event A `error` **and** BFF status `502`/`504` |
