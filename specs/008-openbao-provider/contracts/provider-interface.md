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

**Result**:
| Server Health | Token Valid | Healthy | Reason |
|--------------|------------|---------|--------|
| OK | Valid | true | — |
| OK | Invalid/Expired | false | `"auth token invalid"` |
| Sealed | Any | false | `"server sealed"` |
| Unreachable | Any | false | `"server unreachable: {error}"` |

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
