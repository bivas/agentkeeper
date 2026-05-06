# Contract: Operator-identity propagation

**Feature**: 011-operator-dashboard | **FRs**: FR-010..FR-017, FR-107
**Scope**: How operator identity is extracted at the BFF, propagated to backends, and consumed by backend audit emitters.

This is the **canonical reference** for the operator-identity wire contract. Three FR clusters anchor it:

- **Extraction at the BFF** (FR-010..FR-013) — header trust + dev opt-in.
- **Authorisation posture** (FR-015..FR-017) — no in-product authZ; trust at the network boundary.
- **Propagation to backends + backend-side consumption** (FR-014, FR-107) — the cross-service header schema.

---

## 1. Trust model

```
[ Operator browser ]
        │
        ▼
[ Upstream proxy / SSO ]   ← deployment-named (oauth2-proxy, Pomerium, …)
   stamps headers:
        - X-Forwarded-User
        - X-Forwarded-Email
        │
        ▼
[ nginx static-asset container ]
   - serves /                → static SPA
   - reverse-proxies /api/*  → dashboard-api
   - PRESERVES X-Forwarded-* headers from upstream proxy via proxy_set_header
   - DOES NOT add headers itself
        │
        ▼
[ dashboard-api (BFF) ]
   - chi RequestID middleware    (creates/preserves X-Request-Id)
   - Identity middleware:
        - reads X-Forwarded-User / X-Forwarded-Email
        - on absent → 401 missing_identity (production mode)
        - on dev mode (--dev-operator=name) → synthesise Operator{name}
        - writes Operator{Name, Email} into context.Context
   - emits operator-intent event (actor.type=operator, actor.name=Operator.Name)
   - calls backend with:
        X-Agentkeeper-Operator-Name:    <Operator.Name>
        X-Agentkeeper-Operator-Email:   <Operator.Email> (if non-empty)
        X-Agentkeeper-Correlation-Id:   <chi RequestID>
        X-Request-Id:                   <chi RequestID>
        │
        ▼
[ client-admin / session-manager / client-auditor (backends) ]
   - OperatorAttribution middleware:
        - reads X-Agentkeeper-Operator-Name / -Email
        - if Name non-empty → stash in context as Operator{}
        - read X-Agentkeeper-Correlation-Id (FR-101)
   - existing audit_emitter.go consumes context Operator:
        - present  → actor.type=operator, actor.id=Name, actor.name=Name
        - absent   → existing actor.type=client/service/system shape
   - emits service-primitive audit event with shared correlation_id
```

The trust boundary is the **upstream proxy**. The BFF treats the headers as canonical. The static-asset container is a passive forwarder — it does NOT mint identity headers (FR-013: "MUST NOT add the headers itself if absent").

---

## 2. Header schema

### 2.1 Inbound to the BFF (from upstream proxy / nginx)

| Header | Required | Type | Notes |
|--------|----------|------|-------|
| `X-Forwarded-User` | YES (production) | string (1..200 chars) | Operator name. Configurable header name via `identity.header_name`. |
| `X-Forwarded-Email` | NO | string (RFC 5322) | Operator email. Configurable header name via `identity.email_header_name`. |

Validation:
- `X-Forwarded-User` MUST be non-empty after trim. Empty → treated as absent.
- `X-Forwarded-Email` is best-effort: if present but malformed (e.g. no `@`), it is dropped silently with a DEBUG log. The 401 path is gated only on `X-Forwarded-User`.

### 2.2 BFF → backends (per-call)

| Header | Required | Source | Notes |
|--------|----------|--------|-------|
| `X-Agentkeeper-Operator-Name` | YES (when Operator in context) | `Operator.Name` | Always set on outbound requests when Operator is in context |
| `X-Agentkeeper-Operator-Email` | NO | `Operator.Email` | Set only when non-empty |
| `X-Agentkeeper-Correlation-Id` | YES | chi `RequestID` | Used as `evt.CorrelationID` on the backend's audit event |
| `X-Request-Id` | YES | chi `RequestID` | Existing convention; preserves request-id propagation |
| `User-Agent` | YES | `dashboard-api/<version>` | Service attribution |

### 2.3 Backend OperatorAttribution middleware (consumed)

Each backend service MUST add an `OperatorAttribution` middleware that:

1. Reads `X-Agentkeeper-Operator-Name` and `X-Agentkeeper-Operator-Email`.
2. If `X-Agentkeeper-Operator-Name` is non-empty → stash `Operator{Name, Email}` in `context.Context` under a service-private key.
3. Reads `X-Agentkeeper-Correlation-Id`. If non-empty → stash as the audit emitter's correlation-id for this request.
4. Pass through to the next handler.

Each backend's `audit_emitter.go` is changed to consume the stashed Operator:

```go
func (e *auditEmitter) Emit(ctx context.Context, evt audit.Event) {
    if op, ok := operator.FromContext(ctx); ok && op.Name != "" {
        evt.Actor = audit.Actor{
            Type: "operator",
            ID:   op.Name,
            Name: op.Name,
        }
    }
    if cid, ok := correlation.FromContext(ctx); ok && cid != "" {
        evt.CorrelationID = cid
    } else if evt.CorrelationID == "" {
        evt.CorrelationID = chi.RequestID(ctx)
    }
    // ... existing audit pipeline ...
}
```

If the headers are absent (e.g. a service-to-service call from `secret-broker`), the existing actor shape (`client` / `service` / `system`) is preserved unchanged. **Edge case "actor.type ambiguity" is resolved by header presence.**

---

## 3. BFF identity middleware

### 3.1 Interface

```go
package identity

type Operator struct {
    Name  string
    Email string
}

type Source int
const (
    SourceHeader Source = iota
    SourceDevFlag
)

type OperatorExtractor interface {
    Extract(r *http.Request) (Operator, Source, error)
}
```

Two implementations:

- `headerExtractor{headerName, emailHeaderName}` — production default.
- `devOperatorExtractor{name}` — synthesises identity for the configured CLI flag.

The `main.go` selects which extractor to use:

```go
if cfg.Identity.DevOperator != "" {
    extractor = identity.NewDevOperatorExtractor(cfg.Identity.DevOperator)
    logger.Info("identity.mode", zap.String("mode","dev_operator"),
                zap.String("name",cfg.Identity.DevOperator))
} else {
    extractor = identity.NewHeaderExtractor(cfg.Identity.HeaderName, cfg.Identity.EmailHeaderName)
}
```

### 3.2 Middleware

```go
func Middleware(extractor OperatorExtractor) func(http.Handler) http.Handler {
    return func(next http.Handler) http.Handler {
        return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
            op, source, err := extractor.Extract(r)
            if err != nil {
                rejectionsCounter.WithLabel(reasonOf(err)).Inc()
                writeJSONError(w, http.StatusUnauthorized,
                    "missing_identity", err.Error())
                return
            }
            ctx := WithOperator(r.Context(), op)
            ctx = WithSource(ctx, source)
            next.ServeHTTP(w, r.WithContext(ctx))
        })
    }
}
```

Mounted AFTER chi `RequestID` and BEFORE every route handler.

### 3.3 401 contract

- Body: `{"error":"missing_identity","message":"<reason>"}`
- No `WWW-Authenticate` header (the BFF is not an authentication challenge issuer; the upstream proxy is the SSO authority).
- Counter `dashboard_identity_rejections_total{reason}` increments with `reason ∈ {missing_header, dev_disabled}`.

### 3.4 Dev mode (FR-012)

- `--dev-operator=<name>` CLI flag is the ONLY override (FR-012).
- The flag MUST be logged at startup (Info-level): `"mode":"dev_operator"` `"name":"<value>"`.
- Production deployments MUST NOT set the flag. (Operationally enforced via Helm/Kustomize value review.)

---

## 4. Tests

| Test | What it catches |
|------|-----------------|
| `internal/dashboard/identity/middleware_test.go` | Header present → 200; header absent → 401; `Operator` in context |
| `internal/dashboard/identity/dev_extractor_test.go` | Dev mode synthesises identity; startup-log assertion |
| `internal/admin/transport/http/operator_attribution_test.go` | Backend consumes `X-Agentkeeper-Operator-Name`; absent header → existing shape preserved |
| `internal/session/transport/http/operator_attribution_test.go` | Same |
| `internal/auditor/transport/http/operator_attribution_test.go` | Same |
| `tests/system/operator_dashboard/us5_identity_propagation_test.go` | End-to-end: missing header → 401; present → operator-attributed audit; dev mode → 200 + log |

---

## 5. Edge cases (resolved here)

| Edge case | Resolution |
|-----------|-----------|
| **Operator identity collision** (two operators with same display name across SSO sources) | Treat the header value as canonical; best-effort attribution. Operationally resolved by deployment configuration of the upstream proxy (out of dashboard scope). |
| **Identity header absent** | 401 `missing_identity` (FR-011); SC-007 covers. |
| **`actor.type` ambiguity** (which routes set operator vs. system) | Header presence is the discriminator (§2.3 above). Service-to-service calls without the header preserve the existing shape unchanged. |
| **Dev mode in production** | Operationally prevented; if it slips through, `dashboard_identity_rejections_total` does NOT fire (no rejections), but the startup log `mode=dev_operator` is auditable. |
