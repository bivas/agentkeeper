# Contract: SecretProvider Interface (Unchanged)

The OpenBao provider implements the existing `SecretProvider` interface without
modification. This contract documents the interface the provider must satisfy.

```go
// pkg/secret/provider.go — NO CHANGES
type SecretProvider interface {
    Get(ctx context.Context, name string) (SecretValue, error)
    Name() string
    Health() HealthStatus
}
```

## Get(ctx, name) Behavior for OpenBao Provider

**Input**: Logical secret name (e.g., `"db/password"`)

**Flow**:
1. `ValidateName(name)` — reuse existing validation
2. Resolve to OpenBao path: `{pathPrefix}/{name}` (or just `{name}` if no prefix)
3. Validate resolved path: no leading `/`, no `//`, no trailing `/`
4. If degraded → return `ErrProviderUnavailable`
5. Clone client with `SessionContext` headers if present in ctx
6. Call `KVv2(mount).Get(ctx, path)` or `KVv1` equivalent
7. Map OpenBao errors to sentinel errors
8. Return `SecretValue{Data: value, Metadata: {"provider": "openbao"}}`

**Error mapping**:
| OpenBao Response | Sentinel Error |
|-----------------|---------------|
| 404 / path not found | `ErrNotFound` |
| 403 / permission denied | `ErrProviderAccessDenied` |
| 503 / sealed / connection refused | `ErrProviderUnavailable` |
| 5xx / unexpected | `ErrProviderInternal` |
| Degraded state | `ErrProviderUnavailable` |

## Name() Behavior

Returns `"openbao"` (constant).

## Health() Behavior

Combines two checks:
1. `sys/health` — OpenBao server reachability and seal status
2. `auth/token/lookup-self` — current token validity and remaining TTL

**Result (binding — must match `plan.md` §Closure (AGE-341 / AGE-342)
Addendum → FR-060 taxonomy byte-for-byte)**:

The combined `HealthWithContext` output is computed in two stages:
first `sys/health` maps to a `Reason` via **Table A**; then
`auth/token/lookup-self` is consulted via **Table B**, but **only
when Table A yields `Healthy=true`** (i.e. the server is reachable
and active). A failed lookup-self on top of a healthy server
downgrades the result to `Healthy=false` with
`Reason = "auth token invalid"`; a failed lookup-self on top of an
already-unhealthy Table A reason does not override — the Table A
reason wins so operators see the root cause.

**Table A — `sys/health` → `Reason` mapping (mirrors `plan.md`
§Per-FR Decisions — FR-060 byte-for-byte, 6 rows; row numbering is
part of the contract and is cited by `plan.md` §Appendix B —
Cross-Artifact Traceability row FR-060 (the reviewer anchor set
that replaces the retired Audit Checklist Proof Matrices))**:

| Row | OpenBao `sys/health` response                                                                                          | `Healthy` | `Reason` (bare token — no `{error}` suffix) |
|-----|------------------------------------------------------------------------------------------------------------------------|-----------|---------------------------------------------|
| 1   | HTTP 501 (uninitialised — `*api.ResponseError.StatusCode == 501`)                                                      | `false`   | `"server uninitialized"`                    |
| 2   | HTTP 429 / 473 (standby — `*api.ResponseError.StatusCode ∈ {429, 473}`)                                                | `false`   | `"server standby"`                          |
| 3   | HTTP 503 (`*api.ResponseError.StatusCode == 503`)                                                                      | `false`   | `"server unreachable"`                      |
| 4   | Network error / non-`ResponseError` / connection refused / DNS failure / context deadline (no HTTP response)           | `false`   | `"server unreachable"`                      |
| 5a  | HTTP 200 with decoded `HealthResponse.Initialized == false` (OpenBao `?uninitcode=200` override)                        | `false`   | `"server uninitialized"`                    |
| 5b  | HTTP 200 with decoded `HealthResponse.Sealed == true` (after Row 5a body-flag precedence)                               | `false`   | `"server sealed"`                           |
| 5c  | HTTP 200 with decoded `HealthResponse.Standby == true` (after Row 5a/5b body-flag precedence)                           | `false`   | `"server standby"`                          |
| 5   | HTTP 200 with `HealthResponse.Initialized == true`, `Sealed == false`, `Standby == false`                                | `true`    | `""` (empty string — no reason on success)  |
| 6   | Any other non-200 from OpenBao (status codes outside the rows 1–4 set)                                                 | `false`   | `"server unreachable"`                      |

**Table B — `auth/token/lookup-self` outcome (applied only when
Table A yields `Healthy=true`; overrides to `Healthy=false` with
`Reason = "auth token invalid"` when the token check fails)**:

| Row | Token state           | `Healthy` | `Reason`               |
|-----|-----------------------|-----------|------------------------|
| 7   | `lookup-self` valid   | `true`    | `""`                   |
| 8   | `lookup-self` invalid | `false`   | `"auth token invalid"` |

**Reason-taxonomy rules (binding)**:

1. `Reason` is always a **bare token** — no interpolation, no
   `"{error}"` suffix, no colon-prefixed detail. Any underlying error
   detail flows through `HealthStatus.Error` (if present on the
   struct) or is logged via the structured logger, never the
   `Reason` field.
2. The five non-empty reasons —
   `"server uninitialized"`, `"server standby"`, `"server sealed"`,
   `"server unreachable"`, and `"auth token invalid"` — plus the
   empty string `""` constitute the **complete enum**. Any code
   path that would produce a different string is a bug and must be
   reclassified into one of these buckets before merge.
3. `*api.ResponseError.StatusCode` is the **authoritative signal**
   on the **error path** (Rows 1–4, 6): the provider MUST NOT parse
   the error-response body for sealed / standby / uninitialised
   signals (fragile across versions). On the **healthy HTTP 200
   path** (Rows 5a / 5b / 5c / 5), OpenBao normalises these
   conditions into a decoded `*api.HealthResponse` whose
   `Initialized` / `Sealed` / `Standby` flags are the authoritative
   source (this mirrors OpenBao's default `?uninitcode=200` override
   which returns HTTP 200 with body flags set for the
   sealed-but-reachable / uninitialised-but-reachable /
   standby-but-reachable conditions). The provider reads these
   typed SDK-decoded flags — not the raw body bytes — so the
   version-fragility concern the rule exists to prevent does not
   apply. Row 5a (`!Initialized`) wins over Row 5b (`Sealed`) which
   wins over Row 5c (`Standby`) on the body-flag path so the more
   specific root-cause reason surfaces.
4. Connection-layer failures (DNS, TCP refused, TLS handshake) and
   any non-200 HTTP response that does not match Table A rows 1–2
   collapse to `"server unreachable"` regardless of the underlying
   Go error type (Table A row 4 for connection-layer, Table A rows
   3 and 6 for non-200 responses outside the 501 / 429 / 473 set).
   The underlying error is logged but not leaked to `Reason`.

## io.Closer Contract (Concrete Type Only)

```go
// pkg/openbao/provider.go — on concrete *OpenBaoProvider
func (p *OpenBaoProvider) Close() error
```

Stops the `TokenLifecycleManager` goroutine. The broker's main.go type-asserts
`io.Closer` at shutdown:

```go
if closer, ok := provider.(io.Closer); ok {
    _ = closer.Close()
}
```
