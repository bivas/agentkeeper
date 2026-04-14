# Tasks: Secret Provider

**Input**: Design documents from `/specs/004-secret-provider/`
**Prerequisites**: plan.md (required), spec.md (required for user stories), research.md, data-model.md, contracts/go-api.md, quickstart.md

**Tests**: Tests are REQUIRED. Every user story MUST include unit or contract tests written
first and at least one system test in `tests/system/`.

**Organization**: Tasks are grouped by user story to enable independent implementation and testing of each story.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies)
- **[Story]**: Which user story this task belongs to (e.g., US1, US2, US3)
- Include exact file paths in descriptions

## Path Conventions

- **Library package**: `pkg/secret/` for domain types, interfaces, and implementation
- **System tests**: `tests/system/` alongside existing service system tests
- No `internal/` subdirectory — encapsulation via exported/unexported boundaries
- No HTTP transport, deployment manifests, or main.go — this is a library, not a service

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Package structure, domain types, interfaces, error sentinels, and logical name validation

- [x] T001 Create `pkg/secret/` package directory structure per implementation plan
- [x] T002 [P] Define `SecretValue` struct (Data []byte, Version string, Metadata map[string]string) and `HealthStatus` struct (Healthy bool, Reason string) in `pkg/secret/value.go`
- [x] T003 [P] Define domain error sentinel variables (`ErrNotFound`, `ErrPathTraversal`, `ErrInvalidName`, `ErrDecryptionFailed`, `ErrUnsupportedFormat`, `ErrCorruptedFile`, `ErrKeyFileInvalid`, `ErrBaseDirInaccessible`) in `pkg/secret/errors.go`
- [x] T004 [P] Define `SecretProvider` interface (Get, Name, Health) per contracts/go-api.md in `pkg/secret/provider.go`
- [x] T005 [P] Define `SecretWriter` interface (Put, Delete) per contracts/go-api.md in `pkg/secret/writer.go`
- [x] T006 [P] Define `AuditEmitter` interface (Emit) and `AuditEvent` struct (Action, ActorID, ActorType, TargetID, TargetType, Result, Metadata) in `pkg/secret/audit.go`
- [x] T007 Define logical name validation function signature (`ValidateName(name string) error`) with rules from data-model.md (non-empty, max 256 chars, allowed chars `[a-zA-Z0-9/_.-]`, no `..`, no leading/trailing `/`, no `//`) in `pkg/secret/name.go`
- [x] T008 Write failing unit tests for logical name validation (valid names, empty, too long, traversal `..`, leading slash, trailing slash, consecutive slashes, invalid chars, boundary lengths) in `pkg/secret/name_test.go`
- [x] T009 Implement `ValidateName()` to pass all name validation tests in `pkg/secret/name.go`

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Codec, file format, name resolver, audit adapter, OTel instrumentation, and provider constructor — all shared infrastructure that MUST be complete before any user story

**⚠️ CRITICAL**: No user story work can begin until this phase is complete

### File Format Helpers

- [x] T010 [P] Write failing unit tests for format read/write (version byte prefix, round-trip for `0x01` and `0x02`, zero-byte input, unrecognized version byte) in `pkg/secret/format_test.go`
- [x] T011 [P] Implement format version constants (`FormatVersionEncrypted = 0x01`, `FormatVersionBase64 = 0x02`) and `writeFormatted(version byte, payload []byte) []byte` / `readFormatted(data []byte) (byte, []byte, error)` helpers in `pkg/secret/format.go`

### Encrypted Codec

- [x] T012 [P] Define internal `Codec` interface (`Encode(plaintext []byte) ([]byte, error)`, `Decode(data []byte) ([]byte, error)`, `FormatVersion() byte`) in `pkg/secret/codec.go`
- [x] T013 Write failing unit tests for AES-256-GCM codec (round-trip with known key, decrypt with wrong key → `ErrDecryptionFailed`, decrypt truncated ciphertext → `ErrCorruptedFile`, decrypt empty payload → `ErrCorruptedFile`, nonce uniqueness across multiple encryptions) in `pkg/secret/codec_test.go`
- [x] T014 Implement `encryptedCodec` (validate 32-byte key at init, Encode: random 12-byte nonce + AES-256-GCM Seal, Decode: extract nonce + GCM Open, FormatVersion: `0x01`) in `pkg/secret/codec.go`

### Base64 Codec

- [x] T015 Write failing unit tests for base64 codec (round-trip, decode invalid base64 → explicit error, decode empty payload → `ErrCorruptedFile`) in `pkg/secret/codec_test.go`
- [x] T016 Implement `base64Codec` (Encode: standard base64, Decode: standard base64 with error wrapping, FormatVersion: `0x02`) in `pkg/secret/codec.go`

### Name Resolution

- [x] T017 [P] Define internal `NameResolver` interface (`Resolve(name string) (absolutePath string, error)`) in `pkg/secret/name_resolver.go`
- [x] T018 Write failing unit tests for `explicitMapResolver` (mapped name → correct path, unmapped name → `ErrNotFound`, mapped path outside base dir → `ErrPathTraversal`) in `pkg/secret/name_resolver_test.go`
- [x] T019 Implement `explicitMapResolver` (init: validate all configured paths within base dir; Resolve: lookup in map, join with base dir, validate containment) in `pkg/secret/name_resolver.go`
- [x] T020 Write failing unit tests for `conventionResolver` (simple name → `baseDir/name`, nested name `a/b/c` → `baseDir/a/b/c`, symlink escape → `ErrPathTraversal`, containment check pass/fail) in `pkg/secret/name_resolver_test.go`
- [x] T021 Implement `conventionResolver` (Resolve: join base dir + name, `filepath.EvalSymlinks`, validate resolved path within base dir) in `pkg/secret/name_resolver.go`

### Audit Adapter

- [x] T022 [P] Write failing unit tests for `auditAdapter` (successful emit, failed emit → warn logged + metric incremented, nil emitter passthrough) in `pkg/secret/audit_test.go`
- [x] T023 Implement `auditAdapter` wrapping `pkg/audit.Auditor` with best-effort delivery (Emit: construct `audit.Event`, call `Write()`, log failures at warn level, increment `secret_audit_emit_total` failure counter) in `pkg/secret/audit.go`

### OTel Instrumentation

- [x] T024 [P] Implement OTel metrics (`secret_read_total`, `secret_write_total`, `secret_delete_total`, `secret_read_duration_seconds`, `secret_write_duration_seconds`, `secret_audit_emit_total`, `secret_health_check_total`) and trace span helpers (`secret.read`, `secret.write`, `secret.delete`, `secret.health`) in `pkg/secret/otel.go`

### Constructor and Options

- [x] T025 Define functional options (`WithEncryptionKeyFile(path)`, `WithNameMappings(map[string]string)`, `WithAuditEmitter(AuditEmitter)`, `WithLogger(*zap.Logger)`, `WithMeterProvider(metric.MeterProvider)`, `WithTracerProvider(trace.TracerProvider)`) in `pkg/secret/options.go`
- [x] T026 Write failing constructor unit tests for `NewFileProvider()` (encrypted mode with valid key → encrypted codec, no key → base64 codec + warning logged, invalid key file size → `ErrKeyFileInvalid`, missing base dir → `ErrBaseDirInaccessible`, world-readable base dir → warning logged, explicit mappings → explicit resolver, no mappings → convention resolver) in `pkg/secret/provider_test.go`
- [x] T027 Implement `NewFileProvider(baseDir string, opts ...Option) (*FileProvider, error)` with `FileProvider` struct definition and initialization checks (validate base dir, log world-readable warning, load encryption key if configured, select codec, select resolver) in `pkg/secret/file_provider.go`

**Checkpoint**: Foundation ready — codecs, format helpers, name resolvers, audit adapter, OTel instrumentation, and provider constructor are implemented and tested. User story implementation can now begin.

---

## Phase 3: User Story 1 — Retrieve Secret by Logical Name (Priority: P1) 🎯 MVP

**Goal**: The core read path — a consumer requests a secret by logical name and receives the decrypted/decoded value.

**Independent Test**: Configure a provider with a base directory containing pre-written secret files, call `Get()` with a valid logical name, and verify the correct decrypted value is returned.

### Tests for User Story 1 ⚠️

> **NOTE: Write these tests FIRST, ensure they FAIL before implementation**

- [x] T028 [P] [US1] Write failing unit tests for `FileProvider.Get()` (read encrypted secret → correct value, read base64 secret → correct value, nonexistent secret → `ErrNotFound`, corrupted file → `ErrCorruptedFile`, zero-byte file → `ErrCorruptedFile`, unrecognized version byte → `ErrUnsupportedFormat`, audit event emitted on success and failure, OTel span created) in `pkg/secret/provider_test.go`
- [x] T029 [P] [US1] Create shared system test helpers (temp dir setup, 32-byte random key generation, `writeTestSecretFile` helper that uses codec directly to write properly formatted secret files, provider construction helpers) in `tests/system/secret_helpers_test.go`
- [x] T030 [P] [US1] Write failing US-1 system test: create encrypted provider → write secret file via helper → read by logical name → verify correct value; read nonexistent name → verify `ErrNotFound`; write corrupted file manually → read → verify explicit error; verify `secret.read` audit events emitted for all operations in `tests/system/us1_secret_read_test.go`

### Implementation for User Story 1

- [x] T031 [US1] Implement `FileProvider.Get()` — validate logical name → resolve name to path via NameResolver → `os.ReadFile` → `readFormatted` to parse version byte → dispatch to codec `Decode` based on version → emit `secret.read` audit event → record OTel span and metrics → return `SecretValue` in `pkg/secret/file_provider.go`

**Checkpoint**: US-1 complete — secrets can be retrieved by logical name with correct decryption/decoding. System test passes with `make test-system`.

---

## Phase 4: User Story 2 — Encrypted Storage at Rest (Priority: P1)

**Goal**: Verify that secrets on disk are encrypted with AES-256-GCM and not recoverable without the correct key.

**Independent Test**: Write a secret file with encryption, inspect raw bytes (not human-readable), read back (original value), try with wrong key (decryption error).

### Tests for User Story 2 ⚠️

- [x] T032 [US2] Write US-2 system test: create provider with encryption key file → write secret file via helper → read raw file bytes → verify not human-readable → read secret back via `Get()` → verify original value → create new provider with different 32-byte key → read same secret → verify `ErrDecryptionFailed` → verify file has `0x01` version byte prefix in `tests/system/us2_secret_encrypt_test.go`

**Checkpoint**: US-2 complete — encrypted secrets on disk are binary, not plaintext. Wrong-key read produces clear decryption error.

---

## Phase 5: User Story 3 — Logical Name Mapping (Priority: P1)

**Goal**: Verify that logical names resolve correctly via explicit mappings or default convention, and path traversal is rejected.

**Independent Test**: Configure provider with explicit mappings, read mapped name (correct file), read unmapped name (not found), attempt path traversal (rejected).

### Tests for User Story 3 ⚠️

- [x] T033 [US3] Write US-3 system test: create provider with explicit name mappings → read mapped name → verify correct file resolved; read unmapped name → verify `ErrNotFound`; create convention-based provider → write secret file via helper at default path → read by logical name → verify resolution; attempt `../../../etc/passwd` traversal via logical name → verify rejection with `ErrPathTraversal` or `ErrInvalidName` in `tests/system/us3_secret_mapping_test.go`

**Checkpoint**: US-3 complete — explicit and convention mappings work, path traversal rejected at validation and post-symlink resolution.

---

## Phase 6: User Story 5 — Write and Delete Secrets (Priority: P2)

**Goal**: Operators can write, overwrite, and delete secrets through the provider API. Concurrent writes to the same secret are serialized.

**Independent Test**: Write → read back → overwrite → read updated → delete → read not found. Concurrent goroutine writes → no corruption.

### Tests for User Story 5 ⚠️

> **NOTE: Write these tests FIRST, ensure they FAIL before implementation**

- [x] T034 [P] [US5] Write failing unit tests for `FileProvider.Put()` (write new secret → file created with 0600 permissions, overwrite existing → file updated, creates intermediate directories if needed, concurrent writes from goroutines → no corruption, audit event emitted, OTel span created) in `pkg/secret/writer_test.go`
- [x] T035 [P] [US5] Write failing unit tests for `FileProvider.Delete()` (delete existing → file removed, delete nonexistent → `ErrNotFound`, audit event emitted, OTel span created) in `pkg/secret/writer_test.go`
- [x] T036 [P] [US5] Write failing US-5 system test: create provider → `Put` secret → `Get` read back → verify value; `Put` overwrite → `Get` → verify updated value; `Delete` → `Get` → verify `ErrNotFound`; concurrent `Put` from multiple goroutines to same name → verify no corruption; verify `secret.write` and `secret.delete` audit events in `tests/system/us5_secret_write_test.go`

### Implementation for User Story 5

- [x] T037 [US5] Implement `FileProvider.Put()` — validate logical name → resolve path → acquire per-name mutex (via `sync.Map`) → encode via codec → `writeFormatted` → write to temp file in same directory → `os.Rename` for atomicity → set 0600 permissions → release mutex → emit `secret.write` audit → record OTel span and metrics in `pkg/secret/file_provider.go`
- [x] T038 [US5] Implement `FileProvider.Delete()` — validate logical name → resolve path → acquire per-name mutex → check file exists (`ErrNotFound` if not) → `os.Remove` → release mutex → emit `secret.delete` audit → record OTel span and metrics in `pkg/secret/file_provider.go`

**Checkpoint**: US-5 complete — secrets can be written, overwritten, and deleted. Concurrent writes serialized via per-name mutex. Atomic writes via temp file + rename.

---

## Phase 7: User Story 4 — Unencrypted Mode for Development (Priority: P2)

**Goal**: Secrets stored as base64 when no encryption key is configured. Startup warning logged. Files decodable with standard tools.

**Independent Test**: Create provider without encryption key, write secret via `Put`, verify raw file is base64-decodable with stdlib, read back original value, verify startup warning.

### Tests for User Story 4 ⚠️

- [x] T039 [US4] Write US-4 system test: create provider without encryption key → `Put` secret → read raw file bytes → strip 1-byte prefix → base64 decode with `encoding/base64` → verify matches original value; `Get` secret back → verify original value; verify startup warning was logged (no encryption key configured); verify file has `0x02` version byte prefix in `tests/system/us4_secret_base64_test.go`

**Checkpoint**: US-4 complete — base64 mode works for development. Startup warning logged. Files decodable with standard base64 tools after stripping version byte.

---

## Phase 8: User Story 6 — Provider Health Reporting (Priority: P3)

**Goal**: Health check reports provider readiness based on base directory and key file accessibility without re-loading the key.

**Independent Test**: Healthy with valid dir, unhealthy after removing dir, unhealthy with unreadable key, health check does not re-load key.

### Tests for User Story 6 ⚠️

> **NOTE: Write these tests FIRST, ensure they FAIL before implementation**

- [x] T040 [P] [US6] Write failing unit tests for `FileProvider.Health()` (accessible base dir + no encryption → healthy, accessible dir + accessible key file → healthy, missing base dir → unhealthy with reason, unreadable key file → unhealthy with reason, multiple calls do not re-read key file) in `pkg/secret/health_test.go`
- [x] T041 [P] [US6] Write failing US-6 system test: create provider with valid dir → `Health()` → verify healthy; remove base dir → `Health()` → verify unhealthy with descriptive reason; create provider with encryption + make key file unreadable → `Health()` → verify unhealthy with reason; verify health check uses `os.Stat` not `os.ReadFile` for key in `tests/system/us6_secret_health_test.go`

### Implementation for User Story 6

- [x] T042 [US6] Implement `FileProvider.Health()` — check base dir exists and is readable via `os.Stat`; if encryption configured: check key file accessible via `os.Stat` (do NOT re-read key bytes); return `HealthStatus{Healthy: true}` or `HealthStatus{Healthy: false, Reason: "..."}` → record `secret_health_check_total` metric in `pkg/secret/file_provider.go`
- [x] T043 [US6] Implement `FileProvider.Name()` — return provider identifier string (e.g., `"file"`) set during construction in `pkg/secret/file_provider.go`

**Checkpoint**: All 6 user stories independently functional and testable. Full provider lifecycle operational.

---

## Phase 9: Polish & Cross-Cutting Concerns

**Purpose**: Quality validation, requirement cross-reference, developer workflow verification

- [x] T044 [P] Verify `make fmt` passes with no formatting changes
- [x] T045 [P] Verify `make lint` passes with no warnings for `pkg/secret/...`
- [x] T046 Verify `make test-unit` passes including all `pkg/secret/...` unit tests
- [x] T047 Verify `make test-system` passes including all `tests/system/us*_secret_*` system tests
- [x] T048 [P] Verify `make vulncheck` passes
- [x] T049 Cross-reference implementation against all 18 functional requirements (FR-001 through FR-018 from spec.md) — verify each has corresponding code and test coverage
- [x] T050 Cross-reference implementation against all 8 success criteria (SC-001 through SC-008 from spec.md) — verify each is satisfied
- [x] T051 Run quickstart.md validation — ensure all code examples in `specs/004-secret-provider/quickstart.md` are accurate and representative

---

## Phase 10: Binary Cleanup (Pre-PR Housekeeping)

**Purpose**: Remove accidentally committed Go binaries from the repository and update `.gitignore` so they are never re-committed. Must run after all implementation phases are complete and before PR submission.

- [x] T052 Update `.gitignore` — add `/client-admin` and `/session-manager` entries alongside existing `/client-auditor` entry
- [x] T053 Remove tracked binaries from git index — `git rm --cached client-admin session-manager` (they are currently tracked despite being build artifacts)
- [x] T054 Delete binary files from disk — remove `client-admin`, `client-auditor`, `session-manager` from project root (build artifacts, not source code)
- [x] T055 Commit cleanup — single commit with updated `.gitignore` and removed binaries

**Checkpoint**: No binary files in project root or git index. `.gitignore` blocks future re-commits.

---

## Phase 11: Code Review Remediation

**Purpose**: Address code review findings from [AGE-198] — 3 HIGH + 2 MEDIUM issues. Binary cleanup (A1) is already covered by Phase 10. No architectural changes — all are focused, localized fixes.

**Depends on**: Phase 9 (all user stories complete and validated)

### HIGH Fixes (must fix)

- [x] T056 [E3] Fix fragile `isNotExist()` in `pkg/secret/name_resolver.go:88-90` — replace `strings.Contains(err.Error(), "no such file or directory")` with `errors.Is(err, os.ErrNotExist)`. The current implementation is platform-dependent and breaks on non-English locales.
- [x] T057 [E1] Wire `secret_audit_emit_total` counter into `auditAdapter.Emit()` in `pkg/secret/audit.go` — the counter is defined in `pkg/secret/otel.go:48` but never recorded. Add success/failure recording with `status` attribute after `a.auditor.Write()` call: increment with `status=success` on nil error, `status=failure` on error. Pass `otelInstrumentation` reference into `auditAdapter` constructor.
- [x] T058 [E2] Fix health check `result` label in `pkg/secret/file_provider.go:395-420` — move `secret_health_check_total` increment from before health logic to after, and add `result` attribute (`healthy`/`unhealthy`) per plan.md observability design table.

### MEDIUM Fixes (should fix)

- [x] T059 [G1] Fix log levels in `pkg/secret/file_provider.go` — change `secret.write.success` (line 311) and `secret.delete.success` (line 378) from `p.logger.Debug` to `p.logger.Info` per plan.md observability design table.
- [x] T060 Add unit tests for coverage gaps in `pkg/secret/audit_test.go` and `pkg/secret/provider_test.go` — cover `nopAuditEmitter.Emit()` (verify no-op behavior), `WithMeterProvider()` (verify option applies to config), `WithTracerProvider()` (verify option applies to config). These functions are currently at 0% coverage.

### Validation

- [x] T061 Verify all validation gates pass after remediation — `make fmt`, `make lint`, `make test-unit`, `make test-system`

**Checkpoint**: All code review findings addressed. Validation gates green. Ready for re-review.

---

## Phase 12: Review Remediation Round 2

**Purpose**: Address 9 remaining MEDIUM findings from Code Review Round 2 ([AGE-202](/AGE/issues/AGE-202)) and Quality Review ([AGE-203](/AGE/issues/AGE-203)). CR-M2 was verified as already fixed by [AGE-204](/AGE/issues/AGE-204). No architectural changes — all are focused, localized fixes and test additions.

**Depends on**: Phase 11 (first round of code review remediation complete)

### Security Fix

- [ ] T062 [QR-M2] Zero encryption key material after cipher creation in `pkg/secret/file_provider.go:63-71` — after `newEncryptedCodec(keyBytes)` succeeds, zero the `keyBytes` slice with a `for` loop before continuing. The GCM cipher retains its own copy internally; the raw key bytes must not linger in memory.

### Code Quality Fixes

- [ ] T063 [CR-M1] Add `WithAuditor(audit.Auditor)` convenience option in `pkg/secret/options.go` — create a new option that accepts `audit.Auditor` and internally constructs an `auditAdapter` during `NewFileProvider` initialization. Update `file_provider.go:95-100` constructor logic: if `cfg.auditor` is set (the raw `audit.Auditor`), build the `auditAdapter` with the provider's logger and OTel counter; if `cfg.auditEmitter` is set, use it directly; otherwise fall back to `nopAuditEmitter`. This gives callers a convenient path from `audit.Auditor` → provider without manually constructing the unexported adapter.
- [ ] T064 [P] [CR-M3] Add defensive map copy in `WithNameMappings` in `pkg/secret/options.go:31-34` — replace direct reference assignment with a `for`-range copy into a new map. Prevents callers from mutating the internal mapping after construction.
- [ ] T065 [P] [CR-M6] Make `explicitMapResolver` EvalSymlinks handling consistent with `conventionResolver` in `pkg/secret/name_resolver.go:26-28` — change the silent `if err == nil` guard to return `ErrBaseDirInaccessible` on EvalSymlinks failure, matching the `conventionResolver` behavior at lines 66-69. Add a unit test in `pkg/secret/name_resolver_test.go` confirming `explicitMapResolver` fails construction when EvalSymlinks fails on a nonexistent base dir.
- [ ] T066 [QR-M1] Add mutex map eviction for per-name locks in `pkg/secret/file_provider.go` — replace the unbounded `sync.Map` with a bounded LRU-style eviction or periodic cleanup. A pragmatic approach: after a successful `Put` or `Delete`, delete the entry from `sync.Map` once the lock is released (the next concurrent access to the same name will re-create it). Add a unit test in `pkg/secret/writer_test.go` confirming that after `Put` + `Delete`, the internal mutex count does not grow unboundedly across many unique names.

### Test Fixes

- [ ] T067 [CR-M4] Add `Metadata["provider"]` and `ActorID` assertions to US1–US5 audit system tests — in `tests/system/us1_secret_read_test.go` (`TestUS1_AuditEventsEmittedOnAllOperations`), add `assert.Equal(t, "file", event.Metadata["provider"])` and `assert.Equal(t, "file", event.ActorID)` for each recorded audit event. In `tests/system/us5_secret_write_test.go` (`TestUS5_WriteAndDeleteAuditEvents`), add the same assertions for write and delete events. These validate FR-010 compliance.
- [ ] T068 [CR-M5] Add chmod-based unreadable key file test to US6 health system test in `tests/system/us6_secret_health_test.go` — add a new test `TestUS6_HealthyWithUnreadableKeyFile` that sets `os.Chmod(keyFile, 0o000)` and verifies `Health()` still reports healthy (proving stat-only intent, since `os.Stat` succeeds on unreadable files). Keep the existing `TestUS6_UnhealthyWithUnreadableKeyFile` (file deletion) as a separate missing-file scenario. Skip the chmod test on platforms/CI where root ignores permissions.
- [ ] T069 [P] [QR-M3] Add cross-format reading system test in `tests/system/` — write a base64-encoded secret file using `writeBase64SecretFile` helper, then read it with an encryption-enabled provider. Verify the encrypted provider can decode base64-format files correctly (the `Get()` implementation dispatches on the version byte, not the provider codec). This confirms the cross-format path at `file_provider.go:194-206`.
- [ ] T070 [P] [QR-M4] Add concurrent Delete unit test in `pkg/secret/writer_test.go` — create N goroutines that each `Put` a unique secret then `Delete` it concurrently. Verify no errors from any goroutine and all secrets are removed. Also test concurrent Delete of the same name from multiple goroutines — exactly one should succeed, the rest should get `ErrNotFound`.

### Validation

- [ ] T071 Verify all validation gates pass after remediation — `make fmt`, `make lint`, `make test-unit`, `make test-system`

**Checkpoint**: All code review and quality review MEDIUM findings addressed. Validation gates green. Ready for ship phase.

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: No dependencies — can start immediately
- **Foundational (Phase 2)**: Depends on Setup completion — BLOCKS all user stories
- **US-1 (Phase 3)**: Depends on Foundational (Phase 2) — first user story (MVP)
- **US-2 (Phase 4)**: Depends on US-1 (Phase 3) — needs `Get()` to read back encrypted files
- **US-3 (Phase 5)**: Depends on US-1 (Phase 3) — needs `Get()` to verify name mapping
- **US-5 (Phase 6)**: Depends on US-1 (Phase 3) — needs `Get()` for read-back verification in system tests
- **US-4 (Phase 7)**: Depends on US-5 (Phase 6) — needs `Put()` to test full write→read flow in base64 mode
- **US-6 (Phase 8)**: Depends on Foundational (Phase 2) — `Health()` and `Name()` are independent of data operations
- **Polish (Phase 9)**: Depends on all user stories being complete
- **Binary Cleanup (Phase 10)**: Depends on Phase 9 — must run before PR submission
- **Code Review Remediation (Phase 11)**: Depends on Phase 9 — addresses code review findings, can run in parallel with Phase 10
- **Review Remediation Round 2 (Phase 12)**: Depends on Phase 11 — addresses remaining MEDIUM findings from code and quality reviews

### User Story Dependencies

- **US-1 (P1)**: Foundation only — first story to implement (MVP read path)
- **US-2 (P1)**: Foundation + US-1 `Get()` — verifies encryption e2e
- **US-3 (P1)**: Foundation + US-1 `Get()` — verifies name mapping e2e
- **US-5 (P2)**: Foundation + US-1 `Get()` — adds write/delete operations
- **US-4 (P2)**: Foundation + US-5 `Put()` — verifies base64 full flow (ordered after US-5 for `Put()` availability)
- **US-6 (P3)**: Foundation only — health and identity are independent

### Recommended Execution Order

Sequential (single developer): Phase 1 → 2 → 3 → 4 → 5 → 6 → 7 → 8 → 9 → 10 → 11 → 12

### Within Each User Story

- Tests MUST be written and FAIL before implementation
- Unit tests before system tests
- Story complete before moving to next priority

### Parallel Opportunities

- **Phase 1**: T002–T006 can run in parallel — different files, no dependencies
- **Phase 2**: T010–T012, T017, T022, T024 can run in parallel — different files
- **Phase 2**: T025 can parallel with T026 — different files (options.go vs provider_test.go)
- **Phase 3**: T028–T030 (all tests) can run in parallel — different files
- **Phase 6**: T034–T036 (all tests) can run in parallel — different files
- **Phase 8**: T040–T041 (tests) can run in parallel — different files
- **Phase 9**: T044, T045, T048 can run in parallel — independent checks
- **Cross-phase**: US-6 (Phase 8) can start in parallel with US-2/US-3/US-5 after Foundational

---

## Parallel Example: Foundational Phase

```bash
# Launch independent foundational tasks together:
Task T010: "Write failing format tests in pkg/secret/format_test.go"
Task T012: "Define Codec interface in pkg/secret/codec.go"
Task T017: "Define NameResolver interface in pkg/secret/name_resolver.go"
Task T022: "Write failing audit adapter tests in pkg/secret/audit_test.go"
Task T024: "Implement OTel metrics and trace helpers in pkg/secret/otel.go"
```

## Parallel Example: User Story 1

```bash
# Launch all US-1 tests in parallel:
Task T028: "Write failing Get() unit tests in pkg/secret/provider_test.go"
Task T029: "Create system test helpers in tests/system/secret_helpers_test.go"
Task T030: "Write failing US-1 system test in tests/system/us1_secret_read_test.go"
```

---

## Implementation Strategy

### MVP First (User Story 1 Only)

1. Complete Phase 1: Setup (domain types, interfaces, errors)
2. Complete Phase 2: Foundational (codecs, resolvers, audit, OTel, constructor)
3. Complete Phase 3: User Story 1 (`Get()` + system test)
4. **STOP and VALIDATE**: `make test-unit && make test-system`
5. Deploy/demo if ready — minimum viable secret retrieval

### Incremental Delivery

1. Setup + Foundational → Foundation ready
2. Add US-1 → Test independently → MVP! (read path works)
3. Add US-2 + US-3 → Verify encryption + mapping → Core read path validated
4. Add US-5 → Write/delete works → Full lifecycle
5. Add US-4 → Verify dev mode → Developer experience complete
6. Add US-6 → Health reporting → Production-ready library
7. Each story adds value without breaking previous stories

### Parallel Team Strategy

With multiple developers:

1. Team completes Setup + Foundational together
2. Once Foundational is done:
   - Developer A: US-1 (read path — MVP)
   - Developer B: US-6 (health — independent of data operations)
3. After US-1 completes:
   - Developer A: US-2 + US-3 (encryption + mapping verification)
   - Developer C: US-5 (write/delete path)
4. After US-5 completes:
   - Developer C: US-4 (base64 mode verification)

---

## Summary

| Metric | Count |
|--------|-------|
| Total tasks | 71 |
| Phase 1 (Setup) | 9 |
| Phase 2 (Foundational) | 18 |
| Phase 3 (US-1) | 4 |
| Phase 4 (US-2) | 1 |
| Phase 5 (US-3) | 1 |
| Phase 6 (US-5) | 5 |
| Phase 7 (US-4) | 1 |
| Phase 8 (US-6) | 4 |
| Phase 9 (Polish) | 8 |
| Phase 10 (Binary Cleanup) | 4 |
| Phase 11 (Code Review Remediation) | 6 |
| Phase 12 (Review Remediation Round 2) | 10 |
| Parallel tasks ([P]) | 27 |
| User stories covered | 6/6 |
| System tests | 6 (one per user story) |
| Functional requirements traced | 18/18 (FR-001–FR-018) |
| Success criteria traced | 8/8 (SC-001–SC-008) |

## Notes

- [P] tasks = different files, no dependencies — can run in parallel
- [Story] label maps task to specific user story for traceability
- Each user story is independently testable with its own system test
- System tests use `t.TempDir()` with real filesystem and encryption keys (per research R-008 — no Testcontainers needed for a pure filesystem library)
- US-2, US-3, US-4 are primarily verification stories — the bulk of implementation is in Foundational + US-1 + US-5
- US-5 (Write/Delete) is ordered before US-4 (Dev Mode) within P2 because US-4's system test uses `Put()` to exercise the full base64 write→read flow
- US-1/US-2/US-3 system tests use `writeTestSecretFile` helper to create properly formatted files directly (bypassing `Put()` which is not yet implemented in those phases)
- Commit after each task or logical group
- Stop at any checkpoint to validate story independently
- No new external dependencies — all implementation uses Go stdlib crypto + existing repo deps
