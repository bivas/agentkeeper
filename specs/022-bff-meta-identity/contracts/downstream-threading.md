# Contract: Downstream Identity Threading + Roles Read-Through

**Feature**: `022-bff-meta-identity` | **Packages**: `internal/dashboard/identity` (injector), `internal/dashboard/upstream/admin` (roles client) | **Reused by**: #27/#28/#29 per FR-010

This is the BFF → backend producer side of the operator-identity wire contract whose receive side is defined by 019 (`specs/019-operator-identity/contracts/operator-identity-headers.md`). It guarantees every BFF-originated backend call carries the acting operator so the backend can attribute its audit events (FR-009, SC-002).

---

## Downstream injector

```go
// InjectDownstream sets the configured operator headers on req from the
// identity in ctx. No-op when no identity is present in ctx.
func InjectDownstream(ctx context.Context, req *http.Request, names DownstreamHeaders)
```

Behavior:
1. `id, ok := operator.FromContext(ctx)`; if `!ok`, do nothing (the BFF would not reach here in production because the inbound middleware already rejected identity-less requests — but the injector is defensive and reusable).
2. If `id.Name != ""`, set `req.Header.Set(names.NameHeader, id.Name)`.
3. If `id.Email != ""`, set `req.Header.Set(names.EmailHeader, id.Email)`.
4. Empty fields are omitted (an empty value is "absent" per the 019 receive contract).

A **synthetic** (dev-operator) identity is threaded identically to a proxy-supplied one — both come from the same request context (US5 AC#2).

**Header names** (default = canonical 019 constants, configurable independently of inbound — research R7):

| Outbound header (default) | Config key |
|---|---|
| `X-Agentkeeper-Operator-Name` | `operator.downstream.name_header` |
| `X-Agentkeeper-Operator-Email` | `operator.downstream.email_header` |

---

## Roles read-through client (`internal/dashboard/upstream/admin`)

Implements the narrow `RoleCatalog` seam the `RolesHandler` depends on (Principle IV). Modeled on `internal/broker/client/admin/client.go`.

```go
type RoleCatalog interface {
    ListRoles(ctx context.Context) ([]Role, error)
}

type Role struct {
    ID        string
    Name      string
    CreatedAt string // RFC 3339, passed through
}
```

`ListRoles` behavior:
1. Build `GET {client_admin.base_url}/v1/roles` with the request context.
2. `InjectDownstream(ctx, req, cfg.Operator.Downstream)` — thread the operator identity (FR-009).
3. Inject W3C trace context; start a span; record a call-duration histogram.
4. Bounded body read (`io.LimitReader`, e.g. 1 MiB) of client-admin's `{"roles":[{"id","name","createdAt"}]}`.
5. **Success (200)**: return the decoded roles **verbatim** (no reorder/filter/default) — SC-004.
6. **Failure** (transport error, non-200, decode error, or context cancellation): return a wrapped error (e.g. `ErrClientAdminUnavailable`). The handler maps this to `502` and **never** fabricates a catalog (FR-013).

`HealthCheck(ctx)` probes client-admin `GET /healthz` for the BFF's `/readyz`.

---

## Acceptance mapping

| Scenario | Source |
|---|---|
| Authenticated operator ⇒ name+email conveyed downstream in `X-Agentkeeper-Operator-*` | US5 AC#1, FR-009 |
| Synthetic dev operator conveyed downstream the same way | US5 AC#2 |
| `/api/roles` returns the same set client-admin exposes | US4 AC#1, SC-004 |
| Roles read emits no audit event | US4 AC#2, FR-008/SC-005 |
| Upstream catalog unavailable ⇒ failure surfaced, not fabricated | US4 edge case, FR-013 |
| Mechanism reusable by Users/Sessions/Audit slices | FR-010 |

---

## Non-goals

- Backend-side consumption/attribution (already delivered by 019 on client-admin/session-manager — spec Assumptions).
- Mutating downstream calls (none in this slice; the injector is the shared primitive the mutating slices #27/#28/#29 will reuse).
