# Contract: Operator-Identity Middleware (inbound extraction + enforcement + dev-operator)

**Feature**: `022-bff-meta-identity` | **Package**: `internal/dashboard/identity` | **Reused by**: BFF slices #27 (Users), #28 (Sessions), #29 (Audit) per FR-010

This is the **produce/enforce** side of the operator-identity contract. It is stricter than the backend's permissive `pkg/httpmw.OperatorIdentity` (019): the BFF **rejects** identity-less requests in production and **synthesizes** an operator in development. It reuses `pkg/operator.Identity` and the `pkg/httpmw` canonical header constants.

---

## Inbound headers (read from the incoming request)

| Header (default name) | Config key | Meaning |
|---|---|---|
| `X-Agentkeeper-Operator-Name` | `operator.name_header` | acting operator's display name |
| `X-Agentkeeper-Operator-Email` | `operator.email_header` | acting operator's email (optional) |

**Sanitization** — single-sourced by **exporting** `pkg/httpmw.SanitizeOperatorValue` (promote the current unexported `sanitizeOperatorValue`; see `tasks.md` T017) and calling it directly, rather than re-implementing the rule:
1. `strings.TrimSpace` the raw value.
2. Reject (⇒ `""`) if empty, length > 128 bytes, or any byte is outside printable ASCII `0x20..0x7E`.
3. A value that is `""` after this is **absent**.

**Usable identity**: `name != "" || email != ""` after sanitization (FR-001, FR-004).

> **Trust boundary**: these headers are trusted only because a production deployment places the BFF behind an identity-injecting proxy that sets them and strips any client-supplied copies. The BFF does not authenticate the operator (FR-012; inherited from 019 `COMPLETE_REVIEW.md`). This MUST be captured as a deployment note.

---

## Middleware signature & behavior

```go
// Mw returns chi-compatible middleware enforcing the rules below.
func Mw(cfg Config, logger *zap.Logger, metrics *Metrics) func(http.Handler) http.Handler
```

Per request:

1. Read + sanitize the two inbound headers → candidate `Identity{Name,Email}`.
2. **If usable**: `r = r.WithContext(operator.WithIdentity(ctx, id))`; call next.
3. **Else if `dev.enabled`**: inject the synthetic identity `Identity{Name: dev.name, Email: dev.email}`; call next.
4. **Else (production, absent)**: short-circuit with `401 Unauthorized` + `{"error":"unauthorized","message":"operator identity required"}`; increment the rejection counter; **do not** call next (⇒ no handler, no downstream call — FR-003/SC-001).
5. Proxy-supplied identity always takes precedence over the synthetic one (the synthetic only fills a gap).

**Logging**: the request log gains `operator_present` (bool) and `operator_name` (when present). Header *values* are never logged at rejection. The relaxed dev mode is announced **once at startup** (not per request), at `warn` level, including the synthetic operator name (FR-005, US3 AC#2, SC-006).

---

## Truth table

| `dev.enabled` | Usable proxy identity? | Result |
|---|---|---|
| false (prod) | yes | context = proxy identity → next handler |
| false (prod) | no | **401**, no handler, no downstream call |
| true (dev) | yes | context = proxy identity → next handler (proxy wins) |
| true (dev) | no | context = synthetic `{dev.name, dev.email}` → next handler |

Acceptance mapping: US1 (rows 1, 3), US2 (row 2 — incl. blank/whitespace-only values treated as absent), US3 (rows 2 vs 4).

---

## Configuration

```yaml
operator:
  name_header:  "X-Agentkeeper-Operator-Name"   # inbound (FR-002, configurable)
  email_header: "X-Agentkeeper-Operator-Email"  # inbound (FR-002, configurable)
  dev:
    enabled: false        # default false = production mode
    name:    ""           # REQUIRED non-blank when enabled
    email:   ""           # optional
  downstream:             # see downstream-threading.md
    name_header:  "X-Agentkeeper-Operator-Name"
    email_header: "X-Agentkeeper-Operator-Email"
```

Env overrides (existing `AGENTKEEPER_` prefix, `.`→`_`): `AGENTKEEPER_OPERATOR_NAME_HEADER`, `AGENTKEEPER_OPERATOR_EMAIL_HEADER`, `AGENTKEEPER_OPERATOR_DEV_ENABLED`, `AGENTKEEPER_OPERATOR_DEV_NAME`, `AGENTKEEPER_OPERATOR_DEV_EMAIL`.

**Startup validation**: `dev.enabled=true` with a blank `dev.name` is a fatal config error (fail fast).

---

## Non-goals

- Producing/authenticating the proxy identity (out of scope; the proxy/SSO integration is external — spec Assumptions).
- Per-operator authorization — all authenticated operators are equal (FR-011); this middleware makes a presence decision, not an authorization decision.
- Any password/cookie/session login surface (FR-012).
