# Feature Specification: One-Command Kind Bring-Up (`make kind-up`) for Agentkeeper

**Feature Branch**: `010-kind-up-dev`
**Created**: 2026-05-05
**Status**: Draft
**Input**: One-command Kind cluster bring-up for Agentkeeper local
development. `make kind-up` creates a Kind cluster, builds and loads the
four service images, deploys an in-cluster Postgres + the four services
with corrected Kustomize manifests, waits for ordered readiness, and
emits actionable diagnostics on failure. Closes the six manifest gaps
that currently make `kubectl apply -k deploy/kustomize/**` non-functional
on Kind. `PROVIDER=file` is the default and is the in-scope provider for
this feature; the in-cluster OpenBao path (`PROVIDER=openbao`) is split
as a tracked follow-up per board direction.

**Parent PRD**: AGE-1 · [GH #19](https://github.com/bivas/agentkeeper/issues/19) ·
Board approval `71d6ab1a-bf66-4898-9ebe-ae21542a0307`
(`approve_ceo_strategy`, GRANTED 2026-05-05).

**Board-resolved clarifications** (interaction `b6e80d98-1093-49e1-824b-b784b9483782`):

- **Q1 = A** (NetworkPolicy reconciliation): pod templates of all four
  services receive the labels their existing NetworkPolicies require —
  `role: broker-client` (admin / session / broker pods that talk to the
  broker) and `agentkeeper.io/role: internal-service` (pods that emit
  audit events to the central auditor). Kind smoke runs the same NP
  posture as production.
- **Q2 = A — board OVERRIDE of PRD default `C`** (audit pipeline wiring):
  central-auditor ingest is wired in this feature, not deferred. Each
  service is configured with an `auditor.base_url` pointing at the
  in-cluster `client-auditor` Service, and the existing audit writer is
  extended with an HTTP sink so events are restart-safe instead of
  per-pod ephemeral. NetworkPolicies are reconciled (per Q1) so
  service-to-auditor traffic is permitted.
- **Q3 = B** (OpenBao path scope): only the `PROVIDER=file` path lands in
  this feature. The in-cluster OpenBao bring-up (cert-manager + Stakater
  Reloader + `agentkeeper-ca` ClusterIssuer + in-cluster OpenBao + KV-v2
  + JWT-auth bootstrap) is split as a tracked follow-up issue. The
  `PROVIDER` knob exists in the Make contract from day one so the
  follow-up is a drop-in delta.

## User Scenarios & Testing *(mandatory)*

<!--
  Stories are ordered by priority. Each story is independently testable
  and represents a viable slice of value. The board-approved clarification
  set determines which stories are in scope:
  - US-1 / US-2 / US-4 / US-5 / US-6 are in scope as P1/P2/P3.
  - US-3 (OpenBao end-to-end) is OUT OF SCOPE per Q3=B; it is preserved
    as a "phased follow-up" reference but does NOT contribute a story
    here. The follow-up issue (FR-G2 / AGE-10) will own its own user
    story when picked up.
-->

### User Story 1 — Contributor: one-command bring-up of the file-provider stack (Priority: P1)

A contributor cloning Agentkeeper for the first time runs `make tools`
and `make kind-up`. The single command creates a Kind cluster, builds
and loads the four service images, deploys an in-cluster Postgres and
all four services with corrected manifests, and exits 0 once every
Deployment is Ready. The contributor can immediately run
`make kind-status` to see a green health summary, run
`make kind-port-forward` to expose the service ports to localhost, and
follow the existing HTTP demo flow (register client → role → path-rule
→ credentials → session → secret access) against a real cluster — not
just localhost binaries.

**Why this priority**: This is the headline feature and the unlock for
every other story. Without US-1 there is no working
`kubectl apply -k deploy/kustomize/**` flow on Kind today (see Edge Cases
for the six manifest gaps that currently block it), and contributors pay
a multi-hour debugging tax on first run. Closing US-1 also closes the
manifest-correctness regression risk for production: the same Kustomize
bases ship in both contexts.

**Independent Test**: On a clean machine with prerequisites installed
(`docker`, `kind`, `kubectl`, `make`, `bash`), perform a fresh clone of
the repository, then run `make tools && make kind-up`. The command
succeeds (exit 0). `kubectl --context kind-agentkeeper -n agentkeeper
get pods` shows five workloads (`postgres` StatefulSet + `client-admin`,
`session-manager`, `secret-broker`, `client-auditor` Deployments), all
`Running` and `Ready`. No pod is in `ImagePullBackOff`,
`CrashLoopBackOff`, or `Pending` for missing Secrets / PVCs.

**System Test Requirement**: A scripted smoke flow exercises US-1 end
to end: `make kind-up` is invoked from a clean Kind cluster state; once
it returns 0, four `/healthz` endpoints (broker, admin, session,
auditor) are curled through `make kind-port-forward` and each returns
2xx. This is the system-level gate for the user story.

**Acceptance Scenarios**:

1. **Given** a host with Docker + `kind` + `kubectl` + `make` installed
   and no `agentkeeper` Kind cluster, **When** the contributor runs
   `make kind-up`, **Then** a single-node Kind cluster named
   `agentkeeper` is created, the four service images are built and
   loaded into the cluster, the in-cluster Postgres + the four services
   are deployed, ordered readiness completes within the global timeout,
   and the command exits 0.
2. **Given** `make kind-up` succeeded, **When** the contributor runs
   `make kind-status`, **Then** every Deployment shows `Ready 1/1`,
   every PVC shows `Bound`, and the command exits 0.
3. **Given** `make kind-up` succeeded, **When** the contributor runs
   `make kind-port-forward` and curls `/healthz` on each service via the
   documented host ports, **Then** each request returns 2xx.

---

### User Story 2 — Contributor: file-provider end-to-end demo flow on Kind (Priority: P1)

After `make kind-up` (US-1), a contributor runs the existing HTTP demo
flow from `docs/development.md` against the Kind cluster instead of
localhost binaries. Every step (client registration, role + path-rule
creation, credential creation, session establishment, authenticated
secret access) returns the expected 2xx response. Audit events emitted
by the broker, admin, and session services land in the central
`client-auditor` (per the board-overridden Q2=A decision), so a
contributor can observe the full audit trail of their demo run on
durable storage rather than per-pod ephemeral disk.

**Why this priority**: US-2 is the validation that the file-provider
path is actually usable end to end on Kind. It exercises every data
plane the broker depends on (Postgres, encryption-key Secret, in-pod
file secrets, NetworkPolicies) and the central audit pipeline that the
board chose to wire in this feature (Q2=A override). Without US-2 we
have a bring-up but no proof the stack actually serves the documented
demo against Kind.

**Independent Test**: With the cluster from US-1 still running and
`make kind-port-forward` active, walk the documented HTTP demo flow
(register a client, create a role, create a path-rule, create
credentials, open a session, access a secret). Each step returns the
expected 2xx response. Then query the central auditor (port 8088) for
recent events: events emitted by all three calling services (admin,
session, broker) appear in the auditor's storage with the correct
client/session correlation IDs.

**System Test Requirement**: A scripted Testcontainers-style smoke
flow walks the full HTTP demo against the Kind cluster after `kind-up`
and asserts: (a) every demo HTTP step returns 2xx; (b) the auditor's
HTTP `/v1/events` query (or equivalent surface) returns at least one
event from each of the broker, admin, and session services correlating
to the demo's client and session IDs.

**Acceptance Scenarios**:

1. **Given** US-1 is satisfied and `make kind-port-forward` is running,
   **When** the contributor walks the documented HTTP demo flow,
   **Then** every step returns 2xx and the contributor receives a valid
   secret value at the end.
2. **Given** the demo flow ran successfully, **When** the contributor
   queries the central auditor, **Then** at least one audit event from
   each calling service (broker, admin, session) is visible with the
   correct correlation IDs.
3. **Given** the broker pod is restarted (`kubectl delete pod -l
   app=secret-broker`), **When** the demo flow is re-run after the pod
   becomes Ready, **Then** the new run's audit events also reach the
   central auditor — i.e., audit is restart-safe (Q2=A property).

---

### User Story 3 — Contributor: standalone wait + status (debugging loop) (Priority: P2)

A contributor whose `make kind-up` failed mid-way, or who has restarted
a pod by hand, wants to re-check ordered readiness without re-running
the whole bring-up sequence. They run `make kind-wait` standalone and
the command blocks until readiness is met (or it exits with an
actionable failure that names the failing resource). They run
`make kind-status` for an at-a-glance health summary that surfaces
Deployment, PVC, and Service state in a single call.

**Why this priority**: Debugging is where contributors spend most of
their second hour, and the "did this fix it?" loop is the most common
flow. Decomposable Make targets — particularly an idempotent,
standalone-runnable `kind-wait` — turn that loop from "tear down and
redo" into "re-run a target". This is also the inner loop manifests
authors hit when iterating on Kustomize changes.

**Independent Test**: After a successful `make kind-up`, run `kubectl
delete pod -l app=secret-broker`. Without re-running any earlier
target, run `make kind-wait`. The command blocks until the broker pod
is back in `Ready` state, then exits 0. Run `make kind-status`. The
output prints a table covering all five workloads with their Ready /
Total state, all PVCs with their bound state, and all Services with
their cluster IPs.

**System Test Requirement**: A scripted scenario forces a transient
failure (delete a broker pod), runs `make kind-wait` with a tight
timeout, and asserts the command exits 0 within the timeout. A second
scenario removes a referenced resource (e.g., un-applies a Kustomize
overlay) and asserts `make kind-wait` exits non-zero with an
actionable diagnostic that names the missing or failing resource.

**Acceptance Scenarios**:

1. **Given** `make kind-up` has succeeded and a broker pod has been
   deleted, **When** the contributor runs `make kind-wait`, **Then** the
   command blocks until the broker pod is `Ready`, exits 0, and emits a
   per-milestone progress line (not a silent block).
2. **Given** a Deployment is failing because of an `ImagePullBackOff`
   (e.g., a deliberate image-name regression), **When** the contributor
   runs `make kind-wait`, **Then** the command exits non-zero with a
   message that names the failing pod, identifies the root cause as an
   image-name mismatch, and suggests the next debugging command (e.g.,
   `kubectl describe pod`).
3. **Given** the cluster is fully healthy, **When** the contributor
   runs `make kind-status`, **Then** the command exits 0 and prints a
   single-screen table covering Deployments, PVCs, and Services in the
   target namespace.

---

### User Story 4 — Contributor: clean teardown (Priority: P3)

A contributor wrapping up a session runs `make kind-down`. The Kind
cluster is deleted and the host's `kind` cache and Docker container
state for the cluster are released. Re-running `make kind-down` when no
cluster exists exits 0 (idempotent).

**Why this priority**: Teardown matters for laptops with limited RAM
and disk, and a non-idempotent teardown is a footgun. P3 is the right
priority because contributors can fall back to `kind delete cluster`
manually, but the Make target is the documented contract.

**Independent Test**: After `make kind-up`, run `make kind-down`.
Verify `kind get clusters` no longer lists `agentkeeper`. Verify
`docker ps -a --filter name=agentkeeper-control-plane` is empty.
Re-run `make kind-down`. Verify exit code 0 and a "no-op / cluster
already absent" indication in the output.

**System Test Requirement**: A scripted scenario asserts that after
`make kind-up` followed by `make kind-down`, no `agentkeeper` Kind
cluster exists, no `agentkeeper-control-plane` Docker container is
running, and a second invocation of `make kind-down` exits 0.

**Acceptance Scenarios**:

1. **Given** an `agentkeeper` Kind cluster is running, **When** the
   contributor runs `make kind-down`, **Then** the cluster is deleted
   and no `agentkeeper-control-plane` Docker container remains.
2. **Given** no `agentkeeper` Kind cluster exists, **When** the
   contributor runs `make kind-down`, **Then** the command exits 0
   without error.

---

### User Story 5 — Reviewer: manifest correctness gate (Priority: P3)

The CTO or a deploy-PR reviewer wants `make kind-up` to fail loudly
when a manifest gap is reintroduced — for example, when a referenced
PVC or Secret is dropped from a Kustomization, or when a Deployment
loses an image tag, or when a NetworkPolicy is reintroduced without
the corresponding pod labels. The reviewer can run `make kind-up`
locally on a deploy-PR branch and trust that a green run means the
manifest set is internally consistent.

**Why this priority**: This is the long-term value of the feature: it
turns Kustomize-base correctness into a locally executable gate. P3
because it is mostly a property of US-1 + US-2 — if those are sound,
US-5 follows. Captured as its own story so the Acceptance Scenarios
explicitly enumerate the failure modes that must be loud.

**Independent Test**: On a feature branch, regress one manifest at a
time (drop `pvc.yaml` from `secret-broker/base/kustomization.yaml`;
revert the broker pod's `role: broker-client` label; revert the
`/readyz` readiness probe to `/healthz`; revert one Deployment's image
to `agentkeeper:latest`) and run `make kind-up` for each regression.
Each run must exit non-zero with an actionable diagnostic that names
the offending resource and points the reviewer at the fix.

**System Test Requirement**: A scripted regression matrix iterates the
four documented gap categories above. For each row, the corresponding
manifest is deliberately regressed in a fixture; `make kind-up` is
invoked; the output is asserted to contain a diagnostic line that
names the failing resource and a suggested-next-command line.

**Acceptance Scenarios**:

1. **Given** the broker `kustomization.yaml` no longer lists
   `pvc.yaml`, **When** the reviewer runs `make kind-up`, **Then** the
   command exits non-zero with a diagnostic that names the missing PVC
   reference and points the reviewer at the broker base.
2. **Given** the broker pod template lacks the `role: broker-client`
   label that its NetworkPolicy requires, **When** the reviewer runs
   `make kind-up`, **Then** readiness fails with a diagnostic that
   identifies the NetworkPolicy/label mismatch (or the broker is
   unreachable from its expected callers, surfacing as a downstream
   failure with a suggested investigation command).
3. **Given** a Deployment has been reverted to `image:
   agentkeeper:latest`, **When** the reviewer runs `make kind-up`,
   **Then** `kind-wait` exits non-zero with the
   "image-name-mismatch" diagnostic that names the offending
   Deployment, the built image tag, and the suggested fix.

---

### Edge Cases

The PRD's premise rests on six concrete manifest gaps verified in the
live repository. Each surfaces as an edge case the feature MUST handle
loudly (not silently):

- **Image-name regression** — two Deployments today carry
  `image: agentkeeper:latest` but the build pipeline produces
  per-service tags (`client-auditor:latest`, `client-admin:latest`,
  `session-manager:latest`, `secret-broker:latest`). On Kind, this
  manifests as `ImagePullBackOff`. The feature MUST fix the regression
  AND emit an actionable diagnostic if the regression is reintroduced.
- **Missing DB-credential Secrets** — `client-admin-db` and
  `session-manager-db` Secrets are referenced by their respective
  Deployments but no manifest set defines them. On Kind, this
  manifests as pods stuck waiting for envFrom Secrets. The feature
  MUST ship these Secrets as part of the Kind path AND clearly label
  them DEV-only so production paths are unambiguous.
- **No in-cluster Postgres manifest set** — there is no
  `deploy/kustomize/**postgres**` manifest set today. The feature MUST
  ship a kind-only Postgres manifest set with an `initdb` ConfigMap
  that creates `agentkeeper_admin` and `agentkeeper_session` databases.
- **Unlisted PVCs and Secret in `secret-broker/base/kustomization.yaml`**
  — the broker Deployment mounts `secret-broker-audit` and
  `secret-broker-secrets` PVCs and the `secret-broker-encryption-key`
  Secret, but the base's `kustomization.yaml` lists only deployment +
  service + configmap + networkpolicy. The feature MUST add the
  missing resources to the listed set AND fail loudly (US-5) when this
  regresses.
- **Readiness probe path mismatch** — the broker readiness probe is on
  `/healthz` instead of `/readyz`. Today this still passes because
  both endpoints respond, but it conceals startup-vs-runtime health
  signal. The feature MUST switch readiness to `/readyz` while
  preserving liveness on `/healthz`.
- **NetworkPolicy / pod-label gap** — the broker base's
  `networkpolicy.yaml` only allows ingress on `:8080` from pods with
  `role: broker-client`, and the auditor base's NetworkPolicy only
  allows ingress on `:8088` from pods with
  `agentkeeper.io/role: internal-service`. No pod template carries
  either label. On a default-deny CNI all broker traffic and all
  auditor ingest fail silently. Per Q1=A the feature MUST add the
  required labels to the relevant pod templates.

Additional edge cases:

- **Existing cluster with the same name** — re-running `make kind-up`
  when an `agentkeeper` Kind cluster already exists MUST NOT fail; it
  MUST treat the cluster as the existing target and continue
  idempotently from `kind-build` / `kind-load` onward.
- **Kustomize golden drift** — the rename
  `deploy/kustomize/base/` → `deploy/kustomize/client-auditor/base/`
  and the namespace pin will drift the OpenBao overlay golden file.
  The feature MUST regenerate that golden in the same change so
  `make kustomize-check` continues to pass.
- **No default StorageClass** — Kind ships a default `standard`
  StorageClass via Rancher's local-path provisioner; the feature
  assumes this is present. If it is not, the bring-up MUST fail loudly
  on PVC binding with a diagnostic that names the missing
  StorageClass.
- **Resource pressure on small hosts** — the in-cluster Postgres + the
  four services consume resources. If the host cannot satisfy the
  documented resource budget (RAM / CPU / disk), pod scheduling MUST
  fail loudly rather than silently wedging.
- **Cluster-wide platform add-ons not present** — for the
  `PROVIDER=file` path (this feature's in-scope provider), no
  platform add-ons (cert-manager, Stakater Reloader) are required,
  and the bring-up MUST NOT install them. They are reserved for the
  follow-up `PROVIDER=openbao` path.

## Requirements *(mandatory)*

### Functional Requirements

#### FR-A — Make/Kind contract (the contributor-facing API)

- **FR-001**: The system MUST provide an idempotent `make kind-create`
  target that creates a single-node Kind cluster named per the
  configurable `KIND_CLUSTER_NAME` (default `agentkeeper`) using a
  versioned cluster spec at `KIND_CLUSTER_CONFIG` (default
  `kind/cluster.yaml`) and waits for all nodes to reach `Ready`.
- **FR-002**: The system MUST provide composable Make targets for the
  bring-up pipeline: `kind-create`, `kind-build`, `kind-load`,
  `kind-load-infra`, `kind-deploy-platform`, `kind-deploy-stack`,
  `kind-up-kustomize`, `kind-wait`, `kind-up`, `kind-down`,
  `kind-status`, and `kind-port-forward`. Each target MUST be
  independently runnable and MUST be idempotent unless its semantics
  preclude idempotency (e.g., `kind-port-forward` is long-running, not
  idempotent).
- **FR-003**: The system MUST expose user-overrideable variables with
  documented defaults: `KIND_CLUSTER_NAME` (default `agentkeeper`),
  `KB_NAMESPACE` (default `agentkeeper`), `PROVIDER` (default `file`,
  with `openbao` reserved for the follow-up issue), and `KIND_TIMEOUT`
  (default `5m`).
- **FR-004**: `make kind-build` MUST produce all four service images
  with tags that exactly match the per-Deployment `image:` references
  written by FR-006 (`client-auditor:latest`, `client-admin:latest`,
  `session-manager:latest`, `secret-broker:latest`).
- **FR-005**: `make kind-load` MUST load all four service images into
  the Kind cluster's nodes.
- **FR-006**: `make kind-up` MUST orchestrate the bring-up in the
  order `kind-create` → `kind-build` → `kind-load` →
  `kind-load-infra` (when applicable) → `kind-deploy-platform` →
  `kind-deploy-stack` → `kind-wait`. Failure of any step MUST abort
  the orchestration with a non-zero exit code.
- **FR-007**: `make kind-wait` MUST verify ordered readiness in the
  sequence Postgres → client-admin → session-manager → secret-broker
  → client-auditor, MUST be runnable standalone after a partial
  deploy, and MUST emit a per-milestone progress line so the
  contributor sees forward progress (no silent blocks).
- **FR-008**: `make kind-down` MUST delete the Kind cluster and exit
  0 even when no cluster of that name exists (idempotent best-effort
  teardown).
- **FR-009**: `make kind-status` MUST emit a one-shot health summary
  covering Deployments, PVCs, and Services in the target namespace,
  exiting 0 only when every Deployment is `Available`, every PVC is
  `Bound`, and every Service has at least one endpoint.
- **FR-010**: `make kind-port-forward` MUST forward the four
  documented service ports (broker → 8080, admin → 8081, session →
  8082, auditor → 8088) from the host to the cluster and run until
  the contributor sends SIGINT.

#### FR-B — Manifest correctness fixes

- **FR-020**: The system MUST fix the image-name regression: every
  Deployment's `image:` reference MUST match the tag produced by
  FR-004 for its service. This includes correcting both Deployments
  that today reference `agentkeeper:latest`.
- **FR-021**: Every Deployment MUST set an `imagePullPolicy` that
  honours images loaded into Kind by FR-005 (i.e., the policy MUST
  NOT force a registry pull that bypasses the kind-loaded image).
- **FR-022**: The system MUST rename the existing
  `deploy/kustomize/base/` directory to
  `deploy/kustomize/client-auditor/base/` so all four services follow
  the uniform `deploy/kustomize/<service>/base/` convention. All
  in-repo references to the old path (including the OpenBao overlay
  README) MUST be updated.
- **FR-023**: The `secret-broker` base MUST list every resource its
  Deployment mounts: the `secret-broker-audit` PVC, the
  `secret-broker-secrets` PVC, and the
  `secret-broker-encryption-key` Secret. This MUST include the
  manifest files for each resource AND their entries in the base's
  Kustomization resource list.
- **FR-024**: Every Kustomization base MUST pin
  `namespace: agentkeeper` AND a `Namespace` manifest MUST be present
  (or `make kind-create` MUST ensure the namespace exists before any
  resource is applied). The namespace pin MUST be the same in every
  service's base.
- **FR-025**: The `secret-broker` Deployment's `readinessProbe` MUST
  target `/readyz`; the `livenessProbe` MUST continue to target
  `/healthz`.
- **FR-026** *(Q1 = A)*: The pod templates of `client-admin`,
  `session-manager`, and `secret-broker` MUST carry the label `role:
  broker-client` so the broker NetworkPolicy's ingress rule admits
  their traffic. The pod templates of every service that emits audit
  events (`client-admin`, `session-manager`, `secret-broker`) MUST
  carry the label `agentkeeper.io/role: internal-service` so the
  auditor NetworkPolicy's ingress rule admits their audit POSTs.
- **FR-027**: The OpenBao overlay golden file
  (`deploy/kustomize/secret-broker/overlays/openbao/overlay-rendered.golden.yaml`)
  MUST be regenerated in the same change so `make kustomize-check`
  remains green after the rename, namespace pin, and label
  additions.

#### FR-C — In-cluster data plane (Kind-only Postgres + DB Secrets)

- **FR-040**: The system MUST ship a kind-only Postgres manifest set
  under `deploy/kustomize/postgres/base/` consisting of (at minimum)
  a StatefulSet, a Service, and an `initdb` ConfigMap. The `initdb`
  semantics MUST mirror the existing `deploy/postgres-init/01-create-admin-db.sh`
  by creating two databases — `agentkeeper_admin` and
  `agentkeeper_session` — on first boot.
- **FR-041**: The system MUST ship Kind-targeted Secrets named
  `client-admin-db` and `session-manager-db` whose connection URLs
  point at the in-cluster Postgres Service. These Secrets MUST be
  applied as part of the Kind bring-up.
- **FR-042**: The Kind-only Postgres manifest set AND the two
  DB-credential Secrets MUST be clearly labelled DEV-only in their
  manifests AND in the contributor documentation, so production
  deployments do not consume them by accident.
- **FR-043**: Database migrations MUST run via the existing
  `migrate_on_start: true` config default. No migration Job is
  introduced in this feature.

#### FR-D — Audit pipeline wiring (Q2 = A board override)

- **FR-060**: Every service that emits audit events
  (`client-admin`, `session-manager`, `secret-broker`) MUST be
  configured on the Kind path with an `auditor.base_url` ConfigMap
  value pointing at the in-cluster `client-auditor` Service
  (`http://client-auditor.agentkeeper.svc.cluster.local:8088` or
  equivalent in-cluster DNS).
- **FR-061**: The shared audit-writer surface MUST support an HTTP
  sink in addition to the existing file sink. When configured with
  an `auditor.base_url`, services MUST POST audit events to the
  central auditor; when no `auditor.base_url` is configured, the
  existing file-sink behaviour MUST be preserved.
- **FR-062**: HTTP audit emission MUST handle transient auditor
  unavailability without dropping events: the emitting service MUST
  retry with bounded backoff and surface metrics for emission
  successes, failures, and retries.
- **FR-063**: The central `client-auditor` MUST persist received
  events to its existing PVC so that audit history survives
  individual service-pod restarts.
- **FR-064**: The reconciled NetworkPolicies (FR-026) MUST permit
  egress from the three calling services to the auditor on its
  ingest port, and ingress on the auditor from those services. The
  Kind path MUST exercise this NetworkPolicy posture (i.e., it MUST
  NOT drop NetworkPolicies for the Kind path).

#### FR-E — Provider switch & follow-ups

- **FR-080**: The `PROVIDER` Make variable MUST exist from day one of
  this feature. Setting `PROVIDER=file` (the default) MUST execute
  the in-scope bring-up. Setting `PROVIDER=openbao` MUST exit with
  a clear diagnostic pointing at the follow-up issue (FR-G2 / AGE-10),
  not silently fall back to `PROVIDER=file`.
- **FR-081**: A follow-up issue MUST be opened (per FR-G1 of the PRD)
  to track the long-term `agentkeeper` operator that will eventually
  replace the Make + Kustomize pattern shipped here. This feature is
  not complete until that follow-up issue exists.
- **FR-082**: A follow-up issue MUST be opened (per FR-G2 of the
  PRD) to track the in-cluster OpenBao bring-up that this feature
  defers per Q3 = B. That follow-up issue MUST capture the
  cert-manager + Stakater Reloader + `agentkeeper-ca` ClusterIssuer
  + in-cluster OpenBao + KV-v2 / JWT-auth bootstrap scope.

#### FR-F — Documentation

- **FR-100**: A `docs/kind.md` (or equivalent expanded section in
  `docs/development.md`) MUST be present and MUST cover, at minimum:
  prerequisites (host tools and versions); the full Make-target
  table from FR-002 with each target's inputs, outputs, exit codes,
  and idempotency; the `PROVIDER` knob and its current scope (file
  in-scope / openbao deferred); the host port → Service mapping for
  `make kind-port-forward`; a troubleshooting matrix covering at
  least the four most likely failure modes (`ImagePullBackOff`,
  `Pending` PVC, missing DB-credential Secret, NetworkPolicy
  silent-drop); and an expected resource budget for the bring-up
  (RAM / CPU / disk for the file path).
- **FR-101**: The contributor documentation MUST reflect the rename
  in FR-022 and MUST not retain stale references to
  `deploy/kustomize/base/` for the auditor.

#### FR-G — Cross-cutting (constitution)

- **FR-200**: All code MUST handle errors explicitly per Constitution
  Principle V; silent failure paths in the audit-writer HTTP sink
  (FR-061), the Make-target diagnostics (FR-007 / US-3), or the
  in-cluster bring-up are forbidden.
- **FR-201**: The `pkg/audit` HTTP-sink work and any service-side
  ConfigMap wiring MUST emit structured logs, metrics, and traces
  per Constitution Principle V (already required by FR-062 for
  emission counters; this requirement extends to the surrounding
  flow).
- **FR-202**: Layer separation MUST be preserved: the audit-writer
  HTTP sink lives in `pkg/audit` (infrastructure layer); business
  logic in `client-admin`, `session-manager`, and `secret-broker`
  MUST NOT acquire a direct HTTP client to the auditor.

### Key Entities

- **Kind cluster (`agentkeeper`)** — single-node local Kubernetes
  cluster, provisioned by `make kind-create` from the versioned
  cluster spec under `kind/`. Lifecycle is per-contributor-session;
  state is ephemeral (no persistence across `kind-down` / `kind-up`).
- **Make-target contract** — the contributor-facing API of this
  feature. Twelve targets (FR-002) with documented inputs, outputs,
  exit codes, and idempotency properties. The contract is the unit
  of stability: contributors and CI integrate against target names,
  not against internal scripts.
- **Kustomize manifest set (`deploy/kustomize/**`)** — the source of
  truth for the in-cluster topology. After this feature, every
  service follows the `deploy/kustomize/<service>/base/` shape and
  the bases are internally consistent (every mounted resource is
  listed; every NetworkPolicy is satisfied by pod-template labels;
  every readiness probe targets the right endpoint).
- **In-cluster Postgres (DEV-only)** — kind-only StatefulSet +
  Service + initdb ConfigMap that creates `agentkeeper_admin` and
  `agentkeeper_session` databases. Explicitly NOT a production
  artifact; production paths use external Postgres.
- **DB-credential Secrets (DEV-only)** — `client-admin-db` and
  `session-manager-db` Kubernetes Secrets whose URLs point at the
  in-cluster Postgres Service. Applied as part of the Kind path;
  labelled DEV-only in both manifest and documentation.
- **Audit pipeline** — composed of (a) the per-service audit writer
  (`pkg/audit`) extended with an HTTP sink, (b) the
  `auditor.base_url` ConfigMap value per service, (c) the central
  `client-auditor` Deployment + Service + PVC, and (d) the
  NetworkPolicies that permit service → auditor traffic. The
  pipeline is restart-safe by design (Q2 = A).
- **NetworkPolicy + pod-label posture** — the broker base allows
  ingress only from `role: broker-client`, and the auditor base
  allows ingress only from `agentkeeper.io/role: internal-service`.
  Pod templates of admin / session / broker / auditor carry these
  labels so the existing strict policies are satisfied (Q1 = A).
- **`PROVIDER` switch** — Make-level binary knob. `file` (in scope
  here) drives the bring-up of the file-secret provider end-to-end.
  `openbao` is reserved for the follow-up issue and exits with a
  pointer at the follow-up.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: A contributor on a clean machine that meets the
  documented prerequisites can complete `make tools && make kind-up`
  in under 10 minutes wall-clock on a typical developer laptop, with
  the command exiting 0 and every service Deployment Ready.
- **SC-002**: After `make kind-up` returns 0, every documented
  `/healthz` endpoint of every service responds 2xx within 1 second
  via `make kind-port-forward` on the next attempt.
- **SC-003**: After running the documented HTTP demo flow against
  the Kind cluster, the central `client-auditor` reports at least
  one persisted audit event from each of the three calling services
  (admin / session / broker) for the demo session, and these events
  remain visible after a controlled restart of any single service
  pod.
- **SC-004**: For each of the six documented manifest-gap edge cases
  (image-name regression, missing DB-credential Secrets, missing
  in-cluster Postgres, unlisted broker PVCs / Secret, readiness-probe
  path, NetworkPolicy / label gap), reintroducing the gap on a fresh
  branch and running `make kind-up` produces a non-zero exit code AND
  an actionable diagnostic that names the failing resource.
- **SC-005**: Each user story (US-1 through US-5) has at least one
  passing end-to-end system test using Testcontainers (per
  Constitution Principle I), including: a Kind-bring-up smoke
  (US-1), a demo-flow + auditor-events scenario (US-2), a
  pod-restart wait scenario and a deliberate-regression diagnostic
  scenario (US-3), an idempotent-teardown scenario (US-4), and a
  manifest-regression matrix (US-5).
- **SC-006**: After this feature lands, `make all` (the constitution-
  mandated default target: `fmt`, `lint`, `test`, `build`) and
  `make kustomize-check` continue to exit 0 on `main` with no
  regressions to existing system tests.
- **SC-007**: After this feature lands, `make kind-up` followed by
  `make kind-down` leaves the host with no `agentkeeper` Kind
  cluster and no `agentkeeper-control-plane` Docker container, and
  re-running `make kind-down` exits 0.

## Assumptions

- The Kind path is single-node. Multi-node Kind topologies are out of
  scope for this feature and tracked as a future follow-up.
- The Kind path uses the default `standard` StorageClass that Kind
  ships (Rancher local-path provisioner). No custom StorageClass is
  introduced.
- Contributors run on hosts that meet the prerequisites documented in
  FR-100: Docker (Engine 20.10+), `kind` v0.20+, `kubectl` v1.29+,
  `bash` 4+, `make`, and at least 4 GiB free RAM and 10 GiB free disk
  for the file path.
- `migrate_on_start: true` remains the default config (already true
  in `cmd/client-admin/config.go`); no migration Job is introduced
  in this feature.
- Production deployments do NOT consume any of the Kind-only
  manifests introduced here. The kind-only Postgres manifest set,
  the kind-only DB-credential Secrets, and the kind-only encryption-key
  Secret are explicitly DEV-only.
- Provider selection is binary (`file` vs `openbao`); no third
  provider is in scope. `openbao` is deferred per Q3 = B and ships
  in a tracked follow-up issue.
- The audit-writer HTTP sink (FR-061) is additive to the existing
  file-sink behaviour. When `auditor.base_url` is unset (e.g., on
  the existing localhost docker-compose flow), file-sink semantics
  are preserved unchanged.
- The constitution-mandated `make all` and `make test-system` gates
  are sufficient to catch any drift in Kustomize golden output
  introduced by FR-022 + FR-024 + FR-026; no additional CI gate is
  introduced in this feature.

## Dependencies

- **Existing repository state at HEAD `77912e3cc9e8691754e19e8a1d734184d6d627fa`**
  (the `main` SHA from the CTO's pre-routing refresh). All FR-A /
  FR-B / FR-C / FR-D / FR-F work is anchored to this baseline.
- **Existing `pkg/audit` package** — the HTTP sink (FR-061) extends
  this surface; the file-sink behaviour MUST be preserved as the
  default.
- **Existing `make kustomize-check` golden file** at
  `deploy/kustomize/secret-broker/overlays/openbao/overlay-rendered.golden.yaml`
  — MUST be regenerated in the same change (FR-027) so the gate
  remains green.
- **Constitution `.specify/memory/constitution.md`** — Principle I
  (test-first, system tests per user story) and Principle V
  (security, errors, observability) are direct gates on this
  feature.

## Out of Scope

- Production-grade Helm chart or `agentkeeper` operator. Tracked as a
  follow-up under FR-081.
- In-cluster OpenBao bring-up (`PROVIDER=openbao` end-to-end).
  Deferred per Q3 = B; tracked as a follow-up under FR-082.
- GitHub Actions CI for Kind. Tracked as an optional follow-up.
- Multi-node Kind topologies.
- State persistence across `kind-down` / `kind-up` cycles. Each
  bring-up starts from a clean cluster.
- Replacement of `make test-system` / Testcontainers gates. The
  Testcontainers gates remain authoritative for system test
  coverage; the Kind path is a contributor-experience layer, not a
  CI substitute.
- Changes to the `pkg/audit` writer interface beyond the additive
  HTTP sink. Other emission patterns (sidecar shipping, queue-based
  ingest) are explicitly NOT introduced here.
