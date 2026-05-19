# Phase 0 Research: Kind POC Demo Experience

**Feature**: 012-kind-poc-demo
**Date**: 2026-05-19
**Status**: Complete — all NEEDS CLARIFICATION items resolved

## Scope

The spec is decision-complete (zero NEEDS CLARIFICATION markers). This research phase resolves the eight non-spec design questions surfaced during gap analysis and plan authoring, all of which involve implementation choices that affect contract shape downstream.

---

## R1. PVC concurrency for Job + Deployment co-mount

**Question**: The dev/kind overlay uses Kind's default `standard` StorageClass which provisions RWO PVCs. Can a Kubernetes Job (the seeder) and a Deployment (the broker) both mount the same `secret-broker-secrets` PVC?

**Decision**: Yes — co-mount on a single-node Kind cluster is safe with no manifest changes. The seed Job will mount the existing `secret-broker-secrets` PVC with `readOnly: false`; the broker continues to mount it `readOnly: true`.

**Rationale**: RWO (ReadWriteOnce) semantics in Kubernetes are *per-node*, not per-pod. Multiple pods on the same node can mount the same PVC simultaneously — the kubelet performs the volume attachment once. Kind is single-node by spec (`kind/cluster.yaml`), so the constraint is satisfied by construction. The broker pod is read-only at the filesystem level, but the *PV* is read-write at the node level, so the Job can still write.

**Alternatives considered**:
- ReadWriteMany (RWX) PVC: would require an NFS / hostPath provisioner; massive infra complexity for a demo win — rejected.
- Separate PVC for seeds + symlinks: rejected; introduces a parallel storage path the broker doesn't know about.
- Init-container on the broker pod: rejected; couples Job lifecycle to broker lifecycle and complicates re-seeding.

**Reference**: Kubernetes docs — [Persistent Volumes / Access Modes](https://kubernetes.io/docs/concepts/storage/persistent-volumes/#access-modes) (RWO = "the volume can be mounted as read-write by a single node").

---

## R2. Seeder location in the repo

**Question**: Should the seeder binary live at `cmd/secret-seeder/` (canonical convention) or `examples/data/cmd/seed/` (co-located with the seed data)?

**Decision**: `cmd/secret-seeder/main.go`. The seed *data* lives in `examples/data/seeds.yaml`.

**Rationale**:
- The existing `cmd/` directory is the discovery surface for all binaries; consistency wins over locality.
- Existing tooling (`Makefile` `docker-build-*` pattern, `Dockerfile` multi-stage `--target` pattern) trivially extends to `cmd/secret-seeder`.
- Co-locating *code* with *data* would create a precedent where every demo asset gets its own `cmd/` subtree — sprawl risk.

**Alternatives considered**:
- `examples/data/cmd/seed/main.go`: rejected (sprawl + breaks build convention).
- Inline the logic inside `cmd/secret-broker` behind a `--seed-only` flag: rejected (FR-013: production broker image must not gain demo-only tooling).

---

## R3. Seed YAML schema

**Question**: What is the minimal schema for `examples/data/seeds.yaml`?

**Decision**:

```yaml
seeds:
  - path: demo/example
    value: "hello from the POC demo"
  - path: demo/json-example
    value_base64: "eyJ0eXBlIjoiZGVtbyJ9"   # {"type":"demo"}
```

**Schema rules**:
- Top-level `seeds:` list (required, non-empty).
- Each entry: `path` (required, string, must satisfy `pkg/secret.ValidName`) + exactly one of `value` (UTF-8 string) or `value_base64` (base64-encoded bytes for binary values).
- Mutual exclusion of `value` / `value_base64` enforced by seeder config validator; both-set or neither-set = config error (exit 64).

**Rationale**: Mirrors the broker's logical-name model. `value` covers the common demo case; `value_base64` preserves the ability to seed binary content without YAML escaping pain. No metadata fields (TTL, owner, etc.) — the broker doesn't have them either.

**Alternatives considered**:
- One-key-per-secret flat map (`secrets: { "demo/example": "..." }`): rejected because it conflates path and value semantics and prevents future per-entry fields.
- JSON Lines (one JSON object per line): rejected because YAML is more reviewer-friendly for demo data.

---

## R4. Background port-forward bookkeeping location

**Question**: Where do the background PIDs and per-child logs live?

**Decision**: `.cache/kind/port-forward/` (workspace-local, gitignored):
- `.cache/kind/port-forward/pids` — newline-separated `<svc>:<pid>` lines.
- `.cache/kind/port-forward/logs/<svc>.log` — one log file per child.

**Rationale**:
- Mirrors the existing `.cache/tools/bin/` convention for workspace-local state.
- Survives a shell `cd` (absolute paths inside scripts via `$(git rev-parse --show-toplevel)`).
- One artifact location to clean: `make kind-port-forward-stop` removes the entire `.cache/kind/port-forward/` directory after reaping.
- `.cache/` is already in `.gitignore` (via `make clean` removing it).

**Alternatives considered**:
- `/tmp/agentkeeper-kind/`: rejected — non-workspace state; survives across repos; harder to clean.
- `$XDG_RUNTIME_DIR/agentkeeper/`: rejected — macOS doesn't set `XDG_RUNTIME_DIR` reliably.

---

## R5. Seeder Docker base image

**Question**: `FROM scratch`, `FROM alpine`, or `FROM` the existing runtime stage?

**Decision**: `FROM scratch` matching the existing service runtime stages exactly. CGO disabled, static binary, non-root UID 65534 (same as broker).

**Rationale**: Consistency with the existing four service images. No shell is needed in the seeder — it reads YAML, writes encrypted files, exits. Smaller attack surface, smaller image.

**Alternatives considered**:
- `FROM alpine` (for `sh` debugging): rejected; the seeder's structured logs are the debugging surface.
- Reuse `client-auditor` image with custom command: rejected; couples unrelated lifecycles + violates layer boundaries.

---

## R6. Seed Job completion gate in `kind-wait`

**Question**: How does `kind/scripts/wait.sh` detect that the seed Job has completed before declaring `kind-up` healthy?

**Decision**: Add a new ordered-readiness step after the existing five service-readiness steps:

```bash
kubectl --context "kind-${KIND_CLUSTER_NAME}" -n "${KB_NAMESPACE}" \
  wait --for=condition=complete --timeout=60s job/secret-seeder
```

If the Job has condition `Failed=True` instead of `Complete=True`, emit a `seed-job-failed` diagnostic class with `next:` pointing at `kubectl logs job/secret-seeder` (added to the existing diagnostic matrix in `docs/kind.md` §6).

**Rationale**: The Job MUST complete before the demo path is meaningful. Gating it inside `kind-wait` means `make kind-up` exit-0 implies "demo-ready" — no separate seeding step the operator could forget.

**Alternatives considered**:
- Post-`kind-up` separate `make kind-seed` target: rejected; couples the operator to an extra command and creates a "ran kind-up but forgot to seed" failure mode.
- Init-container in the broker pod: rejected (R1 alternatives).

---

## R7. Idempotency strategy for re-runs

**Question**: When `make kind-deploy-stack` re-runs the seed Job against an already-seeded PVC, should the seeder overwrite, skip-if-present, or fail?

**Decision**: Overwrite-by-default. Every seeder run writes every entry from `seeds.yaml` unconditionally.

**Rationale**:
- `pkg/secret.FileProvider.Write` already implements atomic write-then-rename, so overwrite is safe.
- Simpler operator mental model: "re-run = re-seed" matches the kustomize "re-apply = re-converge" pattern.
- Matches FR-015 (re-runnable, converges) and the encryption-key-rotation edge case in the spec (re-seed restores readability after key change).

**Alternatives considered**:
- Skip-if-present: rejected; doesn't recover from key-rotation or value-edit cases.
- Fail-if-present: rejected; turns the second `make kind-up` into a manual cleanup task.

**Behaviour on partial failure**: If the seeder processes N entries and fails on entry M (M<N), the seeder exits non-zero immediately. The Job marks `Failed=True`. Previously-written entries remain intact (`pkg/secret` atomic write guarantees no torn files). Re-running the Job retries from the top.

---

## R8. `jq` install hint in preflight

**Question**: How does `kind/scripts/preflight.sh` report a missing `jq` per-OS?

**Decision**: Single check at preflight that prints a per-OS install hint based on `uname -s`:

```text
kind: jq not found
      install: macOS → brew install jq
               Debian/Ubuntu → sudo apt-get install jq
               Fedora/RHEL → sudo dnf install jq
               Arch → sudo pacman -S jq
```

Exit code 127 (matches the existing `require_cmd` contract in `kind/scripts/lib.sh`).

**Rationale**: Mirrors the existing per-tool check style. Preflight is the right gate — it runs before any state-changing step, so a missing `jq` fails before `make kind-up` builds images.

**Alternatives considered**:
- Bundle `jq` in `.cache/tools/bin/`: rejected; `jq` is C-built and not `go install`-able. Would require platform-specific binaries and signing.
- Detect at script runtime inside `example.sh`: rejected; we want fail-fast at preflight per the existing contract.

---

## Cross-cutting Decisions

### Logging shape for the seeder

Use the existing `zap` JSON encoder (matches all other services). Emit:
- `seed.start` at boot with `seeds_count`, `base_dir`, `key_file` fields.
- `seed.write.success` per entry with `path` field (NEVER `value`).
- `seed.write.failure` per entry with `path` + `error` fields; seeder exits non-zero on first failure.
- `seed.complete` at exit with `entries_written` count.

### Audit emission from the seeder

**Decision**: The seeder does NOT emit audit events (file-sink or HTTP).

**Rationale**: Audit events represent operational behaviour against the broker. The seeder is a deployment-time provisioning tool, not a runtime caller. It runs as a Job, not a service, and seeding is not a user-visible operation. Adding audit emission here would dilute the audit signal and require either mounting the audit PVC (creating cross-coupling) or wiring an HTTP sink (creating a startup-order dependency on the auditor).

**Visibility instead**: structured `zap` logs surface via `kubectl logs job/secret-seeder`. That is the documented diagnostic path (R6).

### Concurrency model

The seeder is single-threaded — it processes entries sequentially. Demo seed lists are ≤10 entries; parallelism would add complexity without measurable benefit and would complicate error-on-first-failure semantics.
