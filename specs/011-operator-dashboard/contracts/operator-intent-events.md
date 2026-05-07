# Contract: Operator-intent audit events

**Feature**: 011-operator-dashboard | **FRs**: FR-100..FR-108
**Scope**: Wire shape + emission discipline for the operator-intent audit event family emitted by the BFF.

This document is the **catalogue + invariants** for the `operator.<verb>` audit event namespace introduced by the dashboard. The data-model file (`data-model.md` §1.2) carries the metadata schema; this contract carries the wire shape, emission rules, and pairing semantics.

---

## 1. Two-event pattern (FR-100)

For every operator-initiated mutation flowing through the BFF:

1. The BFF emits an **operator-intent event** to `client-auditor` (`POST /v1/events`) — `actor.type=operator`, `action=operator.<verb>`. Source: `dashboard-api`.
2. The downstream backend service (`client-admin`, `session-manager`, `secret-broker`) emits its **service-primitive event** as it normally does — `actor.type=operator` (FR-107) when the operator headers are present, with the existing primitive action (e.g. `client.created`, `session.revoke`). Source: that backend service.
3. Both events carry the same `correlation_id` (FR-101) — the chi RequestID of the inbound BFF request.

The two-event pair is queryable via:

```
GET /v1/events?correlation_id=<id>
```

which returns the operator-intent + the primitive (potentially multiple primitives if the operator action triggered cascading primitives — e.g. the cascade-delete-client case below).

---

## 2. Action namespace (FR-102)

| Verb prefix | Allowed actions |
|-------------|-----------------|
| `operator.client.` | `create`, `delete` |
| `operator.role.` | `assign`, `revoke` |
| `operator.pathrule.` | `grant`, `revoke` |
| `operator.apikey.` | `create`, `revoke` |
| `operator.credential.` | `create`, `revoke` |
| `operator.session.` | `revoke` |
| `operator.sessions.` | `revoke_all` |
| `operator.audit.` | `export` |

The strings above mirror **FR-102 verbatim** — `pathrule` is one
token (no underscore), `credential` is singular for both `create`
and `revoke`, and `audit.export` is the FR-106 read-path carve-out.
Implementations MUST encode this catalogue as a closed `const` set
in `internal/dashboard/operatorintent/verbs.go` and the
`verbs_test.go` table-driven test MUST assert byte-equality with
the spec FR-102 list.

The `operator.<verb>` prefix is the **discriminator** for operator-attributed audit events. Service-primitive events do NOT use this prefix; they keep their existing schema (`client.created`, `session.revoke`, etc.).

---

## 3. Event shape

The operator-intent event reuses the canonical `pkg/audit.Event` schema. Fields specific to operator-intent:

| Field | Value |
|-------|-------|
| `schema_version` | `1` (existing) |
| `id` | `google/uuid.NewString()` (existing) |
| `timestamp` | `time.Now().UTC()` (existing) |
| `action` | `operator.<verb>` (this contract) |
| `actor.type` | `"operator"` |
| `actor.id` | `Operator.Name` (no separate operator ID source) |
| `actor.name` | `Operator.Name` |
| `target.type` | per Action Catalogue (`data-model.md` §1.2) |
| `target.id` | the affected entity's UUID |
| `target.name` | optional — display name of the target |
| `result.status` | `success` \| `error` \| `denied` |
| `result.reason` | optional — short, redacted (≤256B) |
| `source.service` | `"dashboard-api"` |
| `source.version` | the BFF binary version |
| `source.instance` | hostname / pod name |
| `correlation_id` | the chi RequestID of the inbound request |
| `metadata` | per Action Catalogue (`data-model.md` §1.2) — FR-108 allowlist |

---

## 4. Emission discipline

### 4.1 Always-emit invariant (FR-104)

Every BFF service-layer mutation MUST emit one operator-intent event regardless of downstream success:

```go
func (s *Service) DeleteClient(ctx context.Context, id string) (err error) {
    intent := operatorintent.Intent{
        Action:     "operator.client.delete",
        TargetType: "client",
        TargetID:   id,
    }
    defer func() {
        if err != nil {
            intent.ResultStatus = operatorintent.ResultError
            intent.ResultReason = redactErrorReason(err)
        } else {
            intent.ResultStatus = operatorintent.ResultSuccess
        }
        s.emitter.Emit(ctx, intent)
    }()
    return s.clientAdmin.DeleteClient(ctx, id)
}
```

The `defer` guarantees emission on every exit path. This is **the FR-104 contract**.

### 4.2 Read paths exempt (FR-105)

Read endpoints (`GET /api/users`, `GET /api/sessions`, `GET /api/audit/events`, etc.) do NOT emit operator-intent events. The audit-export action IS audited (it is operator-driven and security-relevant).

### 4.3 Audit-of-audit excluded (FR-106)

The operator-intent emit itself MUST NOT trigger another operator-intent emit. The emitter is implemented to call `pkg/audit.Auditor.Write` directly with NO wrapping. This is structurally guaranteed by the absence of audit middleware on the emit's HTTP path — the emit's HTTP path uses a dedicated `*http.Client` that does NOT pass through any audit-emitting transport.

### 4.4 Best-effort emission

The BFF auditor is built via `pkg/audit.NewHTTPAuditor` directly (HTTP-only, no file sink — BFF is stateless per `plan.md` §Storage; `pkg/audit.MultiAuditor` is NOT used here because its constructor requires a `*FileWriter` primary per `pkg/audit/multi.go` Cross-Entity Invariant 3). Operator-intent emission is therefore best-effort: if the HTTP sink fails (central `client-auditor` down, network partition, retry budget exhausted per the 010-kind-up-dev `pkg/audit` HTTP-sink contract — `MaxAttempts=4`, `Backoffs=[100ms,500ms,2s]` ±20% jitter), the BFF does NOT fail the operator's request; it logs at ERROR + increments `dashboard_operator_intent_emit_failures_total{reason}` and proceeds. The durability tier for operator-intent events lives one HTTP hop away in the central `client-auditor`'s own file sink — so a successful HTTP-sink delivery yields the same end-to-end durability guarantee as a file-sink write on the BFF would have, and a failed HTTP-sink delivery is the only loss surface (an operationally rare event surfaced via the failure counter + ERROR log).

---

## 5. Metadata redaction (FR-108)

### 5.1 Allowed fields per action

See `data-model.md` §1.2 for the per-action allowlist. The summary:

| Allowed | Type | Reason |
|---------|------|--------|
| `*_id` (UUID-shaped) | string | identifier; not secret |
| `api_key_prefix` (8-char) | string | display-safe prefix |
| `revoked_count` | int | non-secret count |
| `format` (csv/jsonl) | string | enum |
| `filter_summary` (≤512B redacted) | string | non-secret query summary |
| `correlation_id` | string | already exposed in pairing |

### 5.2 Forbidden fields

| Forbidden | Why |
|-----------|-----|
| Raw `api_key` value | FR-108 + SC-005 |
| Credential password / shared secret | FR-108 |
| Bearer / OAuth tokens | FR-108 |
| Email contents (e.g. password reset token) | n/a (out of scope) |
| Stack traces | excessive cardinality + may carry secrets |
| Free-text user input from the SPA | not validated; could carry secrets pasted by operator |

### 5.3 Catching tests (FR-152)

- `internal/dashboard/operatorintent/redaction_test.go` — for every Action value, build a fixture metadata map; assert that no value matches the regex `^[A-Za-z0-9_-]{20,}$` UNLESS the field name is in the allow-list (i.e. no opaque secret-shaped string slips through).
- `internal/dashboard/transport/http/users_handler_test.go` — record every log line + span attribute + audit-event metadata blob during a `POST /api/users/{id}/api-keys` flow; assert that the `raw_key` value (a known fixture string) does NOT appear in any of them.
- `tests/system/operator_dashboard/us1_onboarding_test.go` — same assertion, end-to-end (FR-153, SC-005).

---

## 6. Cascading primitives

Some operator actions trigger MULTIPLE service-primitive events:

| Operator action | Primitives |
|-----------------|-----------|
| `operator.client.delete` | `client.delete` + per-role `role.revoked` + per-path-rule `path_rule.revoked` + per-api-key `apikey.revoked` + per-credential `credential.revoked` + per-session `session.revoke` (cascade) |
| `operator.sessions.revoke_all` | one `session.revoke` per affected session |

All cascading primitives share the same `correlation_id` as the operator-intent event. Querying by `correlation_id` therefore returns the full cascade.

---

## 7. SPA visibility

The SPA's Audit tab can render operator-intent + primitive pairs as a single grouped row (FR-078 — group by correlation_id). The detail drawer (FR-079) shows both events side by side. The catalogue in §2 above is the SPA's whitelist for the "Show only operator actions" filter (FR-078-style) — not implemented in v1 SPA but reserved.

---

## 8. Wire envelope (POST /v1/events to client-auditor)

The BFF emits via `pkg/audit.Auditor.Write` which `pkg/audit.NewHTTPAuditor` translates into a `POST /v1/events` request with body:

```json
{
  "id": "uuid",
  "schema_version": 1,
  "timestamp": "RFC3339Nano",
  "action": "operator.client.create",
  "actor": {"type":"operator","id":"alice","name":"alice"},
  "target": {"type":"client","id":"<new-client-uuid>","name":"team-bob"},
  "result": {"status":"success"},
  "source": {"service":"dashboard-api","version":"v0.1.0","instance":"<pod-name>"},
  "correlation_id": "<chi-request-id>",
  "metadata": {}
}
```

The auditor's existing `POST /v1/events` handler accepts this without schema change. The auditor MUST also (existing behaviour) write to its file sink. Since we are also changing the auditor to expose `GET /v1/events` (R9), the operator-intent event is queryable via the same surface.
