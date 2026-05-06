# Contract — Kustomize Layout & Manifest Correctness

**Feature**: `010-kind-up-dev` · **FRs**: FR-020 … FR-027, FR-040 …
FR-043, FR-064
**Source of truth**: this file
**Audience**: implementers, deploy-PR reviewers, CISO

This contract pins (a) the post-feature `deploy/kustomize/` layout,
(b) the per-base required-resource list, (c) the cross-cutting
pod-template label matrix (FR-026 / Q1 = A), and (d) the Kind-only
aggregation overlay scope (DEV-only).

---

## 1. Top-level directory layout (post-feature)

```text
deploy/kustomize/
├── client-auditor/                         # FR-022 — RENAMED from deploy/kustomize/base/
│   └── base/
│       ├── kustomization.yaml              # + namespace: agentkeeper
│       ├── deployment.yaml                 # image: client-auditor:latest (FR-020)
│       ├── service.yaml
│       ├── pvc.yaml                        # FR-063 — auditor PVC for restart-safe persistence
│       ├── configmap.yaml
│       └── networkpolicy.yaml              # ingress on :8088 from agentkeeper.io/role: internal-service
├── client-admin/
│   └── base/
│       ├── kustomization.yaml              # + namespace: agentkeeper
│       ├── deployment.yaml                 # + pod labels role: broker-client + agentkeeper.io/role: internal-service
│       ├── service.yaml
│       └── configmap.yaml
├── session-manager/
│   └── base/
│       ├── kustomization.yaml              # + namespace: agentkeeper
│       ├── deployment.yaml                 # + pod labels role: broker-client + agentkeeper.io/role: internal-service
│       ├── service.yaml
│       └── configmap.yaml
├── secret-broker/
│   ├── base/
│   │   ├── kustomization.yaml              # + namespace: agentkeeper; + lists pvc-audit, pvc-secrets, secret-encryption-key
│   │   ├── deployment.yaml                 # readiness → /readyz (FR-025); + pod labels (FR-026)
│   │   ├── service.yaml
│   │   ├── configmap.yaml
│   │   ├── networkpolicy.yaml              # ingress on :8080 from role: broker-client
│   │   ├── pvc-audit.yaml                  # NEW — secret-broker-audit PVC (FR-023)
│   │   ├── pvc-secrets.yaml                # NEW — secret-broker-secrets PVC (FR-023)
│   │   └── secret-encryption-key.yaml      # NEW — secret-broker-encryption-key (DEV-only stub) (FR-023)
│   └── overlays/
│       └── openbao/
│           └── overlay-rendered.golden.yaml  # REGENERATED in same change (FR-027)
├── postgres/                               # NEW — DEV-only data plane (FR-040)
│   └── base/
│       ├── kustomization.yaml              # + Kustomize-v5 `labels:` form — agentkeeper.io/dev-only: "true" (metadata-only, no selector propagation)
│       ├── statefulset.yaml                # postgres:18-alpine, replicas: 1
│       ├── service.yaml
│       ├── initdb-configmap.yaml           # mounts /docker-entrypoint-initdb.d/01-create-admin-db.sh
│       └── secret-credentials.yaml         # postgres root + per-service URLs (DEV-only)
└── dev/                                    # NEW — Kind aggregation overlay
    ├── db-secrets/
    │   └── base/
    │       ├── kustomization.yaml          # + Kustomize-v5 `labels:` form — agentkeeper.io/dev-only: "true"
    │       ├── client-admin-db.yaml        # Secret: client-admin-db (FR-041)
    │       └── session-manager-db.yaml     # Secret: session-manager-db (FR-041)
    └── kind/
        ├── kustomization.yaml              # composes 5 bases + db-secrets; configMapGenerator+behavior:merge for per-service ConfigMaps
        └── configs/                        # per-service config.yaml overlays (full re-render with `auditor:` block)
            ├── client-admin-config.yaml
            ├── session-manager-config.yaml
            └── secret-broker-config.yaml
```

---

## 2. Per-base required-resource list

Every service base MUST list ALL files mounted by its Deployment in its
`kustomization.yaml` `resources:` field. This is the FR-023 fix for
`secret-broker` and the per-base invariant going forward.

### 2.1 `client-auditor/base/kustomization.yaml`

```yaml
apiVersion: kustomize.config.k8s.io/v1beta1
kind: Kustomization
namespace: agentkeeper
resources:
  - deployment.yaml
  - networkpolicy.yaml
  - service.yaml
  - pvc.yaml
  - configmap.yaml
```

(Identical resource list to today's `deploy/kustomize/base/`; only the
`namespace` field is added.)

### 2.2 `client-admin/base/kustomization.yaml`

```yaml
apiVersion: kustomize.config.k8s.io/v1beta1
kind: Kustomization
namespace: agentkeeper
resources:
  - deployment.yaml
  - service.yaml
  - configmap.yaml
```

(`networkpolicy.yaml` not added in this feature; admin is reachable from
broker via the broker's egress rule and from human reviewers via
port-forward.)

### 2.3 `session-manager/base/kustomization.yaml`

```yaml
apiVersion: kustomize.config.k8s.io/v1beta1
kind: Kustomization
namespace: agentkeeper
resources:
  - deployment.yaml
  - service.yaml
  - configmap.yaml
```

### 2.4 `secret-broker/base/kustomization.yaml` (FR-023 + FR-024)

```yaml
apiVersion: kustomize.config.k8s.io/v1beta1
kind: Kustomization
namespace: agentkeeper
resources:
  - deployment.yaml
  - service.yaml
  - configmap.yaml
  - networkpolicy.yaml
  - pvc-audit.yaml                  # NEW
  - pvc-secrets.yaml                # NEW
  - secret-encryption-key.yaml      # NEW (DEV-only stub; ConfigMap of /etc/agentkeeper/keys/encryption.key)
```

Cross-invariant: every `claimName` and `secretName` referenced in
`deployment.yaml` (today: `secret-broker-audit`, `secret-broker-secrets`,
`secret-broker-encryption-key`, `secret-broker-caller-identity`) MUST
resolve to a manifest in this base or be supplied by an overlay
applied on top of this base.

`secret-broker-caller-identity` is `optional: true` in the deployment
(see existing `cmd/secret-broker/.../deployment.yaml` line 36) and is
out of scope — left unresolved here, supplied by future overlays.

---

## 3. Cross-cutting pod-template label matrix (FR-026 / Q1 = A)

Every service Deployment MUST carry the labels its NetworkPolicies
require for it to function on a default-deny CNI. The Kind path
exercises the same NetworkPolicy posture as production (FR-064).

| Service | `app` | `role: broker-client` | `agentkeeper.io/role: internal-service` |
|---------|-------|----------------------|------------------------------------------|
| `client-auditor` | `client-auditor` | — (does not call broker) | — (IS the ingress target, not a peer) |
| `client-admin`   | `client-admin`   | YES (peers may call it through broker chain) | YES (emits audit events to auditor) |
| `session-manager`| `session-manager`| YES | YES |
| `secret-broker`  | `secret-broker`  | YES (broker may call broker via in-cluster MCP in future) | YES (emits audit events) |

(Note: this feature does NOT add a NetworkPolicy to `client-admin` or
`session-manager` bases. The broker base already declares its egress
to those services. The labels above are added so that any future
NetworkPolicy that uses them — and the existing broker / auditor
ingress rules — are satisfied.)

### Kustomize patch shape

Implementers SHOULD prefer adding the labels directly into the per-base
`deployment.yaml` `spec.template.metadata.labels` map (simplest; no
patch/overlay needed) over a top-level `labels:` (or the deprecated
`commonLabels`) Kustomize directive with `includeSelectors: true`
(which would also propagate to selectors and break label-selector
backward compatibility).

Example for `client-admin/base/deployment.yaml`:

```yaml
spec:
  template:
    metadata:
      labels:
        app: client-admin
        role: broker-client                       # NEW
        agentkeeper.io/role: internal-service     # NEW
```

---

## 4. Kind-only aggregation overlay (`deploy/kustomize/dev/kind/`)

```yaml
# deploy/kustomize/dev/kind/kustomization.yaml
apiVersion: kustomize.config.k8s.io/v1beta1
kind: Kustomization
namespace: agentkeeper
# `labels` (Kustomize v5) replaces the deprecated `commonLabels`. Each
# entry's `pairs` map is applied to every emitted resource;
# `includeSelectors: false` scopes it to metadata only so existing
# label-selector backward compatibility is preserved.
labels:
  - includeSelectors: false
    pairs:
      agentkeeper.io/dev-only: "true"   # CISO-visible signal — production paths MUST NOT consume this overlay
resources:
  - ../../postgres/base
  - ../../client-auditor/base
  - ../../client-admin/base
  - ../../session-manager/base
  - ../../secret-broker/base
  - ../db-secrets/base
# Modern Kustomize v5 `configMapGenerator` + `behavior: merge` shape
# (preferred per §4 Note option 1). The per-service overlay file
# under configs/ holds the full re-rendered config.yaml with the
# auditor block appended — kustomize merges the new value over the
# base ConfigMap.data.config.yaml key.
generatorOptions:
  disableNameSuffixHash: true
configMapGenerator:
  - name: client-admin-config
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

**Note**: Kustomize's strategic-merge semantics for ConfigMap.data
fully replace the matched key (`config.yaml`) rather than append. If
the per-base ConfigMap.data.config.yaml is the only key, the simplest
correct shape is one of:

1. **Preferred** — `configMapGenerator` in the overlay with
   `behavior: merge` against the per-base ConfigMap (the Kustomize-v5
   modernised shape; the example above ships this form).
2. The modern `patches:` + `target:` selector shape with the full
   `data.config.yaml` re-rendered per service (Kustomize-v5
   canonical form for resource patches; verbose but explicit).
   `patchesStrategicMerge:` is the legacy v4 form and MUST NOT be
   used in new overlays — `patches:` + `target:` is the canonical
   v5 replacement.

The implementer chooses between options 1 and 2; both shapes satisfy
the contract that the final `client-admin-config`,
`session-manager-config`, and `secret-broker-config` ConfigMaps in
the rendered overlay carry the `auditor:` YAML block. The system
test `tests/system/kind/us1_kind_up_smoke_test.go` MUST assert the
post-render ConfigMap shape so the choice is verifiable.

---

## 5. OpenBao overlay golden regeneration (FR-027)

The single artefact
`deploy/kustomize/secret-broker/overlays/openbao/overlay-rendered.golden.yaml`
MUST be regenerated in the **same commit** as the rename
(FR-022) + the namespace pin (FR-024) + the broker pod label
additions (FR-026) + the broker base resource-list expansion
(FR-023) so `make kustomize-check` re-passes.

Regeneration command:

```bash
make kustomize-regenerate
```

(Existing target — see `Makefile` lines 122-125.)

---

## 6. Postgres base shape (FR-040)

### `postgres/base/kustomization.yaml`

```yaml
apiVersion: kustomize.config.k8s.io/v1beta1
kind: Kustomization
namespace: agentkeeper
# `labels` (Kustomize v5) replaces the deprecated `commonLabels` —
# the dev-only signal is metadata-only so production overlays cannot
# accidentally consume this base.
labels:
  - includeSelectors: false
    pairs:
      agentkeeper.io/dev-only: "true"
resources:
  - statefulset.yaml
  - service.yaml
  - initdb-configmap.yaml
  - secret-credentials.yaml
```

### `postgres/base/statefulset.yaml` (key fields)

```yaml
apiVersion: apps/v1
kind: StatefulSet
metadata:
  name: postgres
spec:
  replicas: 1
  serviceName: postgres
  selector:
    matchLabels:
      app: postgres
  template:
    metadata:
      labels:
        app: postgres
    spec:
      containers:
        - name: postgres
          image: postgres:18-alpine          # matches Testcontainers pin (feature 009)
          envFrom:
            - secretRef:
                name: postgres-credentials   # POSTGRES_USER, POSTGRES_PASSWORD, POSTGRES_DB
          ports:
            - containerPort: 5432
              name: postgres
          volumeMounts:
            - name: data
              mountPath: /var/lib/postgresql/data
            - name: initdb
              mountPath: /docker-entrypoint-initdb.d
              readOnly: true
      volumes:
        - name: initdb
          configMap:
            name: postgres-initdb
  volumeClaimTemplates:
    - metadata:
        name: data
      spec:
        accessModes: [ReadWriteOnce]
        resources:
          requests:
            storage: 1Gi
        # NO storageClassName — uses cluster default (Kind 'standard')
```

### `postgres/base/initdb-configmap.yaml`

```yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: postgres-initdb
data:
  01-create-admin-db.sh: |
    #!/usr/bin/env bash
    # Mirrors deploy/postgres-init/01-create-admin-db.sh — single source
    # of truth for "what databases exist on first boot of the Kind
    # postgres pod".
    set -euo pipefail
    psql -v ON_ERROR_STOP=1 \
        --username "${POSTGRES_USER}" \
        --dbname "${POSTGRES_DB}" <<-EOSQL
        CREATE DATABASE agentkeeper_admin OWNER ${POSTGRES_USER};
    EOSQL
```

(`POSTGRES_DB=agentkeeper_session` per the postgres image's
`POSTGRES_DB` env-var contract → first DB; the script above creates
the second DB.)

### `postgres/base/secret-credentials.yaml`

```yaml
apiVersion: v1
kind: Secret
metadata:
  name: postgres-credentials
  labels:
    agentkeeper.io/dev-only: "true"
type: Opaque
stringData:
  POSTGRES_USER: agentkeeper
  POSTGRES_PASSWORD: agentkeeper-dev-only        # fixed dev value — DEV-only Secret
  POSTGRES_DB: agentkeeper_session
```

---

## 7. DEV-only DB-credential Secrets (FR-041)

```yaml
# deploy/kustomize/dev/db-secrets/base/client-admin-db.yaml
apiVersion: v1
kind: Secret
metadata:
  name: client-admin-db
  labels:
    agentkeeper.io/dev-only: "true"
type: Opaque
stringData:
  url: postgres://agentkeeper:agentkeeper-dev-only@postgres.agentkeeper.svc.cluster.local:5432/agentkeeper_admin?sslmode=disable
```

```yaml
# deploy/kustomize/dev/db-secrets/base/session-manager-db.yaml
apiVersion: v1
kind: Secret
metadata:
  name: session-manager-db
  labels:
    agentkeeper.io/dev-only: "true"
type: Opaque
stringData:
  url: postgres://agentkeeper:agentkeeper-dev-only@postgres.agentkeeper.svc.cluster.local:5432/agentkeeper_session?sslmode=disable
```

The `url` key matches the existing `client-admin/base/deployment.yaml`
and `session-manager/base/deployment.yaml` envFrom selector
(`secretKeyRef.key: url`) — no service-side change required.

---

## 8. Production-vs-DEV separation invariant

The `agentkeeper.io/dev-only: "true"` label on:

- `postgres-credentials` Secret
- `postgres-initdb` ConfigMap
- `client-admin-db` Secret
- `session-manager-db` Secret
- `postgres` StatefulSet + Service
- the `dev/kind/` aggregation overlay (via the Kustomize-v5 `labels:` form)

is the static invariant that production deployments MUST NOT consume
these resources. A future operator (FR-081 / AGE-10) will add a
deploy-time admission policy enforcing "no `dev-only=true` in prod
namespaces"; in this feature the label is the static signal that
contributors and CISO can grep for.

`docs/kind.md` MUST call out this invariant in the resource budget
section.

---

## 9. Validation gates

| Gate | What it asserts | Where |
|------|-----------------|-------|
| `make kustomize-check` | OpenBao overlay golden re-passes after rename + namespace pin + labels | existing CI gate, regenerated in same commit (FR-027) |
| `tests/system/kind/us1_kind_up_smoke_test.go` | Final `dev/kind/` overlay applies cleanly; auditor.base_url ConfigMap patches landed | new test |
| `tests/system/kind/us5_manifest_regression_matrix_test.go` | Six manifest gap categories each fail loudly with named root cause | new test |
| Manual deploy-PR review | All four service deployments use the per-service `<service>:latest` tag (FR-020) and carry the FR-026 labels | reviewer eyeball, gated by Code Reviewer + Quality Reviewer |
