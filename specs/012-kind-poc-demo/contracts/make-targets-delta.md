# Contract: Make-target delta vs. feature 010

**Feature**: 012-kind-poc-demo
**Baseline**: `specs/010-kind-up-dev/contracts/make-target-contract.md`

This document specifies only the **additions** and **touches** to the existing twelve `kind-*` targets. Unchanged targets retain their existing contract verbatim.

---

## New targets

### `make kind-example`

**Purpose**: One-command end-to-end demo orchestrator (US-1).

**Preconditions**:
- Healthy Kind cluster (`make kind-status` returns 0).
- Port-forwards active on `${KIND_PORT_BROKER:-8080}`, `${KIND_PORT_ADMIN:-8081}`, `${KIND_PORT_SESSION:-8082}`, `${KIND_PORT_AUDITOR:-8088}` (either `make kind-port-forward` or `make kind-port-forward-bg`).
- Default seed entry `demo/example` exists (created by the seed Job during `make kind-up`).
- `jq` available on PATH (enforced by `preflight.sh`).

**Behaviour**: Invokes `bash kind/scripts/example.sh` with the four `KIND_PORT_*` env vars. The script drives the six-step demo flow detailed in `contracts/example-script.md`.

**Exit codes**:
- `0` — Full flow succeeded.
- `1` — One of the six steps failed; stderr names the failing step and prints the offending response body (truncated to 1 KiB).
- `2` — Preconditions not met (port-forward unreachable, `jq` missing, etc.).

**Idempotency**: Yes — re-runnable. Each invocation creates fresh client/role/credential/session resources; the seeded secret is unchanged.

**Stdout format**: One line per step boundary using the existing `▶`/`✓`/`✗` convention. Final line on success: `kind-example: ✓ all steps complete (<duration_ms>ms)`.

**Auto port-forward**: NONE. The target MUST NOT implicitly start or stop port-forwards (FR-025). Operator composes the two targets manually.

---

### `make kind-port-forward-bg`

**Purpose**: Background variant of `kind-port-forward` (US-4).

**Preconditions**: Healthy Kind cluster.

**Behaviour**: Invokes `bash kind/scripts/port-forward-bg.sh`. The script:
1. Refuses to start if `.cache/kind/port-forward/pids` exists (exit 1, error message points at `kind-port-forward-stop`).
2. Refuses to start if any of the four host ports is already bound (exit 1, names the conflicting port).
3. Creates `.cache/kind/port-forward/{pids,logs/}`.
4. Starts four `kubectl port-forward` children in the background, redirecting each child's stdout/stderr to `.cache/kind/port-forward/logs/<svc>.log`.
5. Records each child PID in `.cache/kind/port-forward/pids`.
6. Polls each forwarded `/healthz` until 2xx (timeout: 10 s total, 250 ms inter-poll).
7. On full readiness, exits 0 with a single summary line.
8. On any failure, kills any started children, removes `.cache/kind/port-forward/`, exits non-zero with diagnostic.

**Exit codes**:
- `0` — All four forwards bound and `/healthz` returning 2xx within the timeout.
- `1` — Pre-existing `pids` file (already running) OR port collision OR `/healthz` timeout. Diagnostic line names the cause.

**Idempotency**: Not idempotent (refuses to double-start). Use `kind-port-forward-stop` first.

**Stdout format**:
```text
kind-port-forward-bg: ▶ secret-broker   :8080 -> agentkeeper/secret-broker:8080
kind-port-forward-bg: ▶ client-admin    :8081 -> agentkeeper/client-admin:8081
kind-port-forward-bg: ▶ session-manager :8082 -> agentkeeper/session-manager:8082
kind-port-forward-bg: ▶ client-auditor  :8088 -> agentkeeper/client-auditor:8088
kind-port-forward-bg: ✓ all four /healthz returned 2xx (PIDs: 12345,12346,12347,12348)
```

---

### `make kind-port-forward-stop`

**Purpose**: Companion stop target for `kind-port-forward-bg` (US-4).

**Behaviour**: Invokes `bash kind/scripts/port-forward-stop.sh`. The script:
1. If `.cache/kind/port-forward/pids` does not exist, prints `kind-port-forward-stop: no background forwards running, no-op` and exits 0.
2. Reads PIDs from `.cache/kind/port-forward/pids`.
3. For each PID: send `SIGTERM`; after 300 ms, send `SIGKILL` if still alive; never error on dead PIDs.
4. Removes `.cache/kind/port-forward/` entirely.
5. Exits 0.

**Exit codes**:
- `0` — Always (idempotent).

**Stdout format**:
```text
kind-port-forward-stop: ▶ terminating PIDs 12345,12346,12347,12348
kind-port-forward-stop: ✓ all forwards stopped, .cache/kind/port-forward/ removed
```

or, when no forwards are running:

```text
kind-port-forward-stop: no background forwards running, no-op
```

---

## Touched targets

### `make kind-build` (TOUCHED — additive)

**Delta**: Add a fifth `docker-build-seeder` step that builds the `secret-broker-seeder:latest` (working name `secret-seeder:latest`) image after the existing four. Progress line follows the same `kind-build: building <image>:latest` pattern.

**Exit codes**: Unchanged.

### `make kind-load` (TOUCHED — additive)

**Delta**: Add a fifth `kind load docker-image secret-seeder:latest --name $(KIND_CLUSTER_NAME)` step after the existing four. Progress line follows the same pattern.

**Exit codes**: Unchanged.

### `make kind-wait` (TOUCHED — additive)

**Delta**: Add a sixth ordered-readiness step after the existing five service-readiness checks. The new step:
- Runs `kubectl wait --for=condition=complete --timeout=60s job/secret-seeder -n $(KB_NAMESPACE)`.
- On failure, the diagnostic block uses `reason: seed-job-failed` with `next: kubectl --context kind-$(KIND_CLUSTER_NAME) -n $(KB_NAMESPACE) logs job/secret-seeder`.
- A new diagnostic class entry MUST appear in the `docs/kind.md` §6 troubleshooting matrix.

**Exit codes**: Unchanged (still 0 on full readiness, non-zero on any step failure).

### `kind/scripts/preflight.sh` (TOUCHED — additive)

**Delta**: New `check_jq` function called after `check_kubectl`. Emits per-OS install hint on missing `jq`. Exit code 127 on missing (matches existing `require_cmd` convention).

### `make kind-port-forward` (UNCHANGED — explicit no-regression)

The existing foreground supervisor MUST behave identically to its pre-feature contract. Verified by the existing system test suite in `tests/system/kind/` continuing to pass without modification (FR-024, SC-006).

---

## Unchanged targets

`make kind-create`, `make kind-load-infra`, `make kind-deploy-platform`, `make kind-deploy-stack`, `make kind-up-kustomize`, `make kind-up` (composition unchanged — the new sub-targets are reached via the touched `kind-build` / `kind-load` / `kind-wait`), `make kind-down`, `make kind-status`, `make test-kind` retain their existing contracts.

---

## Diagnostic format compliance

All new targets MUST follow the diagnostic format pinned in `specs/010-kind-up-dev/contracts/make-target-contract.md` § "Diagnostic Format":

```text
<target>: <kind>/<name> failed <stage> in namespace <namespace>
          reason: <root-cause-class>
          next:   <suggested kubectl command>
```

This applies to `kind-example` step failures, `kind-port-forward-bg` start failures, and the new `seed-job-failed` diagnostic class emitted by `kind-wait`.
