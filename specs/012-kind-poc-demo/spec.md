# Feature Specification: Kind POC Demo Experience

**Feature Branch**: `012-kind-poc-demo`
**Created**: 2026-05-19
**Status**: Draft
**Input**: User description: "Make the agentkeeper Kind bring-up demo-ready as a POC. Scope: file provider only. Add a one-command end-to-end demo (`make kind-example`) that registers a client, opens a session, and reads a pre-seeded secret through the broker. Provide the seed data via a Kubernetes Job whose source spec lives under `examples/data/`. Fix the published demo flow in `docs/kind.md` §4 so the documented curl commands actually work against the current APIs. Provide a background variant of port-forward so the demo can run unattended, but do not auto-start it from the example target."

## User Scenarios & Testing *(mandatory)*

### User Story 1 - One-command end-to-end demo (Priority: P1)

A developer or stakeholder evaluating agentkeeper as a candidate solution wants to see the full happy-path flow — register a client, mint credentials, open a session, retrieve a secret, see the audit trail — without hand-crafting six curl commands or reverse-engineering API field names. After bringing up the cluster and starting port-forwards, running a single command MUST execute the full demo, print human-readable progress, and exit zero on success.

**Why this priority**: This is the artifact that turns a working stack into a demonstrable POC. Without it, the POC story is "read the docs, copy-paste, debug typos" — which is exactly what is broken today (the docs have wrong field names and wrong routes). This single command IS the POC.

**Independent Test**: With a healthy Kind cluster (`make kind-up` complete) and active port-forwards on the default ports, running `make kind-example` (or `bash kind/scripts/example.sh`) MUST drive the registration → session → secret-read → audit-verify flow against `localhost:8080/8081/8082/8088` and report success in under 30 seconds. It can be demonstrated in isolation by any operator with a healthy cluster.

**Acceptance Scenarios**:

1. **Given** a healthy Kind cluster with port-forwards active and the seed Job (US-2) completed successfully, **When** the operator runs `make kind-example`, **Then** the command MUST register a client, create a role with read access to `/demo/*`, mint credentials, open a session, retrieve the pre-seeded `demo/example` secret via the broker, query the central auditor for events tied to the session, and exit zero with a final line summarising the path traversed.
2. **Given** a healthy cluster but no active port-forwards, **When** the operator runs `make kind-example`, **Then** the command MUST exit non-zero within 5 seconds with a single-line diagnostic naming the unreachable port and pointing the operator at `make kind-port-forward` (or its background variant).
3. **Given** the cluster is up but the seed Job did not complete (or was skipped), **When** the operator runs `make kind-example`, **Then** the broker read step MUST fail with a clear diagnostic distinguishing "secret missing in store" from "authorization denied" so the operator can recover by inspecting/re-running the seed Job.
4. **Given** the script completes successfully, **When** the operator inspects stdout, **Then** every step boundary MUST be visible (e.g. `example: ▶ register-client`, `example: ✓ register-client`) so it is obvious which step a failure belongs to.

---

### User Story 2 - Pre-seeded demo secret available out of the box (Priority: P1)

The broker is a read-only surface — it has no write API and the on-disk format is encrypted under the dev AES-256 key. For the demo flow in US-1 to read a secret, a known value MUST already exist on the broker's persistent volume in the correct on-disk format. This MUST happen automatically as part of cluster bring-up so the operator never has to know or run anything about encryption, file layouts, or `kubectl exec`. The seed source-of-truth MUST live in a discoverable location (`examples/data/`) where contributors can read, modify, or add additional seeds for richer demos.

**Why this priority**: This is the unblocking dependency for US-1. Without seeded data the demo's secret-read step always returns 404 and the POC narrative collapses at the punchline.

**Independent Test**: After `make kind-up` completes successfully, the dev/kind overlay MUST have produced a completed Kubernetes Job whose execution placed at least one seed (default: `demo/example`) onto the broker's secrets volume in the broker's expected on-disk format, such that a direct broker read (US-1 step) succeeds. Verifiable by `kubectl get job` showing Complete, and an authorised broker read returning 200 with the expected value.

**Acceptance Scenarios**:

1. **Given** a fresh `make kind-up` run, **When** `kind-wait` reports ordered readiness, **Then** a seed Job MUST have run to completion (Job condition `Complete=True`) and the broker MUST be able to serve at least the `demo/example` secret to an authorised caller.
2. **Given** an operator wants to add another seed value, **When** they edit `examples/data/seeds.yaml` (or equivalent) and re-run `make kind-deploy-stack`, **Then** the seed Job MUST re-run, the new value MUST become readable through the broker, and existing seeds MUST remain readable.
3. **Given** the seeded values are written using the broker's encrypted on-disk format, **When** an operator inspects the underlying files directly, **Then** the files MUST NOT expose the plaintext value (encrypted-at-rest property must be preserved — the seeding path MUST exercise the same encryption envelope the broker reads, not a parallel implementation).
4. **Given** the seed Job is restarted on an already-seeded volume, **When** it executes, **Then** it MUST be idempotent — completion succeeds and previously-seeded values remain valid/readable (overwrite is acceptable; corruption is not).

---

### User Story 3 - Documented demo flow that actually works (Priority: P1)

A reader following `docs/kind.md` §4 today encounters API mismatches: the documented JSON payload uses `name` where the implementation requires `displayName`, and the documented `POST /v1/path-rules` route does not exist (path rules are nested under a client). These copy-paste errors break the very first impression of the POC. The published runbook MUST match the implementation exactly, and the demo script (US-1) MUST be the single source of truth — i.e. the doc steps and the script steps MUST stay in lockstep.

**Why this priority**: The docs are the front door. A demo where the first three commands return 400/404 destroys credibility regardless of how well the underlying system works. Co-pinned priority with US-1 because the doc IS the human-facing equivalent of the script.

**Independent Test**: Copy each curl block from the updated `docs/kind.md` §4 verbatim into a shell against an active port-forwarded cluster. Every command MUST return a 2xx with the expected shape, in the documented order, without modification.

**Acceptance Scenarios**:

1. **Given** the updated `docs/kind.md` §4 and a healthy Kind cluster with port-forwards active, **When** the reader copy-pastes each curl block in order, **Then** each command MUST return a 2xx response and the final secret-read MUST return the seeded `demo/example` value.
2. **Given** the demo script `kind/scripts/example.sh` exists, **When** the reader inspects `docs/kind.md` §4, **Then** the doc MUST cross-reference the script as the canonical executable form (and the script MUST cross-reference the doc as the explanatory form), so future readers always have one source of truth and one source of explanation.
3. **Given** any future API rename or route change, **When** the spec gate runs, **Then** any drift between the doc curl blocks and the script MUST be detectable (the script is the authoritative implementation — the doc references must be reviewed alongside any API change).

---

### User Story 4 - Background-friendly port-forward variant (Priority: P2)

For a recorded demo, a scripted CI smoke, or an unattended POC sandbox, the existing supervised foreground port-forward target requires a second terminal and an interactive Ctrl-C. Operators MUST have an alternative that backgrounds the four `kubectl port-forward` children, returns control to the shell after readiness, and can be cleanly torn down by a companion stop target. The existing foreground supervisor MUST stay untouched as the interactive default.

**Why this priority**: P2 because US-1 + US-2 + US-3 deliver a working POC even with manual port-forward management. The background variant elevates the experience from "works" to "scriptable", but it is not on the critical path.

**Independent Test**: With a healthy Kind cluster, running the background target MUST start the four port-forwards, validate `/healthz` 2xx on each within a small timeout, and exit zero leaving the children alive. Running the stop target MUST terminate all four children, leave no orphan processes bound to host ports, and exit zero. Verifiable by `lsof -i :8080-8088,8081,8082,8088` before and after.

**Acceptance Scenarios**:

1. **Given** a healthy Kind cluster, **When** the operator invokes the background port-forward target, **Then** it MUST start four `kubectl port-forward` children, confirm each forwarded port answers `/healthz` with 2xx within a bounded timeout, and return control to the shell with exit 0.
2. **Given** background port-forwards are active, **When** the operator invokes the stop target, **Then** all four children MUST be terminated, the recorded PID/log artifacts MUST be cleaned up, and the host ports MUST no longer be bound — verifiable in one command.
3. **Given** the operator invokes `make kind-example` (US-1), **When** the example target executes, **Then** it MUST NOT implicitly start or stop port-forwards — it MUST assume they are already running and fail fast with a clear diagnostic if they are not.
4. **Given** the interactive operator wants the original Ctrl-C-cleanup behaviour, **When** they invoke the existing foreground port-forward target, **Then** its behaviour MUST be unchanged from the prior release (no regression to the foreground path).
5. **Given** background port-forward children die unexpectedly between start and stop, **When** the operator invokes the stop target, **Then** it MUST handle the missing PIDs gracefully (idempotent, exit 0) rather than erroring on a dead PID.

---

### Edge Cases

- **Port already bound by another process** on 8080/8081/8082/8088 (common when another local stack is running): the background port-forward target MUST surface the conflict explicitly rather than silently failing the readiness probe.
- **`jq` missing on the host**: `kind-example` depends on `jq`. The Kind preflight MUST be extended to fail fast with an install hint if `jq` is absent, rather than producing a confusing JSON-parse error mid-demo.
- **Demo run against a stale cluster** where the seed Job ran against an older `examples/data/seeds.yaml`: the script MUST give a clear error when the expected seed is missing, distinguishing "secret missing" from "auth denied" (per US-1 acceptance #3).
- **Seed Job races broker startup**: if the broker pod restarts mid-seeding, the seed Job MUST still converge (idempotent retry) without leaving the volume in a half-written state the broker cannot decrypt.
- **Encryption key rotation**: if a contributor regenerates the dev AES-256 key, previously-seeded files become unreadable. The seeding Job MUST overwrite on re-run so re-applying the overlay restores a working state.
- **Operator runs `make kind-example` while port-forwards are bound to the wrong cluster** (e.g. `astra-harbor` already had forwards): the script MUST validate it is talking to the agentkeeper stack (e.g. probe `/healthz` and confirm response shape) before issuing mutating calls.
- **macOS Docker Desktop under-provisioned**: bring-up may crashloop with no clear pointer to memory pressure. The runbook MUST flag the 4 GiB minimum prominently for macOS users.

## Requirements *(mandatory)*

### Functional Requirements

#### Demo orchestration (US-1, US-3)

- **FR-001**: The repository MUST provide a single executable artifact (`kind/scripts/example.sh`) and a single Make target (`make kind-example`) that, against a healthy port-forwarded Kind stack, drive the full registration → role/path-rule → credentials → session → secret-read → audit-verify flow end-to-end.
- **FR-002**: The example script MUST emit one progress line per step using the same `▶`/`✓`/`✗` convention as the existing `make kind-up` target so the visual UX is consistent.
- **FR-003**: The example script MUST fail fast (≤5 seconds) if any of the four port-forwarded `/healthz` endpoints is unreachable, with a single-line diagnostic naming the missing endpoint and pointing the operator at the foreground or background port-forward target.
- **FR-004**: The example script MUST exit non-zero on the first failing step, with a diagnostic that names the step and prints the offending response body (truncated to a sensible bound) for fast triage.
- **FR-005**: The example script MUST be idempotent across reruns against the same cluster — re-running it MUST either reuse existing client/role/path-rule state or produce fresh state, but MUST NOT leave the cluster in a half-configured state that breaks subsequent runs.
- **FR-006**: The example script MUST use only the documented HTTP API surface — no `kubectl exec`, no direct PVC manipulation, no service-internal endpoints.
- **FR-007**: `docs/kind.md` §4 MUST be updated so every curl block matches the implementation exactly (field names, route paths, request/response shapes) and MUST cross-reference `kind/scripts/example.sh` as the canonical executable form.
- **FR-008**: `kind/scripts/example.sh` MUST cross-reference `docs/kind.md` §4 as the explanatory form so any reader landing on either artifact discovers the other.

#### Seed Job (US-2)

- **FR-010**: The dev/kind aggregation overlay MUST include a Kubernetes Job (the "seed Job") that runs to completion as part of `make kind-up` and writes one or more pre-defined secrets onto the broker's secrets volume in the broker's expected on-disk format (encrypted-at-rest under the dev AES-256 key).
- **FR-011**: The seed Job MUST source its seed list from human-readable spec files under `examples/data/` (so contributors can read, edit, and add seeds without touching kustomize or Go code).
- **FR-012**: The seed Job MUST use the production secret-write code path of the existing `secret` package so the on-disk format CANNOT drift from what the broker expects. A parallel/duplicate implementation of the encryption envelope is explicitly forbidden.
- **FR-013**: The seed Job MUST ship as a dedicated container image (built and loaded into Kind by the existing `make kind-build` / `make kind-load` pipeline) so the production broker image is not polluted with demo-only tooling.
- **FR-014**: The default `examples/data/` seed set MUST include at least one secret addressable at the logical path `demo/example` so US-1 has a guaranteed read target.
- **FR-015**: The seed Job MUST be re-runnable: applying the overlay against an already-seeded volume MUST converge (overwrite is acceptable; partial-write corruption is forbidden) and MUST exit `Complete` (not `Failed`).
- **FR-016**: The seed Job and all its supporting resources MUST carry the `agentkeeper.io/dev-only: "true"` label so the existing production/DEV separation contract (FR-042 of feature 010) continues to hold.
- **FR-017**: `make kind-wait` MUST treat seed Job completion as part of ordered readiness — `kind-up` MUST NOT report success until the seed Job has reached `Complete=True`.
- **FR-018**: The seed Job MUST surface a clear diagnostic (in pod logs and reflected by `kind-wait`'s diagnostic block) if the encryption key Secret is missing or invalid, so contributors can recover without trawling Go stack traces.

#### Background port-forward (US-4)

- **FR-020**: The repository MUST provide a background port-forward target (`make kind-port-forward-bg`) that starts the same four service forwards as the existing foreground supervisor, returns control to the shell after each forwarded `/healthz` answers 2xx within a bounded timeout, and exits zero.
- **FR-021**: The background target MUST record child PIDs and per-child log paths in a well-known workspace-local location so the companion stop target can reap them deterministically.
- **FR-022**: The repository MUST provide a companion stop target (`make kind-port-forward-stop`) that terminates the four background children, removes the bookkeeping artifacts, and exits zero. The stop target MUST be idempotent — running it when no background forwards exist MUST exit zero with a clear no-op message.
- **FR-023**: The background target MUST fail fast and clean up partial state if any of the four host ports is already bound at start time.
- **FR-024**: The existing foreground supervisor (`make kind-port-forward`) MUST remain unchanged in behaviour — its interactive Ctrl-C cleanup, its progress lines, and its exit semantics MUST NOT regress.
- **FR-025**: `make kind-example` MUST NOT implicitly invoke either port-forward target — it MUST assume forwards are already active and fail fast (per FR-003) if not. Composition is the operator's choice.

#### Preflight & dependencies

- **FR-030**: The existing `kind/scripts/preflight.sh` MUST be extended to verify the presence of `jq` (required by the example script) and fail with a single-line install hint if absent.
- **FR-031**: `docs/kind.md` §1 (Prerequisites) MUST be updated to list `jq` alongside the existing tool list, and MUST add a prominent macOS-specific note recommending Docker Desktop ≥ 4 GiB allocated memory.

#### Scope

- **FR-040**: All work in this feature MUST target `PROVIDER=file` only. The `PROVIDER=openbao` path remains hard-stopped per the existing 010 feature contract. The new artifacts MUST NOT introduce any OpenBao-conditional code paths.

### Key Entities

- **Demo client**: The logical caller registered by the example script. Has a `displayName`, an `id`, an active status, an assigned role, and a path-rule granting read access under `/demo/*`. Ephemeral — exists for the demo run.
- **Demo session**: A short-lived bearer token minted for the demo client. Used as the broker authorisation context for the secret read.
- **Seed entry**: A `(logical path, value)` pair declared in `examples/data/`. Written by the seed Job into the broker's encrypted on-disk format. The default entry is `(demo/example, <opaque demo value>)`.
- **Background port-forward bookkeeping**: A workspace-local record (PID list + per-child log paths) that allows the stop target to deterministically reap children started by the background target.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: A reviewer who has just cloned the repo and finished `make kind-up` + active port-forwards can run `make kind-example` and see a green end-to-end success message in under 30 seconds, with zero manual edits to any file or any prior knowledge of the API surface.
- **SC-002**: Every curl block in the updated `docs/kind.md` §4, executed verbatim in order against a healthy port-forwarded cluster, returns a 2xx response — verifiable by a single reviewer running through the doc top-to-bottom and reporting "all green".
- **SC-003**: A fresh `make kind-up` always produces a broker capable of serving the default seed entry to an authorised caller — i.e. the seed Job's `Complete=True` rate across ten consecutive cold bring-ups on a 4 GiB Docker Desktop is 10/10.
- **SC-004**: A direct inspection of any seeded file on the broker's secrets volume does NOT reveal the plaintext value (encrypted-at-rest property preserved end-to-end through the seeding path).
- **SC-005**: `make kind-port-forward-bg` followed by `make kind-port-forward-stop` leaves the host with zero orphan `kubectl port-forward` processes bound to the demo ports — verifiable by `lsof` before/after.
- **SC-006**: The existing foreground `make kind-port-forward` target's behaviour, output, and Ctrl-C cleanup are unchanged — verifiable by the existing system tests (`tests/system/kind/`) continuing to pass without modification.
- **SC-007**: A first-time POC viewer reaches a working demonstration (cluster up → port-forward up → green example run) in under 15 minutes from a clean clone, on a 4 GiB Docker Desktop, with no Go knowledge required.

## Assumptions

- The host meets the existing `make kind-up` resource budget published in `docs/kind.md` §1 (4 GiB RAM free, 10 GiB disk, 2 cores) and Docker Desktop is configured accordingly.
- The contributor has run `make tools` once so the workspace-local pinned toolchain (`kustomize`, `goimports`, etc.) is available; `make kind-example` does not need any of these but `make kind-up` does.
- The dev/kind overlay's encryption-key Secret (`secret-broker-encryption-key`) remains the source of the AES-256 key the seed Job uses; rotating that key requires re-running the overlay (and therefore the seed Job).
- The broker's secrets PVC uses ReadWriteOnce semantics; on a single-node Kind cluster the seed Job and the broker Deployment can both mount it because they are co-located on the same node.
- `jq` is acceptable as a host dependency. The contributor surface already requires `kind`, `kubectl`, `bash 4+`, `docker`, and `make`; adding `jq` is a marginal increase.
- The default seed value placed at `demo/example` is opaque demo content — it is not a sensitive value, but the encryption path is still exercised so the demo proves the encryption envelope works end-to-end.
- `OpenBao` follow-up work (AGE-7) is explicitly out of scope; this feature consciously narrows to the file provider so the POC story can ship.
- The audit-verification step in the example script consumes the existing central auditor HTTP API exposed on `:8088`; no new auditor query endpoints are introduced by this feature.
