# Contract: `secret-seeder` CLI

**Binary**: `cmd/secret-seeder` (built as `secret-seeder:latest` Docker image, image-loaded into Kind)
**Owner**: Feature 012-kind-poc-demo
**Stability**: DEV-only artifact (carries `agentkeeper.io/dev-only: "true"` on the Job manifest).

## Synopsis

```text
secret-seeder \
    --base-dir <path> \
    --encryption-key-file <path> \
    [--seeds-file <path>] \
    [--log-level info|debug|warn|error] \
    [--log-encoding json|console]
```

All flags can be overridden via environment variables (prefix `AGENTKEEPER_SEEDER_`, suffix matches flag name uppercased with `-` → `_`). Example: `--base-dir` ↔ `AGENTKEEPER_SEEDER_BASE_DIR`.

## Behaviour

1. Loads and validates `SeederConfig` (see `data-model.md` §3).
2. Opens the seeds file, parses as `SeedSpec` (see `data-model.md` §1).
3. Initialises a `pkg/secret.FileProvider` using the supplied `BaseDir` and `EncryptionKeyFile` (encrypted mode mandatory — there is no plaintext fallback for the seeder).
4. For each entry in `SeedSpec.seeds`, in order, calls `FileProvider.Write(ctx, entry.path, value)`. The `value` is `entry.value` UTF-8 bytes when present, or the decoded `entry.value_base64` bytes.
5. Emits one `seed.write.success` log entry per successful write.
6. On any failure, emits a `seed.write.failure` log entry and exits immediately with a non-zero code (the Job condition becomes `Failed=True`).
7. On full success, emits a `seed.complete` log entry with the final count and exits 0.

## Exit codes

| Code | Meaning |
|---|---|
| 0 | All entries written successfully. |
| 64 | Invalid usage / invalid config (e.g. missing required flag, mutually-exclusive `value`/`value_base64`, `BASE_DIR_INVALID`, `KEY_FILE_INVALID`, `INVALID_LOG_LEVEL`). |
| 65 | Seeds file invalid (parse error, `EMPTY_SEED_LIST`, `DUPLICATE_PATH`, `INVALID_PATH`, `MISSING_VALUE`, `BOTH_VALUES`, `INVALID_BASE64`, `VALUE_TOO_LARGE`). |
| 70 | Write failure (encryption error, I/O error, codec failure). Logged as `seed.write.failure`. |
| 78 | Encryption key file present but unreadable (permissions / corruption). |

Exit codes deliberately follow `sysexits.h` conventions for consistency with the existing service binaries.

## Log shape

Structured JSON via `zap` (production encoder). All log entries include `ts`, `level`, `caller`, `msg`. Additional fields per event:

| Event (`msg`) | Level | Additional fields |
|---|---|---|
| `seed.start` | info | `seeds_count` (int), `base_dir` (string), `seeds_file` (string) |
| `seed.write.success` | info | `path` (string), `size_bytes` (int) |
| `seed.write.failure` | error | `path` (string), `error` (string) |
| `seed.complete` | info | `entries_written` (int), `duration_ms` (float) |

**Security invariant**: `value` content MUST NEVER appear in any log entry. Only the logical path, byte count, and error class are emitted. This is enforced by code review and by a unit test (`TestSeederNeverLogsValue` in `cmd/secret-seeder/main_test.go`).

## Concurrency

Single-threaded. Entries are processed sequentially. No parallelism. Rationale: demo seed lists are ≤10 entries; sequential processing simplifies first-failure semantics and is fast enough.

## Idempotency

Overwrite-by-default. Re-running the seeder against the same `BaseDir` writes every entry from `SeedsFile` unconditionally. `pkg/secret.FileProvider.Write` performs atomic write-then-rename internally, so partial writes are impossible.

## Required volume mounts (when run as the seed Job)

| Mount path | Source | Mode |
|---|---|---|
| `/var/lib/agentkeeper/secrets` | PVC `secret-broker-secrets` | rw |
| `/etc/agentkeeper/keys/encryption.key` | Secret `secret-broker-encryption-key` (key `encryption.key`) | ro |
| `/etc/agentkeeper/seeds/seeds.yaml` | ConfigMap `secret-seeder-seeds` (key `seeds.yaml`) | ro |

## Audit emission

None. See research.md §"Audit emission from the seeder" for rationale. Diagnostic surface is `kubectl logs job/secret-seeder`.

## Out-of-scope

- Deleting existing secrets (the seeder only writes; broker has no delete API; manual cleanup by overlay re-apply).
- Reading existing secrets (no read path; seeder is write-only).
- Encryption key rotation (out of feature scope; covered by an existing edge case — re-running the seeder restores readability after a key change).
- Multi-tenant separation (no concept of tenants in the file provider).
