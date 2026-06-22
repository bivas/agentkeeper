# Contract: Operator-Intent Audit Events

**Feature**: `023-bff-users` | **Emitter**: foundation #30 operator-intent emitter, invoked from `internal/bff/service`

Defines the BFF-side audit event emitted for every mutating Users action
(FR-010/011/012/013). Built on `pkg/audit.Event` (`SchemaVersion: "1.0"`,
`Source.Service: "dashboard-api"`). Reads emit **nothing** (FR-014).

## Pairing model (FR-010, SC-001)

```
operator action
  ├─ BFF operator-intent event   Source=dashboard-api   CorrelationID=<traceID>
  └─ downstream service event     Source=client-admin|session-manager
                                  (same trace via propagated context; same
                                   X-Correlation-Id value if downstream stamps it)
```

The two events share the **trace ID** as correlation (research R3). The BFF owns
only the operator-intent event; the downstream event is emitted by the existing
downstream service unchanged.

## Emission timing (research R4)

1. Resolve operator identity + correlation (trace ID) before the downstream call.
2. Run the downstream call.
3. Emit **one** operator-intent event with the real outcome:
   - `success` — downstream 2xx
   - `denied` — downstream `403`
   - `error` — any other downstream failure (still emitted — FR-012/SC-002)
4. Emit is **best-effort** (void): a write failure is logged + metered, never
   surfaced to the operator and never changes the HTTP outcome.

## Event field matrix

| Action | Result on success | Target.Type | Target.ID | Metadata (non-secret only) |
|---|---|---|---|---|
| `client.create` | success | `client` | new clientId | `displayName` |
| `client.delete` | success | `client` | clientId | — |
| `role.assign` | success | `client` | clientId | `role_id` |
| `role.revoke` | success | `client` | clientId | `role_id` |
| `path_rule.grant` | success | `client` | clientId | `pattern`, `path_rule_id?` |
| `path_rule.revoke` | success | `client` | clientId | `path_rule_id` |
| `api_key.create` | success | `api_key` | keyId | `prefix` |
| `api_key.revoke` | success | `api_key` | keyId | — |
| `credential.create` | success | `client` | clientId | `credential_id` |
| `session.revoke_all` | success | `client` | clientId | `revoked_count` |

`Actor` is always derived from `operator.Identity.Attribution()`
(`Type=operator`, name/email; `system` fallback when identity absent).

## Redaction guarantees (FR-013, SC-003/SC-004) — MUST hold

1. The raw `key` / `secret` value NEVER appears in any event field, log, or span.
2. `pkg/audit.Sanitize` redacts metadata **keys** and field **values** containing
   `secret`/`token`/`password`/`key`. Therefore:
   - key id lives in `Target.ID` (not scanned), not in a `*key*` metadata key;
   - use metadata key **`prefix`** (NOT `key_prefix` — contains `key` → would be
     `[REDACTED]`);
   - use **`credential_id`** (no sensitive substring).
3. These guarantees are asserted by service-layer unit tests (the emitted event
   never contains the raw secret; `prefix`/`credential_id` survive `Sanitize`)
   and by per-story system tests (audit records contain only identifiers).

## Negative contract (reads)

`GET /api/users` and `GET /api/users/{clientId}` MUST NOT emit any audit event
(FR-014, SC-006). System tests assert zero new events after read calls.
