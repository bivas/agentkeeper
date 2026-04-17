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

| `sys/health` signal (+ status code)                           | Token state           | `Healthy` | `Reason` (bare token — no `{error}` suffix) |
|---------------------------------------------------------------|-----------------------|-----------|---------------------------------------------|
| 200 (active, unsealed, initialised)                            | `lookup-self` valid   | `true`    | `""` (empty string — no reason on success)  |
| 200 (active, unsealed, initialised)                            | `lookup-self` invalid | `false`   | `"auth token invalid"`                      |
| 501 (uninitialised — `*api.ResponseError.StatusCode == 501`)   | any                   | `false`   | `"server uninitialized"`                    |
| 429 (standby — `*api.ResponseError.StatusCode == 429`)         | any                   | `false`   | `"server standby"`                          |
| 503 (sealed — `*api.ResponseError.StatusCode == 503`)          | any                   | `false`   | `"server sealed"`                           |
| network error / non-`ResponseError` / connection refused       | any                   | `false`   | `"server unreachable"`                      |

**Reason-taxonomy rules (binding)**:

1. `Reason` is always a **bare token** — no interpolation, no
   `"{error}"` suffix, no colon-prefixed detail. Any underlying error
   detail flows through `HealthStatus.Error` (if present on the
   struct) or is logged via the structured logger, never the
   `Reason` field.
2. The six reasons above are the **complete enum** — any code path
   that would produce a different string is a bug and must be
   reclassified into one of the six buckets before merge.
3. `*api.ResponseError.StatusCode` is the **authoritative signal**
   for distinguishing sealed / standby / uninitialised — the
   provider MUST NOT parse the OpenBao response body for these
   signals (fragile across versions).
4. Connection-layer failures (DNS, TCP refused, TLS handshake) all
   collapse to `"server unreachable"` regardless of the underlying
   Go error type. The underlying error is logged but not leaked to
   `Reason`.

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
