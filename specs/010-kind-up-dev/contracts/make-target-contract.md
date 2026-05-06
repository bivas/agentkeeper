# Contract — Make-Target API (`make kind-*`)

**Feature**: `010-kind-up-dev` · **Source of truth**: this file
**Audience**: contributors, system tests, deploy-PR reviewers

The twelve targets enumerated in FR-002 are the contributor-facing API
of this feature. The contract is the unit of stability — internal
scripts under `kind/*.sh` MAY be reorganised in future as long as
each target preserves its inputs / outputs / exit codes / idempotency
properties. Tests in `tests/system/kind/` assert the contract; they
do NOT assert script internals.

## Global preconditions

- `docker` (Engine ≥ 20.10) on `$PATH` and the Docker daemon
  reachable.
- `kind` (≥ v0.20) on `$PATH`.
- `kubectl` (≥ v1.29) on `$PATH`.
- `bash` (≥ 4) and `make` on `$PATH`.

If any precondition is not met, the failing target MUST exit non-zero
with a one-line diagnostic naming the missing tool. Implementation
suggestion: a single shared `kind/preflight.sh` sourced by every
target.

## Global variables (FR-003)

| Variable | Default | Override surface | Notes |
|----------|---------|------------------|-------|
| `KIND_CLUSTER_NAME` | `agentkeeper` | env / `make VAR=...` | MUST match `^[a-z0-9][a-z0-9-]{0,63}$`. |
| `KIND_CLUSTER_CONFIG` | `kind/cluster.yaml` | env / `make VAR=...` | Path to the Kind cluster spec used by `kind-create`. |
| `KB_NAMESPACE` | `agentkeeper` | env / `make VAR=...` | Target namespace for every `kubectl -n` call in the helpers. |
| `PROVIDER` | `file` | env / `make VAR=...` | One of `{file, openbao}` — see Decision 6 in `research.md`. |
| `KIND_TIMEOUT` | `5m` | env / `make VAR=...` | Per-Deployment readiness timeout used by `kind-wait`. |
| `KIND_PORT_BROKER` | `8080` | env / `make VAR=...` | Host port mapped by `kind-port-forward` to the broker `:8080`. |
| `KIND_PORT_ADMIN` | `8081` | env / `make VAR=...` | Host port → admin `:8081`. |
| `KIND_PORT_SESSION` | `8082` | env / `make VAR=...` | Host port → session `:8082`. |
| `KIND_PORT_AUDITOR` | `8088` | env / `make VAR=...` | Host port → auditor `:8088`. |

Invalid value for any variable MUST surface with a diagnostic that
names the offending variable AND its accepted shape. The exit code
is per-mode and matches the shipped `kind/scripts/lib.sh`
`assert_provider()` semantics:

- **`PROVIDER=openbao`** (the FR-080 follow-up gate): exit `1` with
  the AGE-7 / FR-082 follow-up diagnostic. FR-080 only requires
  "clear diagnostic" — the exit code is unrestricted, and `1` is the
  script-default failure code that `assert_provider()` ships.
- **`PROVIDER=<other invalid>`** (typo / unsupported): exit `64`
  (`EX_USAGE`) with the accepted set diagnostic.
- **All other variables (`KIND_CLUSTER_NAME`, `KB_NAMESPACE`, …)**:
  exit `64` (`EX_USAGE`) with the accepted shape diagnostic.

(Cycle 1 / Finding 12 / CR-L5 — contract-text alignment to shipped
code.)

---

## Target — `kind-create` (FR-001)

| Field | Value |
|-------|-------|
| Inputs (env) | `KIND_CLUSTER_NAME`, `KIND_CLUSTER_CONFIG` |
| Inputs (files) | `$KIND_CLUSTER_CONFIG` |
| Preconditions | Global + `KIND_CLUSTER_CONFIG` exists. |
| Effect | Creates a single-node Kind cluster named `$KIND_CLUSTER_NAME`. If a cluster with that name already exists, no-op. |
| Success exit | `0` |
| Failure exits | `64` (invalid `KIND_CLUSTER_NAME`); `1` (Kind create failed); `127` (`kind` missing). |
| Idempotency | YES (Decision 8). |
| Required progress lines | `kind-create: cluster '<name>' already exists, skipping` (idempotent) OR `kind-create: creating cluster '<name>' from <config>` then `kind-create: cluster '<name>' Ready`. |

---

## Target — `kind-build` (FR-004)

| Field | Value |
|-------|-------|
| Inputs (env) | none |
| Inputs (files) | `Dockerfile`, `cmd/`, `pkg/`, `internal/`, `go.mod`, `go.sum` |
| Preconditions | Global. Calls `make docker-build` under the hood. |
| Effect | Builds the four service images: `client-auditor:latest`, `client-admin:latest`, `session-manager:latest`, `secret-broker:latest`. |
| Success exit | `0` |
| Failure exits | `1` (any docker build failed). |
| Idempotency | YES (docker layer cache). |
| Required progress lines | `kind-build: building <service>:latest` × 4. |

**Tag pinning invariant**: the four image tags MUST exactly match the
`image:` reference in each service's base Deployment (FR-020 / FR-004
cross-invariant; tested by US-5 regression matrix).

---

## Target — `kind-load` (FR-005)

| Field | Value |
|-------|-------|
| Inputs (env) | `KIND_CLUSTER_NAME` |
| Inputs (files) | none (consumes images built by `kind-build`) |
| Preconditions | Global + cluster exists + four images present in the host docker daemon. |
| Effect | Loads the four service images into every node of the Kind cluster via `kind load docker-image --name $KIND_CLUSTER_NAME ...`. |
| Success exit | `0` |
| Failure exits | `1` (`kind load` failed); `2` (an expected image is missing — diagnostic names the missing tag). |
| Idempotency | YES (re-load is a no-op semantically). |
| Required progress lines | `kind-load: loading <service>:latest into <cluster>` × 4. |

---

## Target — `kind-load-infra` (FR-002)

| Field | Value |
|-------|-------|
| Inputs (env) | `PROVIDER` |
| Effect | Reserved for the OpenBao path. For `PROVIDER=file` (this feature's scope), this target is a documented no-op that exits 0 with the line `kind-load-infra: skipped (PROVIDER=file)`. For `PROVIDER=openbao` it follows the FR-080 PROVIDER error path (Decision 6). |
| Idempotency | YES. |

---

## Target — `kind-deploy-platform` (FR-002)

| Field | Value |
|-------|-------|
| Inputs (env) | `PROVIDER` |
| Effect | Reserved for the OpenBao path (cert-manager, Stakater Reloader). For `PROVIDER=file`: documented no-op, exits 0 with `kind-deploy-platform: skipped (PROVIDER=file)`. For `PROVIDER=openbao`: FR-080 error path. |
| Idempotency | YES. |

---

## Target — `kind-deploy-stack` (FR-002)

| Field | Value |
|-------|-------|
| Inputs (env) | `KB_NAMESPACE`, `PROVIDER` |
| Inputs (files) | `deploy/kustomize/dev/kind/` |
| Preconditions | Global + cluster exists + `KB_NAMESPACE` present (helper auto-creates if missing per FR-024 fallback). |
| Effect | Applies the Kind aggregation overlay: `kubectl apply -k deploy/kustomize/dev/kind/`. |
| Success exit | `0` |
| Failure exits | `1` (`kubectl apply` failed; diagnostic preserves the `kubectl` error verbatim). |
| Idempotency | YES (`kubectl apply -k`). |
| Required progress lines | `kind-deploy-stack: applying deploy/kustomize/dev/kind/`. |

---

## Target — `kind-up-kustomize` (FR-002)

| Field | Value |
|-------|-------|
| Effect | Apply-only convenience target — same effect as `kind-deploy-stack` but does NOT trigger `kind-create` / `kind-build` / `kind-load`. Used by deploy-PR reviewers iterating on Kustomize changes against an existing cluster. |
| Idempotency | YES. |

---

## Target — `kind-wait` (FR-007)

| Field | Value |
|-------|-------|
| Inputs (env) | `KB_NAMESPACE`, `KIND_TIMEOUT` |
| Effect | Blocks until ordered readiness is met: `postgres` (StatefulSet) → `client-admin` → `session-manager` → `secret-broker` → `client-auditor`. Per-step it `kubectl wait --for=condition=Ready --timeout=$KIND_TIMEOUT pod -l app=<svc>` (StatefulSet for postgres, Deployments for the rest). |
| Success exit | `0` |
| Failure exits | `1` (a Deployment failed to become Ready within `KIND_TIMEOUT` — diagnostic names the failing pod, the root cause class, and a suggested-next-command — see "Diagnostic Format" below); `2` (a referenced resource is missing — diagnostic names the missing kind/name). |
| Idempotency | YES (pure-read on the cluster). |
| Standalone-runnable | YES (FR-007). |
| Required progress lines | One per milestone: `kind-wait: waiting for postgres` … `kind-wait: postgres Ready (PT3.2S)` × 5. The PT-prefixed duration is human-readable per ISO-8601-like form. |

### Diagnostic Format (shared by `kind-wait`, US-3, US-5)

When `kind-wait` fails it MUST emit a 3-line diagnostic block to stderr:

```text
kind-wait: <kind>/<name> failed readiness in namespace <namespace>
           reason: <root-cause-class>
           next:   <suggested kubectl command>
```

Root-cause classes:

| Class | Triggered by | Example `next:` |
|-------|--------------|-----------------|
| `image-pull-backoff` | pod status `Waiting` reason `ImagePullBackOff` or `ErrImagePull` | `kubectl --context kind-<cluster> -n <ns> describe pod <pod>` |
| `pending-pvc` | pod status `Pending` with PVC volume not bound | `kubectl --context kind-<cluster> -n <ns> get pvc` |
| `missing-secret` | pod status `Pending` with `MountVolume.SetUp failed for ... no such Secret` | `kubectl --context kind-<cluster> -n <ns> get secret <secretname>` |
| `crashloop` | pod status `Waiting` reason `CrashLoopBackOff` | `kubectl --context kind-<cluster> -n <ns> logs <pod> --previous` |
| `image-name-mismatch` | image tag does not match `make kind-build` output (FR-005 / FR-020 cross-invariant) | `make kind-build && make kind-load` |
| `networkpolicy-drop` | pod Ready but no Endpoints, or peer pods cannot reach (heuristic — NetworkPolicy reconciliation failure per Q1=A) | `kubectl --context kind-<cluster> -n <ns> get netpol -o yaml` |
| `unknown` | none of the above | `kubectl --context kind-<cluster> -n <ns> describe pod <pod>` |

Tests in `tests/system/kind/us3_kind_wait_recovery_test.go` and
`us5_manifest_regression_matrix_test.go` MUST regex-match the
diagnostic block and the named root-cause class for each fixture.

---

## Target — `kind-up` (FR-006)

| Field | Value |
|-------|-------|
| Inputs (env) | `KIND_CLUSTER_NAME`, `KB_NAMESPACE`, `PROVIDER`, `KIND_TIMEOUT` |
| Effect | Orchestrates `kind-create` → `kind-build` → `kind-load` → `kind-load-infra` → `kind-deploy-platform` → `kind-deploy-stack` → `kind-wait`. Failure at any step aborts the orchestration with the failing step's exit code. |
| Success exit | `0` |
| Failure exits | Pass-through from the failing step. |
| Idempotency | YES (composes idempotent targets sequentially). |
| Required progress lines | One header line per delegated target: `kind-up: ▶ kind-create` … `kind-up: ✓ kind-create` (or `✗`). |

The orchestration MUST short-circuit on `PROVIDER=openbao` per Decision
6 — exit 1 with the documented diagnostic before any cluster mutation
(matches `assert_provider()` in `kind/scripts/lib.sh`; see Global
variables block above for the FR-080 exit-code rationale).

---

## Target — `kind-down` (FR-008)

| Field | Value |
|-------|-------|
| Inputs (env) | `KIND_CLUSTER_NAME` |
| Effect | `kind delete cluster --name $KIND_CLUSTER_NAME`. If no cluster of that name exists, no-op. |
| Success exit | `0` (always when invocation completes — both "deleted" and "no-op" are success). |
| Failure exits | `1` (Kind delete failed for a reason other than "cluster not found"; e.g., docker daemon unreachable). |
| Idempotency | YES (FR-008). |
| Required progress lines | `kind-down: deleting cluster '<name>'` (mutating) OR `kind-down: cluster '<name>' absent, no-op` (idempotent). |

---

## Target — `kind-status` (FR-009)

| Field | Value |
|-------|-------|
| Inputs (env) | `KB_NAMESPACE`, `KIND_CLUSTER_NAME` |
| Effect | Emits a single-screen table covering Deployments (Name, Ready, Available), PVCs (Name, Status, Volume), and Services (Name, Type, ClusterIP, Endpoints) in `$KB_NAMESPACE`. |
| Success exit | `0` only when every Deployment is `Available`, every PVC `Bound`, and every Service has ≥ 1 Endpoint. |
| Failure exits | `1` (one or more rows fails the gate; the failing rows are highlighted in the output). |
| Idempotency | YES (pure-read). |

---

## Target — `kind-port-forward` (FR-010)

| Field | Value |
|-------|-------|
| Inputs (env) | `KB_NAMESPACE`, `KIND_PORT_BROKER`, `KIND_PORT_ADMIN`, `KIND_PORT_SESSION`, `KIND_PORT_AUDITOR` |
| Effect | Foreground process that runs four `kubectl port-forward` sub-processes in parallel. SIGINT (`Ctrl+C`) MUST cleanly terminate all four. |
| Success exit | `0` (only on clean SIGINT shutdown). |
| Failure exits | `1` (any port-forward failed — diagnostic names the failed `service:port` pair). |
| Idempotency | NO (long-running). |
| Required progress lines | One per forward: `kind-port-forward: secret-broker :$KIND_PORT_BROKER → <ns>/secret-broker:8080`. |

---

## Cross-target invariants

1. **Every target MUST emit at least one progress line** — `make` recipes
   that produce no stdout are forbidden by FR-007's "no silent block"
   rule (US-3 acceptance scenario 1).
2. **Every non-zero exit MUST be paired with a diagnostic on stderr**
   that names the failing artefact (pod, secret, image, file, port,
   variable). This is gated by `tests/system/kind/us3_kind_wait_recovery_test.go`
   and `us5_manifest_regression_matrix_test.go`.
3. **Diagnostics MUST be machine-parseable** — the
   `<kind>/<name> failed reason: <class> next: <command>` shape is
   regex-asserted by tests; deviating from the shape is a contract
   break.

---

## Test mapping

| Target | Primary test file | Asserts |
|--------|-------------------|---------|
| `kind-create` | `us1_kind_up_smoke_test.go` | Exit 0; cluster present in `kind get clusters`; idempotent re-run. |
| `kind-build` | `us1_kind_up_smoke_test.go` | Four images present in `docker images`. |
| `kind-load` | `us1_kind_up_smoke_test.go` | Four images present in node containerd (`docker exec <node> ctr -n k8s.io images list`). |
| `kind-deploy-stack` | `us1_kind_up_smoke_test.go` | Five workloads created in `agentkeeper` namespace. |
| `kind-wait` | `us1_kind_up_smoke_test.go`, `us3_kind_wait_recovery_test.go` | Ordered milestones; per-class diagnostic on failure. |
| `kind-up` | `us1_kind_up_smoke_test.go` | Composite exit 0; `/healthz` × 4 returns 2xx via port-forward; PROVIDER=openbao early-exit (Decision 6). |
| `kind-down` | `us4_kind_down_idempotent_test.go` | Cluster absent after run; second run exits 0. |
| `kind-status` | `us3_kind_wait_recovery_test.go` | Healthy cluster table covers all 5 workloads + PVCs + Services. |
| `kind-port-forward` | `us1_kind_up_smoke_test.go` (helpers) | Four ports respond to `/healthz` 2xx within 1 s of start (SC-002). |
| `kind-up` (manifest regression) | `us5_manifest_regression_matrix_test.go` | The six documented FR-B / FR-C gap categories each fail loudly with the expected root-cause class. |
