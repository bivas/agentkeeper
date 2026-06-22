# Contract: Operator-Identity Request Headers & Middleware

**Feature**: `019-operator-identity` | **Applies to**: `client-admin`, `session-manager`

This contract defines the inbound interface (HTTP headers + config) that both
services consume, and the middleware behavior. It is the receive side of the
header contract whose producer is the BFF (#27–#30).

## Inbound Headers

| Header (default name) | Meaning | Required |
|---|---|---|
| `X-Agentkeeper-Operator-Name` | Acting operator's display name | No |
| `X-Agentkeeper-Operator-Email` | Acting operator's email | No |

- Header **names** are configurable per service (see Config below). Lookups are
  case-insensitive (Go `http.Header.Get`).
- Header **values** must be printable ASCII (`0x20..0x7E`) and ≤ 128 bytes. A
  value that violates this is treated as **absent** (not rejected).
- Leading/trailing whitespace is trimmed. A value that is empty after trimming
  is treated as absent.

These headers are **advisory identity metadata**, not an authorization input.
Their absence or malformation never fails the request; it only changes
attribution to `system`.

## Configuration

Per-service viper block (defaults shown). The block is keyed `operator` to
match the `pkg/operator` package, the `OperatorIdentity` middleware, and the
`X-Agentkeeper-Operator-*` header names (single canonical name — see spec
Clarifications 2026-06-21):

```yaml
operator:
  name_header: "X-Agentkeeper-Operator-Name"
  email_header: "X-Agentkeeper-Operator-Email"
```

Bound to `AppConfig.Operator` of type `OperatorConfig` (`mapstructure:"operator"`).

Environment overrides (existing `AGENTKEEPER_` prefix, `.`→`_` replacer):

| Key | Env var | Default |
|---|---|---|
| `operator.name_header` | `AGENTKEEPER_OPERATOR_NAME_HEADER` | `X-Agentkeeper-Operator-Name` |
| `operator.email_header` | `AGENTKEEPER_OPERATOR_EMAIL_HEADER` | `X-Agentkeeper-Operator-Email` |

## Middleware Behavior

`OperatorIdentity(nameHeader, emailHeader string) func(http.Handler) http.Handler`

1. Read the two configured headers from the request.
2. Trim and apply the printable-ASCII / length guard; failures → empty.
3. If at least one of the resulting values is non-empty, store
   `operator.Identity{Name, Email}` in the request context via
   `operator.WithIdentity`.
4. If both are empty, store nothing (downstream `FromContext` returns `false`,
   yielding system attribution).
5. Always call the next handler.

**Chain position** (FR-008): registered immediately after `RequestID`, before
`RequestLogging` and `PanicRecovery`-protected handlers, in each service's
`NewRouter`.

**Logging**: the request log gains a boolean `operator_present` field (and
`operator_name` when present). No secret is logged (name/email are not secrets).

## Non-Goals

- Producing/setting these headers (BFF responsibility, #27–#30).
- Authenticating the operator or validating that the email belongs to a real
  account (no new identity system per spec Assumptions).
- Combined-principal headers such as `X-Forwarded-User` (may be configured via
  `name_header` but no special parsing is provided).
