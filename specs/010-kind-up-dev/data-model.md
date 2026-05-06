# Data Model — One-Command Kind Bring-Up (`make kind-up`)

**Feature**: `010-kind-up-dev` · **Date**: 2026-05-05
**Plan**: [`plan.md`](./plan.md) · **Research**: [`research.md`](./research.md)

This feature is infrastructure-shaped: there are no persistent business
entities and no database schema changes. The "data model" describes the
three concrete cross-system artefacts the implementation owns: the
**Make-target contract**, the **Kustomize manifest set**, and the
**audit pipeline composition**. Each is enumerated with its fields,
relationships, validation rules, and (where applicable) state
transitions.

---

## Entity 1 — Make-Target Contract

**Identity**: target name (string, conventionally `kind-*`).
**Lifetime**: per `make` invocation.
**Owner**: `Makefile` recipe + delegated `kind/*.sh` helper.

### Fields

| Field | Type | Notes |
|-------|------|-------|
| `name` | string | One of the twelve names enumerated in FR-002. |
| `inputs.env` | map<string,string> | Variables the target reads (e.g., `KIND_CLUSTER_NAME`, `KB_NAMESPACE`, `PROVIDER`, `KIND_TIMEOUT`). |
| `inputs.files` | list<path> | Files the target reads (e.g., `kind/cluster.yaml`, `deploy/kustomize/dev/kind/`). |
| `preconditions` | list<string> | What MUST be true before the target runs (e.g., "Docker daemon reachable"). |
| `effect` | string | Mutation produced by the target. |
| `success_exit_code` | int | Always `0`. |
| `failure_exit_codes` | list<{code,reason,diagnostic}> | Documented non-zero exits. |
| `idempotent` | bool | True for all targets except `kind-port-forward` (Decision 8). |
| `progress_lines` | list<regex> | Per-milestone stdout lines (FR-007). |

### Relationships

- `kind-up` **composes** `kind-create` → `kind-build` → `kind-load` →
  (`kind-load-infra`) → (`kind-deploy-platform`) → `kind-deploy-stack`
  → `kind-wait` (FR-006).
- `kind-up`, `kind-deploy-stack`, `kind-status`, `kind-port-forward`,
  `kind-wait` all **depend on** `KIND_CLUSTER_NAME` and `KB_NAMESPACE`.
- `kind-up` **depends on** `PROVIDER` and **branches** on its value
  (Decision 6).
- `kind-down` **depends on** `KIND_CLUSTER_NAME` only.

### Validation rules

- `KIND_CLUSTER_NAME` MUST match `^[a-z0-9][a-z0-9-]{0,63}$` (Kind name
  rules); invalid value → exit 64 with diagnostic naming the var.
- `PROVIDER` MUST be one of `{file, openbao}`; any other value → exit 64
  with diagnostic listing the accepted set (Decision 6).
- `KIND_TIMEOUT` MUST parse as a Go duration; invalid value → exit 64.

### State transitions

```text
[absent] --kind-create-->  [created]
[created] --kind-build---> [created] (no cluster-state change; Docker images built)
[created] --kind-load----> [created] (images loaded into nodes)
[created] --kind-deploy-stack--> [deployed]
[deployed] --kind-wait----> [ready]   (success exit 0)
[deployed] --kind-wait----> [failed]  (non-zero exit; cluster left intact for inspection)
[ready]   --kind-down----> [absent]
[failed]  --kind-down----> [absent]
[absent]  --kind-down----> [absent]   (idempotent no-op; FR-008)
```

The full contract for each target (regex of expected stdout, exact
failure-exit list) lives in
[`contracts/make-target-contract.md`](./contracts/make-target-contract.md).

---

## Entity 2 — Kustomize Manifest Set

**Identity**: directory path under `deploy/kustomize/`.
**Lifetime**: durable (committed to the repo).
**Owner**: deploy-PR reviewer (CTO + Reviewer + Quality + CISO).

### Subordinate entities

#### 2a. `deploy/kustomize/<service>/base/`

The uniform per-service shape. After this feature, this shape applies to
all four services: `client-auditor`, `client-admin`, `session-manager`,
`secret-broker`.

Required base resources (Kustomization `resources:` list):

```text
deployment.yaml          # MUST set image: <service>:latest (FR-020)
service.yaml             # MUST exist for every service
configmap.yaml           # MUST exist for every service
networkpolicy.yaml       # MUST exist; ingress rule MUST match a label on a peer pod template
pvc.yaml                 # OPTIONAL — only services with persistent state (auditor, broker)
```

Required Kustomization fields:

```yaml
apiVersion: kustomize.config.k8s.io/v1beta1
kind: Kustomization
namespace: agentkeeper        # FR-024 — pinned in EVERY base
resources:
  - <every file the deployment mounts>   # FR-023 — broker base MUST include pvc-audit, pvc-secrets, secret-encryption-key
```

Required pod-template label matrix (FR-026):

| Service | `app` | `role: broker-client` | `agentkeeper.io/role: internal-service` |
|---------|-------|----------------------|------------------------------------------|
| `client-auditor` | `client-auditor` | — | — (auditor IS the ingress target) |
| `client-admin`   | `client-admin`   | YES | YES |
| `session-manager`| `session-manager`| YES | YES |
| `secret-broker`  | `secret-broker`  | YES | YES |

`role: broker-client` allows the labeled pod to talk to the secret-broker
(`secret-broker` itself carries it because in-cluster MCP / health
checks may originate from the broker pod itself if a future feature
adds them; the label has no transport-layer cost).
`agentkeeper.io/role: internal-service` allows the labeled pod to
emit audit events to the central auditor (FR-064 NetworkPolicy
ingress).

Required `secret-broker` Deployment probe:

```yaml
livenessProbe:
  httpGet:
    path: /healthz       # unchanged
readinessProbe:
  httpGet:
    path: /readyz        # FR-025 — switched from /healthz
```

#### 2b. `deploy/kustomize/postgres/base/` (NEW — DEV-only, FR-040)

```text
kustomization.yaml         # namespace: agentkeeper; commonLabels: agentkeeper.io/dev-only: "true"
statefulset.yaml           # postgres:18-alpine, replicas: 1, volumeClaimTemplates: [data PVC]
service.yaml               # ClusterIP svc on :5432
initdb-configmap.yaml      # mounts at /docker-entrypoint-initdb.d/01-create-admin-db.sh
secret-credentials.yaml    # postgres-credentials Secret (root password + per-service URLs)
```

#### 2c. `deploy/kustomize/dev/db-secrets/base/` (NEW — DEV-only, FR-041)

```text
kustomization.yaml         # commonLabels: agentkeeper.io/dev-only: "true"
client-admin-db.yaml       # Secret: client-admin-db (key: url → postgres://…/agentkeeper_admin)
session-manager-db.yaml    # Secret: session-manager-db (key: url → postgres://…/agentkeeper_session)
```

#### 2d. `deploy/kustomize/dev/kind/` (NEW — Kind aggregation overlay)

```yaml
apiVersion: kustomize.config.k8s.io/v1beta1
kind: Kustomization
namespace: agentkeeper
resources:
  - ../../postgres/base
  - ../../client-auditor/base
  - ../../client-admin/base
  - ../../session-manager/base
  - ../../secret-broker/base
  - ../db-secrets/base
generatorOptions:
  disableNameSuffixHash: true
configMapGenerator:
  - name: client-admin-config            # injects auditor.base_url into per-service ConfigMap (FR-060)
    behavior: merge
    files:
      - config.yaml=configs/client-admin-config.yaml
  - name: session-manager-config
    behavior: merge
    files:
      - config.yaml=configs/session-manager-config.yaml
  - name: secret-broker-config
    behavior: merge
    files:
      - config.yaml=configs/secret-broker-config.yaml
```

#### 2e. `deploy/kustomize/secret-broker/overlays/openbao/overlay-rendered.golden.yaml`

REGENERATED in the same commit as the FR-022 / FR-024 / FR-026
changes (FR-027). After regeneration the
`overlays/openbao/kustomization.yaml` `resources:` first entry MUST be
updated from `../../base` to `../base` if the base directory moved
relative to the overlay (the overlay already lives under
`secret-broker/overlays/openbao/`, so `../../base` already resolves to
`secret-broker/base/` — confirmed by reading the existing
`kustomization.yaml`; **no path change is needed for this overlay**;
only the rendered golden updates because of the namespace pin and the
label additions).

### Validation rules

- Every `Deployment.spec.template.metadata.labels` entry referenced by
  any `NetworkPolicy.spec.ingress[].from[].podSelector.matchLabels` in
  the same Kustomization MUST be present on the targeted Deployment
  template (a Kustomize-time invariant; tested by
  `tests/system/kind/us5_manifest_regression_matrix_test.go`).
- Every `Deployment.spec.template.spec.volumes[].persistentVolumeClaim.
  claimName` MUST refer to a PVC declared in the same Kustomization
  `resources:` list (the broker-base manifest gap that this feature
  fixes; FR-023).
- Every `Deployment.spec.template.spec.containers[].image` MUST match
  the tag produced by `make kind-build` for the service (FR-020 +
  FR-004; tested by US-5 regression matrix).

---

## Entity 3 — Audit Pipeline Composition

**Identity**: per-service constructor in `cmd/<service>/main.go` →
`audit.NewMultiAuditor(...)`.
**Lifetime**: per process; constructed once at startup, `Close`d at
shutdown.
**Owner**: `pkg/audit` (infrastructure layer).

### Fields

```go
// pkg/audit/multi.go
type MultiAuditor struct {
    sinks   []Auditor    // ordered; index 0 is the durable file sink
    logger  *zap.Logger
    failures metric.Int64Counter // audit_multi_sink_failures_total{sink_index, error_kind}
}
```

```go
// pkg/audit/http_sink.go
type HTTPSink struct {
    baseURL string             // e.g., http://client-auditor.agentkeeper.svc.cluster.local:8088
    client  *http.Client       // dedicated, with timeout + connection pool
    logger  *zap.Logger
    tracer  trace.Tracer
    // metrics
    emitTotal     metric.Int64Counter   // audit_http_emit_total{status=success|retry|failure|rejected}
    emitDuration  metric.Float64Histogram
    // retry policy (immutable after construction)
    maxAttempts   int                   // default 4 (1 initial + 3 retries)
    backoffs      []time.Duration       // [100ms, 500ms, 2s] with ±20% jitter applied at runtime
    httpTimeout   time.Duration         // default 5s per attempt
}
```

### Relationships

```text
cmd/client-admin/main.go ─┐
cmd/session-manager/main.go ─┼──> pkg/audit.NewMultiAuditor(file, http) ──> Auditor
cmd/secret-broker/main.go ──┘                  │             │
                                               │             └─> http_sink.go ──HTTP──> client-auditor:/v1/events
                                               └─> writer.go (FileWriter, unchanged)
```

When `auditor.base_url` is unset:

```text
cmd/<service>/main.go ──> pkg/audit.NewFileAuditor(...)  ──> Auditor   (existing behaviour, unchanged)
```

The branching lives **once** in each service's `main.go` constructor
helper:

```go
func newAuditor(cfg AppConfig, logger *zap.Logger) (audit.Auditor, error) {
    file, err := audit.NewFileAuditor(cfg.Audit.Config, logger)
    if err != nil {
        return nil, fmt.Errorf("file auditor: %w", err)
    }
    if cfg.Auditor.BaseURL == "" {
        return file, nil
    }
    http, err := audit.NewHTTPAuditor(audit.HTTPConfig{
        BaseURL:      cfg.Auditor.BaseURL,
        Timeout:      cfg.Auditor.Timeout,    // default 5s
        MaxAttempts:  cfg.Auditor.MaxAttempts, // default 4
    }, logger)
    if err != nil {
        _ = file.Close(context.Background())
        return nil, fmt.Errorf("http auditor: %w", err)
    }
    return audit.NewMultiAuditor(logger, file, http), nil
}
```

### Validation rules

- `MultiAuditor` MUST be constructed with **at least 1** sink; passing
  zero sinks → `ErrInvalidConfig`.
- Sink ordering MUST be `[file, http, ...]` (file first); the
  `MultiAuditor` constructor signature is variadic but tests assert
  `_, ok := sinks[0].(*FileWriter); require.True(t, ok)`.
- `HTTPSink.baseURL` MUST parse as a valid `*url.URL` with a non-empty
  Scheme and Host; otherwise `ErrInvalidConfig`.
- `HTTPSink.maxAttempts` MUST be ≥ 1 and ≤ 10; outside that range →
  `ErrInvalidConfig`.

### State transitions

`HTTPSink` is stateless across calls (no per-call mutable state besides
metrics and tracer attributes). `MultiAuditor` is stateless across
calls beyond delegation to its sinks. The state-machine of interest is
the **per-Write retry loop** inside `HTTPSink.Write`:

```text
[start]
   │
   ▼
[attempt n]  ── 2xx ──>  [success]      (counter status=success; return nil)
   │
   ├── 4xx ──>  [terminal_reject]       (counter status=rejected; WARN log; return Err4xxRejected)
   │
   ├── 5xx, network err, timeout ──>
   │       │
   │       ├── n < maxAttempts ──> [sleep backoffs[n]±jitter] ──> [attempt n+1]
   │       │                                                              │
   │       │                                                              │ (counter status=retry, attribute attempt=n)
   │       │                                                              ▼
   │       │
   │       └── n == maxAttempts ──> [exhausted]   (counter status=failure; ERROR log; return ErrEmissionFailed)
```

`exhausted` returns a non-nil error from `HTTPSink.Write` but the
parent `MultiAuditor.Write` **swallows** it (per Decision 5) — counts a
`audit_multi_sink_failures_total{sink_index, error_kind}` metric and
logs a `WARN` line with the event ID.

### Observability surface

- `audit_http_emit_total{status=success|retry|failure|rejected}` —
  Counter (FR-062).
- `audit_http_emit_duration_seconds` — Histogram of total time per
  Write call (including retries).
- `audit_multi_sink_failures_total{sink_index, error_kind}` — Counter
  (per `contracts/audit-http-sink.md` §6).
- Span name `audit.HTTPSink.Write` with attributes
  `auditor.base_url`, `event.id`, `attempts`, `status`.
- `zap` log keys: `audit.http.emit`, `audit.http.retry`,
  `audit.http.failed`, `audit.http.rejected`. All include
  `event_id`, `endpoint`, `attempt`.

The full contract (HTTP method, body schema, exact metric names + labels,
exact log keys) lives in
[`contracts/audit-http-sink.md`](./contracts/audit-http-sink.md).

---

## Cross-Entity Invariants

1. **Every NetworkPolicy ingress label MUST be carried by at least one
   in-namespace pod template.** (Entity 2 invariant, gated by US-5
   regression test.)
2. **Every Deployment image MUST match the tag produced by
   `make kind-build`.** (Entity 1 + Entity 2 cross-invariant, gated by
   US-5 regression test.)
3. **The audit `MultiAuditor` MUST place the file sink at index 0.**
   (Entity 3 invariant, asserted by `pkg/audit/multi_test.go`.)
4. **Setting `auditor.base_url=""` MUST preserve the existing
   file-sink-only behaviour.** (Entity 3 invariant, asserted by
   `cmd/<service>/config_test.go` and a Testcontainers test in the
   existing system suite — NOT in `tests/system/kind/`.)
5. **The OpenBao overlay golden file MUST re-pass `make
   kustomize-check` after the rename + namespace pin + label
   additions.** (Entity 2 invariant, gated by `make kustomize-check`
   in the standard CI gate.)
