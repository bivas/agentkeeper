# Data Model: Kind POC Demo Experience

**Feature**: 012-kind-poc-demo
**Date**: 2026-05-19

This feature introduces no database schema, no API resource, and no persistent runtime state. The "data model" is a set of small in-memory and on-disk artifacts that the seeder binary, the example script, and the background port-forward toolchain manipulate.

---

## 1. SeedSpec (in-memory, parsed from `examples/data/seeds.yaml`)

The top-level YAML document the seeder loads at boot.

**Fields**:
| Field | Type | Required | Description |
|---|---|---|---|
| `seeds` | list of `SeedEntry` | yes (non-empty) | The ordered list of secrets to write. Order is the write order. |

**Validation**:
- `seeds` must be non-empty (error: `EMPTY_SEED_LIST`).
- No duplicate `path` values across entries (error: `DUPLICATE_PATH: <path>`).

---

## 2. SeedEntry (in-memory, list item of `SeedSpec.seeds`)

One secret to write to the broker's PVC.

**Fields**:
| Field | Type | Required | Description |
|---|---|---|---|
| `path` | string | yes | Logical secret name (e.g. `demo/example`). MUST satisfy `pkg/secret.ValidName`. |
| `value` | string | conditional | UTF-8 string value. Mutually exclusive with `value_base64`. |
| `value_base64` | string | conditional | Base64-encoded raw bytes. Mutually exclusive with `value`. |

**Validation rules**:
- Exactly one of `value` / `value_base64` MUST be set (errors: `MISSING_VALUE: <path>` or `BOTH_VALUES: <path>`).
- `value_base64` MUST decode cleanly (error: `INVALID_BASE64: <path>: <decode error>`).
- `path` MUST pass the existing `pkg/secret` name validator (error: `INVALID_PATH: <path>: <validator reason>`).
- Decoded value size MUST be ≤ 64 KiB (error: `VALUE_TOO_LARGE: <path>: <size>`). Demo cap; prevents accidental large-blob seeding.

**State transitions**: None. Entries are immutable once parsed.

---

## 3. SeederConfig (in-memory, derived from CLI flags + env)

The seeder binary's runtime configuration.

**Fields**:
| Field | Type | Required | Default | Source |
|---|---|---|---|---|
| `BaseDir` | string | yes | none | `--base-dir` flag or `AGENTKEEPER_SEEDER_BASE_DIR` env |
| `EncryptionKeyFile` | string | yes | none | `--encryption-key-file` flag or `AGENTKEEPER_SEEDER_ENCRYPTION_KEY_FILE` env |
| `SeedsFile` | string | yes | `/etc/agentkeeper/seeds/seeds.yaml` | `--seeds-file` flag or `AGENTKEEPER_SEEDER_SEEDS_FILE` env |
| `LogLevel` | string | no | `info` | `--log-level` flag or `AGENTKEEPER_SEEDER_LOG_LEVEL` env |
| `LogEncoding` | string | no | `json` | `--log-encoding` flag or `AGENTKEEPER_SEEDER_LOG_ENCODING` env |

**Validation**:
- `BaseDir` MUST exist and be a directory (error: `BASE_DIR_INVALID`).
- `EncryptionKeyFile` MUST exist and be a regular file of exactly 32 bytes (error: `KEY_FILE_INVALID`).
- `SeedsFile` MUST exist and be a regular file (error: `SEEDS_FILE_MISSING`).
- `LogLevel` ∈ {`debug`, `info`, `warn`, `error`} (error: `INVALID_LOG_LEVEL`).
- `LogEncoding` ∈ {`json`, `console`} (error: `INVALID_LOG_ENCODING`).

---

## 4. JobRuntimeState (Kubernetes-managed; not authored by us)

The Kubernetes Job object lifecycle the seeder lives inside. We do not define this — Kubernetes does — but we observe and gate on it in `kind/scripts/wait.sh`.

**Conditions observed**:
| Condition | Meaning to `kind-wait` |
|---|---|
| `Complete=True` | Success. `kind-wait` proceeds past the seed step. |
| `Failed=True` | Failure. `kind-wait` emits `seed-job-failed` diagnostic and exits non-zero. |
| Neither set (timeout) | Treated as `seed-job-timeout`; same diagnostic family. |

**Reset semantics**: Re-applying the overlay (`make kind-deploy-stack`) deletes the prior Job (Kustomize behaviour with stable name) and creates a fresh one. The seeder then re-runs in overwrite mode (R7).

---

## 5. PortForwardBookkeeping (on-disk under `.cache/kind/port-forward/`)

State written by `kind/scripts/port-forward-bg.sh` and consumed by `kind/scripts/port-forward-stop.sh`.

**On-disk layout**:
```
.cache/kind/port-forward/
├── pids                       # newline-separated <svc>:<pid>
└── logs/
    ├── secret-broker.log
    ├── client-admin.log
    ├── session-manager.log
    └── client-auditor.log
```

**`pids` file format**:
```text
secret-broker:12345
client-admin:12346
session-manager:12347
client-auditor:12348
```

**Lifecycle**:
| Operation | Effect |
|---|---|
| `kind-port-forward-bg` start | Creates `.cache/kind/port-forward/`, starts four children, writes `pids`, polls `/healthz` on each, exits 0 on full readiness or non-zero on first failure (after cleaning up any partially-started children). |
| `kind-port-forward-stop` | Reads `pids`, sends `SIGTERM` then `SIGKILL` (300 ms apart) to each PID, removes `.cache/kind/port-forward/`. Idempotent. |
| Stale `pids` (process died) | `port-forward-stop` skips dead PIDs without erroring. |

**Concurrency rule**: At most one set of background port-forwards may exist at a time. Re-running `kind-port-forward-bg` while `pids` exists is an error (`PORT_FORWARD_ALREADY_RUNNING`) — operator must call `kind-port-forward-stop` first.

---

## 6. ExampleScriptState (in-memory, ephemeral)

State the `kind/scripts/example.sh` orchestrator holds across steps. Lives only in shell variables.

**Fields**:
| Field | Source step | Used by step | Type |
|---|---|---|---|
| `CLIENT_ID` | register-client | assign-role, grant-path-rule, mint-credentials | UUID string |
| `ROLE_ID` | create-role | assign-role | UUID string |
| `CREDENTIAL_SECRET` | mint-credentials | open-session | hex string |
| `SESSION_TOKEN` | open-session | read-secret, query-audit | hex string |
| `SECRET_PATH` | constant | read-secret | string (`demo/example`) |

**Persistence**: None. The script does no on-disk state — it is a pure orchestrator. Re-runs create fresh client/role/credential/session resources; existing demo clients persist (the script does not delete them). This is consistent with FR-005 (idempotent re-runs).

---

## Relationships

```text
examples/data/seeds.yaml  ── (mounted as) ──>  ConfigMap secret-seeder-seeds
                                                       │
                                                       ▼
            ┌──────────────────────────────────────────┐
            │           Job: secret-seeder             │
            │   ┌──────────────────────────────────┐   │
            │   │ container: secret-seeder:latest  │   │
            │   │   reads: SeedsFile               │   │
            │   │   writes: BaseDir (via           │   │
            │   │           pkg/secret.FileProvider)│   │
            │   └──────────────────────────────────┘   │
            │                                          │
            │   volumes:                               │
            │     - secret-broker-secrets (PVC, RW)    │
            │     - secret-broker-encryption-key (Secret)│
            │     - secret-seeder-seeds (ConfigMap, RO)│
            └──────────────────────────────────────────┘
                                  │
                                  ▼
              broker reads encrypted files from PVC

.cache/kind/port-forward/{pids,logs/} ── consumed by ──> kind-port-forward-stop
                                                                  ▲
                                                                  │
                                            kind-port-forward-bg writes here

ExampleScriptState (shell vars) ── flows through ──> 6 sequential curl calls
                                                       (no persistence)
```
