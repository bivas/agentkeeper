# Phase 0 Research — One-Command Kind Bring-Up (`make kind-up`)

> Phase 0 output of `/speckit-plan` for `specs/010-kind-up-dev`. This
> document records the design decisions resolved during planning so that
> the Track A (Product Owner) and Track B (Codex LLD Reviewer) reviewers
> can verify each decision against the spec and the constitution.

The spec arrived with **zero `[NEEDS CLARIFICATION]` markers** —
all three open clarifications were resolved by the board on
2026-05-05 (interaction `b6e80d98-1093-49e1-824b-b784b9483782`) and
encoded as firm decisions in the spec (Q1=A NetworkPolicy
reconciliation, Q2=A audit pipeline wiring — board OVERRIDE of PRD
default C, Q3=B OpenBao path scope deferred). This research document
therefore concentrates on the *design* choices the LLD owns, not on
unresolved requirement ambiguity.

Each row below follows the canonical Spec-Kit research format:
**Decision** · **Rationale** · **Alternatives considered**.

---

## R1 — Make/Kind contract decomposition (FR-002 / FR-A)

**Decision**: Twelve Make targets (the contributor-facing API per
FR-002) implemented as thin recipes in the existing `Makefile` that
delegate to single-responsibility Bash helpers under a new top-level
`kind/scripts/` directory. The `kind-up` orchestrator calls the others
in the FR-006 sequence; `kind-load-infra` and `kind-deploy-platform`
are no-ops on the in-scope `PROVIDER=file` path (reserved for the
FR-082 follow-up).

**Rationale**: Bash + `make` is the simplest tool that satisfies FR-A
(Constitution Principle II — simplicity). Decomposing the orchestrator
into per-step Bash scripts gives `kind-wait` the standalone-runnable
shape FR-007 demands and keeps each script independently testable from
the reviewer's terminal. The 12-target `.PHONY` line in the `Makefile`
maps 1:1 to FR-002 so reviewers can verify FR-002 by reading a single
line.

**Alternatives considered**:

- **Single monolithic `kind-up` recipe** — rejected because it
  violates FR-007 (standalone wait) and FR-002 (idempotent
  composability).
- **Go-binary orchestrator (`cmd/agentkeeperctl/`)** — rejected
  because it duplicates `kubectl` + `kind` + `kustomize` for no
  feature benefit and creates a new release surface; FR-081 already
  tracks the longer-term operator follow-up.
- **Tilt or Skaffold** — rejected because they introduce a new
  external tool dependency for contributors and conflict with the
  spec's "Make is the contributor-facing API" framing.

---

## R2 — `kind-load` strategy (FR-005 / FR-021)

**Decision**: `make kind-load` invokes `kind load docker-image
<tag>` four times (one per service image) against the cluster name
from `KIND_CLUSTER_NAME`. Every Deployment carries
`imagePullPolicy: IfNotPresent` (FR-021) so kubelet uses the loaded
image instead of attempting a registry pull.

**Rationale**: `kind load docker-image` is the canonical Kind
mechanism for moving locally-built images into the cluster's
containerd. It's the single Kind-supported path documented in the
upstream Kind manual and avoids forcing contributors to stand up a
local registry container.

**Alternatives considered**:

- **Local registry sidecar + `imagePullPolicy: Always`** — rejected,
  adds infrastructure for no dev benefit on a single-node cluster.
- **Bind-mount images via `kind` extra-mounts** — rejected, requires
  cluster-spec gymnastics and is not idiomatic.

---

## R3 — Audit HTTP sink design (FR-061 / FR-202 / Q2=A)

> **Source of truth.** The HTTP shape, retry policy, public Go API,
> fan-out semantics, observability surface, and unit-test contract are
> pinned in `contracts/audit-http-sink.md` (§§1–8). This research note
> summarises the design choices the contract encodes.

**Decision**: Two new files under `pkg/audit`:

1. **`http_sink.go`** — `HTTPSink struct` implementing
   `audit.Auditor`. Public constructor (per contract §3):
   `NewHTTPAuditor(cfg HTTPConfig, logger *zap.Logger) (Auditor, error)`.
   `HTTPConfig` carries `BaseURL`, `Timeout` (per-attempt; default
   `5s`), `MaxAttempts` (default `4`), `Backoffs []time.Duration`
   (default `[100ms, 500ms, 2s]`; `len(Backoffs) == MaxAttempts-1`),
   and an optional `HTTPClient *http.Client` override for tests.
   `Write(ctx, event)` runs the existing `audit.Validate` +
   `audit.Sanitize`, sends the body byte-identical to `audit.Event`
   JSON serialisation (ID empty, Timestamp zero — auditor populates
   them server-side per contract §1), POSTs to `{BaseURL}/v1/events`,
   retries on the contract §1 retry-eligible status set with `±20%`
   symmetric jitter applied at sleep time, and returns the sentinel
   errors `ErrAuditorRejected` (4xx terminal) or `ErrEmissionFailed`
   (bounded retries exhausted). The metric on exhaustion is
   `audit_http_emit_total{status="failure"}` (contract §6).
2. **`multi.go`** — `MultiAuditor struct`. Public constructor (per
   contract §3): `NewMultiAuditor(logger *zap.Logger, sinks ...Auditor) (Auditor, error)`.
   The first sink (index 0) MUST be the durable sink (typically
   `FileWriter`); errors from sinks at index ≥ 1 are logged + counted
   via `audit_multi_sink_failures_total{sink_index, error_kind}` but
   NOT returned to the caller. `Close` is **LIFO** (reverse
   declaration order) and returns the first non-nil error.

There is **no** new top-level `audit.NewAuditor(...)` constructor.
Per contract §5, each calling service's `cmd/<service>/main.go`
defines a private `newAuditor(cfg, logger)` helper that builds the
`FileWriter`, branches on `cfg.Auditor.BaseURL == ""`, and (when
populated) wraps `[file, http]` in a `MultiAuditor`. The per-service
`AuditorConfig{BaseURL, Timeout, MaxAttempts}` block is added to
each of `cmd/{client-admin, session-manager, secret-broker}/config.go`.

**Rationale**:

- The existing `Auditor` interface is the right architectural seam
  for FR-202 / Constitution Principle III. A `MultiAuditor`
  composer keeps the file-only behaviour bit-identical when
  `auditor.base_url` is unset — that's what FR-061 ("when no
  `auditor.base_url` is configured, the existing file-sink
  behaviour MUST be preserved") demands.
- File-sink-first ordering means the local JSONL is always durable
  before the HTTP attempt, satisfying the Q2=A "restart-safe by
  design" property: even if the auditor is unreachable for the
  entire retry budget, the per-pod file remains as a fallback record.
- HTTP-on-write (synchronous) was chosen over a background pump so
  the same goroutine that records the event also emits it,
  preserving causal ordering and avoiding a buffer that could be
  lost on pod termination.

**Alternatives considered**:

- **Async background pump that tails the JSONL file** — rejected.
  Adds goroutine + buffer + worker, breaks ordering on retry, and
  violates Constitution Principle II.
- **Wrap `FileWriter` directly with HTTP-emit** — rejected. Forces
  every consumer to take the HTTP behaviour and complicates the
  "additive when configured" surface FR-061 demands.
- **Drop the file sink when HTTP is configured** — rejected. Loses
  the per-pod debugging artifact and breaks the restart-safety
  framing if the auditor is unreachable mid-flow.

---

## R4 — Bounded backoff parameters (FR-062)

> **Source of truth.** `contracts/audit-http-sink.md` §2.

**Decision**: `MaxAttempts = 4` (1 initial + 3 retries) with the
explicit backoff schedule `Backoffs = [100 ms, 500 ms, 2 s]` and
`±20%` symmetric jitter applied independently at each sleep. Per-
attempt `HTTPTimeout = 5 s`. Cumulative pure-backoff budget
≈ `(100 ms + 500 ms + 2 s) × 1.2 = 3.12 s`; worst-case end-to-end
budget ≈ `4 × 5 s + 3.12 s = 23.1 s`. The sink MUST respect
`ctx.Done()` between attempts (the calling goroutine's context bounds
real-world wall time well below the worst case). Retry on:

- `http.StatusRequestTimeout` (408) — transient.
- `http.StatusTooManyRequests` (429) — transient. Honour `Retry-After`
  header if present, clamp to ≤ next scheduled backoff.
- `http.StatusServiceUnavailable` (503) — transient.
- All other 5xx (the contract narrows the retry-eligible 5xx set in §1).
- `net.Error` connection / timeout / DNS errors — transient.

Not retried: 4xx other than 408 / 429 (caller errors — terminal
`ErrAuditorRejected`); `context.Cancelled` /
`context.DeadlineExceeded`; 501 (auditor lacks `/v1/events` route — a
configuration error, not a transient failure).

**Rationale**: 4 attempts at this schedule cover a single auditor pod
restart (~3–5 s `kubectl rollout restart` window) within the caller's
typical HTTP timeout. The explicit `Backoffs` slice (vs an
`Initial`/`Max` exponential generator) is easier to reason about in
code review and matches how the contract pins the schedule.

**Alternatives considered**:

- **Infinite retry with backoff cap** — rejected. Blocks the calling
  goroutine indefinitely when the auditor is genuinely down and
  violates SC-002.
- **No retry, fail-fast on first error** — rejected. Loses transient
  auditor-restart events and would degrade SC-003.
- **5-attempt exponential `100 ms · 2^n` schedule with `1.6 s` cap**
  — initial LLD-0 design; rejected at LLD-2 in favour of the explicit
  4-attempt `[100 ms, 500 ms, 2 s]` schedule pinned in the contract.

---

## R5 — Kind-only Postgres + DB Secrets (FR-040 / FR-041 / FR-042)

> **Source of truth for placement.** `contracts/kustomize-layout.md`
> §1 (top-level layout), §6 (postgres base), §7 (dev/db-secrets
> base), §4 (dev/kind aggregation overlay), §2.4 (broker base
> resource list).

**Decision**:

- A single `StatefulSet` under `deploy/kustomize/postgres/base/`
  using `postgres:18-alpine` (matches the existing pin in
  `internal/testutil/pgcontainer/pgcontainer.go:141` per
  009-dependency-audit-remediation), one `volumeClaimTemplates` PVC
  on the default `standard` StorageClass, ClusterIP `Service` on
  port 5432, an `initdb` ConfigMap mounted at
  `/docker-entrypoint-initdb.d/01-create-admin-db.sh` (body is a
  copy of `deploy/postgres-init/01-create-admin-db.sh`), and a
  `postgres-credentials` Secret carrying
  `agentkeeper.io/dev-only: "true"`.
- The two DB-credential `Secret`s (`client-admin-db`,
  `session-manager-db`) live under
  `deploy/kustomize/dev/db-secrets/base/` (a new DEV-only base; per
  contract §7). Both carry `agentkeeper.io/dev-only: "true"` (also
  via the base's `commonLabels`) AND a
  `# DEV-ONLY — do not apply to production` comment at the top of
  each manifest (FR-042). DB-Secret URLs resolve to
  `postgres://agentkeeper:agentkeeper-dev-only@postgres.agentkeeper.svc.cluster.local:5432/<db>?sslmode=disable`.
- The broker encryption-key `Secret`
  (`secret-broker-encryption-key`) lives under
  `deploy/kustomize/secret-broker/base/secret-encryption-key.yaml`
  (per contract §1 + §2.4) so the broker base remains in-base
  resolvable for `make kustomize-check`. The DEV stub carries the
  `agentkeeper.io/dev-only: "true"` label + a `# DEV-ONLY` header
  comment; production overlays replace the Secret value.
- A single Kind aggregation overlay
  `deploy/kustomize/dev/kind/` (per contract §4) composes the
  postgres base + the four service bases + the dev/db-secrets base
  via `resources:` and propagates `agentkeeper.io/dev-only: "true"`
  via `commonLabels`. `make kind-deploy-stack` applies this
  overlay only (single `kubectl apply -k deploy/kustomize/dev/kind/`).

**Rationale**:

- The two DEV-only sub-bases (`postgres/base/` and
  `dev/db-secrets/base/`) plus the `dev/kind/` aggregation overlay
  let a reviewer grep for `agentkeeper.io/dev-only: "true"` (or for
  the `deploy/kustomize/dev/` and `deploy/kustomize/postgres/`
  directories) to find every DEV-only artifact in one sweep. The
  separation is enforced by Kustomize composition, not by overlay
  convention.
- Keeping `secret-broker-encryption-key` inside the broker base (not
  under `dev/`) preserves the "in-base resolvability" invariant
  the broker's existing `secretRef` requires; the OpenBao overlay
  golden is regenerated against the broker base alone. The DEV-only
  label keeps FR-042's production / dev separation grep-visible
  even with the in-base placement.
- StatefulSet (vs Deployment) gives the in-cluster Postgres stable
  network identity (`postgres-0.postgres`) and ensures the PVC stays
  bound across pod restarts — a debugging aid for US-2 + US-3.

**Alternatives considered**:

- **Postgres in a `dev/overlay/postgres/` overlay** — rejected.
  Postgres is a service of its own, not an overlay of another
  service; treating it as a service-shaped manifest set is cleaner.
- **Inline DEV Secrets under each service's `base/`** — rejected.
  Mixes production and dev artifacts in the same directory and
  violates FR-042's "production deployments do not consume them by
  accident" framing.

---

## R6 — `PROVIDER=openbao` exit path (FR-080)

**Decision**: `kind/scripts/lib.sh` exposes `assert_provider()` that:

1. Reads `${PROVIDER:-file}`.
2. If `file`, returns 0 silently.
3. If `openbao`, prints `>> ERROR: PROVIDER=openbao is reserved for
   the in-cluster OpenBao bring-up tracked under issue AGE-7
   (FR-082). Set PROVIDER=file (default) for this feature's in-scope
   file-provider path.` to stderr and exits 1.
4. Any other value: prints an "invalid PROVIDER" diagnostic listing
   the valid values, exits 1.

Every Make target whose semantics depend on `PROVIDER` calls
`assert_provider` first.

**Rationale**: A loud, named-issue exit avoids the silent fallback
that FR-080 explicitly forbids and keeps the `PROVIDER` knob in the
Make contract from day one so the FR-082 follow-up is a drop-in delta.

**Alternatives considered**:

- **Silent fallback to `file`** — rejected (forbidden by FR-080).
- **Skip the `PROVIDER` knob entirely until FR-082 lands** —
  rejected, forces a Make-contract change in the follow-up issue.

---

## R7 — `kind-wait` ordered readiness + diagnostic (FR-007 / SC-004)

**Decision**: `kind/scripts/wait.sh` implements the ordered readiness
loop:

```
postgres (StatefulSet)
  → client-admin (Deployment)
  → session-manager (Deployment)
  → secret-broker (Deployment)
  → client-auditor (Deployment)
```

For each step it runs `kubectl rollout status` with a per-step
timeout (default `KIND_TIMEOUT/N`, configurable per step via
`KIND_TIMEOUT_<STEP>`). Per-milestone progress lines are emitted to
stdout (`>> [1/5] postgres Ready (3.2s)`) so the contributor sees
forward progress (no silent blocks — FR-007). On failure, the script
calls `kind/scripts/diagnose.sh <resource>` which inspects pod state
and prints a human-readable cause + suggested-next-command line:

| Pod state | Suggested diagnostic |
|-----------|----------------------|
| `ImagePullBackOff` | "image not loaded into Kind: rerun `make kind-build kind-load`; if `image:` ref drift, see Deployment <name>" |
| `Pending` (no PVC) | "PVC unbound: check default StorageClass — `kubectl get storageclass`" |
| `CreateContainerConfigError` (envFrom Secret missing) | "DB-credential Secret missing: rerun `kubectl apply -k deploy/kustomize/dev`" |
| `Running` but not Ready | "readiness probe failing: `kubectl logs <pod>` + `kubectl describe pod <pod>`" |
| Otherwise | "see `kubectl describe pod <pod>` and `kubectl logs <pod>`" |

The script returns non-zero with a single-line failure summary
naming the failing resource (FR-007 / SC-004).

**Rationale**: A static diagnostic table covers the four most-likely
failure modes (the same four documented in FR-100's troubleshooting
matrix) and trivialises the contributor's debugging loop. The same
table is the source of the substring assertions in
`tests/system/kind/us3_kind_wait_recovery_test.go` and
`tests/system/kind/us5_manifest_regression_matrix_test.go` so any
future change to the table is caught loudly by US-3 + US-5. (Test
filenames pinned by `contracts/make-target-contract.md` §"Test
mapping".)

**Alternatives considered**:

- **Stream `kubectl events` into the diagnostic** — rejected as
  noisier than helpful; the per-pod-state map is more actionable.
- **Use a Go binary instead of Bash** — rejected, adds a build/test
  surface for a 200-LOC orchestrator.

---

## R8 — Stored Kind-host system tests (`//go:build kind`)

**Decision**: Add a new `tests/system/kind/` subdirectory with the
`//go:build kind` build tag for the four Kind-host stories (US-1,
US-3, US-4, US-5). The tests invoke real `make kind-*` targets via
`os/exec` and assert exit codes + diagnostic substrings. They are
gated by a new opt-in Make target `make test-kind`:

```makefile
test-kind: $(TOOL_SENTINEL)
	$(GO) test $(GOFLAGS) -count=1 -tags=kind -timeout=20m ./tests/system/kind/...
```

The default `make test-system` target is unchanged and continues to
run only Testcontainers-resident tests.

**Rationale**: Per Constitution Principle I and SC-005, every user
story needs an end-to-end system test. Kind itself is a host-Docker
artifact (containerd-in-Docker); standing it up inside a
Testcontainers container would require Docker-in-Docker via
`kindest/node` + a privileged container, which materially complicates
the test harness without changing the test signal — see plan.md
Complexity Tracking row 1. A stored Go test that invokes the real
host `kind` binary preserves the same Test-First discipline (failing
test before implementation, asserts behavioural outcome on a
realistic dependency) without taking on Docker-in-Docker complexity.
The opt-in `make test-kind` gate keeps the default `make test-system`
runtime stable.

The US-2 audit-pipeline test, by contrast, IS Testcontainers-resident
(`tests/system/us2_audit_http_sink_test.go`, `//go:build system`)
because Postgres + the auditor binary + the broker can all run
inside containers without a Kind cluster — that test goes through
the default `make test-system` gate.

**Alternatives considered**:

- **Docker-in-Docker via `kindest/node` + Testcontainers** —
  rejected, see above (complexity without signal change).
- **Skip Kind-specific tests and rely on manual contributor
  verification** — rejected, violates Constitution Principle I and
  SC-005.

---

## R9 — `make kustomize-check` regeneration cadence (FR-027)

**Decision**: Run `make kustomize-regenerate` after EVERY commit
that touches `deploy/kustomize/**`, including this PRD's rename +
namespace pin + label + PVC additions. The regenerated golden file
is committed alongside the source change; the PR reviewer (Track A
+ Track B + the four post-implementation reviewers) verify the
golden matches by running `make kustomize-check` locally.

**Rationale**: The existing `kustomize-check` recipe gates
`test-system`; a forgotten regen would fail the next system run.
Making the regen a documented step in `tasks.md` for every overlay
touch closes the loop loudly.

**Alternatives considered**:

- **Auto-regen via a `pre-commit` hook** — rejected, adds host-side
  hook installation friction not present in the repo today.
- **Drop the golden gate** — rejected, the gate exists precisely to
  catch silent overlay drift.

---

## R10 — `kind-port-forward` lifecycle (FR-010)

**Decision**: `kind/scripts/port-forward.sh` runs four `kubectl
port-forward` invocations (broker → 8080, admin → 8081, session →
8082, auditor → 8088) as background children, traps SIGINT /
SIGTERM, and on signal kills the entire process group so no
orphaned `kubectl port-forward` processes remain.

**Rationale**: This matches the spec's framing — `kind-port-forward`
is "long-running, not idempotent" (FR-002). Trap-on-signal cleanup
prevents the most common contributor footgun (Ctrl-C leaves
processes alive on dev ports).

**Alternatives considered**:

- **Single multiplexed port-forward via a Service of type LoadBalancer**
  — rejected, requires `metallb` or `cloud-provider-kind`, both of
  which add cluster-side complexity.
- **`kubectl proxy` instead of `port-forward`** — rejected, doesn't
  give the host-port → service-port mapping the demo flow needs.

---

## R11 — Namespace bootstrap (FR-024)

**Decision**: `make kind-create` ensures the `agentkeeper`
namespace exists immediately after cluster create, via
`kubectl --context kind-${KIND_CLUSTER_NAME} create namespace
agentkeeper --dry-run=client -o yaml | kubectl apply -f -`. Every
service base also pins `namespace: agentkeeper` in its
`kustomization.yaml`, AND the Kind aggregation overlay
`deploy/kustomize/dev/kind/kustomization.yaml` pins
`namespace: agentkeeper` at the overlay level (per
`contracts/kustomize-layout.md` §4) so a `kubectl apply -k
deploy/kustomize/dev/kind/` (or `make kind-deploy-stack`) carries
the namespace pin into every composed resource. No separate
`deploy/kustomize/agentkeeper/` aggregation root is introduced —
the `dev/kind/` overlay is the single Kind aggregation entry point
(LLD-1 reconciliation per Track B Finding 3).

**Rationale**: Belt-and-braces — the namespace is created both
imperatively (via `kind-create`) and declaratively (via the
overlay's `namespace:` pin). Either mechanism alone would be
brittle: imperative-only fails for non-Kind contexts; declarative-
only races the apply on a fresh cluster.

**Alternatives considered**:

- **Imperative-only namespace create** — rejected, breaks
  declarative `kubectl apply -k` flows from non-Kind contexts.
- **Declarative-only via top-level kustomization** — rejected,
  races the namespace creation against the per-resource apply on
  fresh clusters and produces confusing "namespace not found"
  errors.

---

**End of research.**
