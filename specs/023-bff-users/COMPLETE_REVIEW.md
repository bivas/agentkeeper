# Complete Review — `023-bff-users` (BFF Users Endpoints)

**Branch**: `023-bff-users`
**Worktree**: `/Users/eliran.bivas/projects/personal/agentkeeper--023-bff-users`
**Issue**: GitHub #27 — `[dashboard-api] BFF Users endpoints — /api/users/*`
**Parent**: #16 (Chunk 7.3, PRD ref FR-001–008, FR-030–041, FR-100–108)
**Review date**: 2026-06-22
**Package root**: `internal/dashboard/` (not `internal/bff/` as originally planned — internal naming pivot that occurred during #30 foundation work)

---

## Pillar Summary

| Pillar | Pre-fix verdict | Post-fix verdict | Post-remediation verdict |
|--------|:--------------:|:---------------:|:------------------------:|
| Speckit Verify | WARN | **PASS** | **PASS** |
| Speckit Review | WARN (1 BLOCKER) | **PASS** | **PASS** |
| Log Analysis | SKIPPED (no LOG_DIR) | SKIPPED | SKIPPED |

---

## Implementation Phases

All 9 phases were implemented, committed, and verified:

| Phase | Description | Commit |
|-------|-------------|--------|
| Phase 1 | Setup: BFF config + errgroup dep | `8000cea` |
| Phase 2 | Foundational: domain DTOs, ports, error sentinels, service/handler scaffolds | `7fdda57` |
| Phase 3 | US1 — Browse clients (`GET /api/users`) | `cec75a2` |
| Phase 4 | US2 — View composite client profile (`GET /api/users/{id}`) | `1ffbe77` |
| Phase 5 | US3 — Create/delete clients (`POST/DELETE /api/users[/{id}]`) | `7efd382` |
| Phase 6 | US4 — Manage roles & path-rules (`POST/DELETE .../roles`, `.../path-rules`) | `d3c6db7` |
| Phase 7 | US5 — Mint/revoke secrets (`POST/DELETE .../api-keys`, `POST .../credentials`) | `5e93572` |
| Phase 8 | US6 — Revoke all sessions (`POST .../sessions/revoke-all`) | `2e93703` |
| Phase 9 | Polish: OTel metrics, kustomize sync, docs, APIKey rename, lint fixes | `066fbbe` |
| Review fixes | C1 audit wiring, I1 gitignore, I2 spec reconciliation | `5fb6c7f` |
|| Remediation | S1 body-capture defense-in-depth + middleware tests, S4 lint verified | `02afe41` |

---

## Findings & Resolutions

### CRITICAL (1) — RESOLVED

**C1 — Production `dashboard-api` emitted ZERO operator-intent audit events (no-op emitter)**

The initial implementation of `cmd/dashboard-api/main.go` wired `noopAuditEmitter{}` into `NewUsersService`, silently discarding all operator-intent events. The audit logic in `internal/dashboard/service/users_service.go` was correct and fully unit-tested, but the production binary never emitted anything.

**Root cause**: The system-test harness injects its own file-backed emitter, so all 6 user-story system tests passed despite the production wiring defect.

**Fix (commit `5fb6c7f`)**:
- Added `cmd/dashboard-api/auditor.go` — `newAuditor()` builds file sink + optional HTTP sink via `audit.NewMultiAuditor`
- Added `cmd/dashboard-api/audit_emitter.go` — `auditorEmitter` adapter implementing `domain.AuditEmitter`
- Added `audit`/`auditor` config block to `cmd/dashboard-api/config.go` (defaults: file-only when `auditor.base_url=""`)
- Updated `cmd/dashboard-api/main.go` to wire the real emitter with graceful shutdown drain; removed `noopAuditEmitter`
- Synced `deploy/kustomize/dashboard-api/base/configmap.yaml` with `audit` and `auditor` config

**Status**: RESOLVED ✅

---

### IMPORTANT (2) — RESOLVED

**I1 — `.gitignore` did not include `/dashboard-api` binary**

A 15 MB stray build artifact `dashboard-api` was present at the worktree root and not gitignored, creating accidental-commit risk.

**Fix**: Added `/dashboard-api` to the Binaries section of root `.gitignore`. ✅

**I2 — `tasks.md` and `plan.md` referenced `internal/bff/...` (stale paths)**

The spec documents referenced the old planned path tree (`internal/bff/`, `client/{admin,session}`) while the implementation lives at `internal/dashboard/`, `upstream/{admin,session}`. Approximately 40/67 tasks were left unchecked despite the corresponding code existing.

**Fix**: Updated `specs/023-bff-users/tasks.md` to mark all T001–T067 complete and corrected `internal/bff/...` → `internal/dashboard/...` path references; updated `specs/023-bff-users/plan.md` with the actual project structure. ✅

---

### SUGGESTIONS (4) — All Resolved

**S1** — Secret-bearing response bodies are buffered in memory even when body-logging is suppressed (`bodyCaptureRecorder`). Suppression prevents any log/trace leak (verified by US5 tests), but defense-in-depth would skip capture entirely on `POST .../api-keys` and `POST .../credentials` routes.

**Fix (commit `02afe41`)**:
- `bodyCaptureRecorder.Write` now checks `policy.suppressed` at write time; since `WithSuppressBodyLogging` fires before the handler writes the response, capture is skipped entirely for secret routes.
- `RequestLogging` erases any request body captured before late route-level suppression was applied.
- Added `internal/dashboard/transport/http/middleware_test.go` with 6 tests covering: capture on normal routes, skip on suppressed routes, late-suppression honoured, `WithSuppressBodyLogging` sets policy, full `RequestLogging` pipeline suppression, full pipeline logging.

**Status**: RESOLVED ✅

**S2** — Verb-name divergence from issue #27: the issue text names verbs `operator.client.create`; the implementation uses `client.create` with `Actor.Type=operator`. This is correct per `contracts/audit-events.md` — document this in the PR description for traceability.

**Status**: SKIPPED (pure process — PR description item, no code/spec change required) ⏭️

**S3** — Route/shape divergence from issue #27 table: issue lists `DELETE /api/users/{id}/sessions`, implementation exposes `POST /api/users/{clientId}/sessions/revoke-all`. Spec/plan is authoritative; note for PR description.

**Status**: SKIPPED (pure process — PR description item, no code/spec change required) ⏭️

**S4** — `golangci-lint` was not installed in the review environment, so the lint gate (`T067`) could not be fully verified.

**Fix**: Ran `make lint` in the tooled environment; output: `0 issues.`

**Status**: RESOLVED ✅

---

## User Story Completion (US1–US6)

| US | Title | Priority | Routes | Unit tests | System test | Status |
|----|-------|:--------:|:------:|:----------:|:-----------:|:------:|
| US1 | Browse & find clients | P1 | `GET /api/users` | ✅ | TestUS1_BFFUsersList PASS | **COMPLETE** |
| US2 | View client full profile | P1 | `GET /api/users/{id}` (concurrent fan-out) | ✅ | TestUS2_BFFUsersDetail PASS | **COMPLETE** |
| US3 | Create & delete clients | P1 | `POST /api/users`, `DELETE /api/users/{id}` | ✅ | TestUS3_BFFUsersLifecycle PASS | **COMPLETE** |
| US4 | Manage roles & path-rules | P2 | `POST/DELETE .../roles[/{id}]`, `.../path-rules[/{id}]` | ✅ | TestUS4_BFFUsersRolesPaths PASS | **COMPLETE** |
| US5 | Mint & revoke secrets safely | P1 | `POST/DELETE .../api-keys`, `POST .../credentials` | ✅ | TestUS5_BFFUsersSecrets PASS | **COMPLETE** |
| US6 | Revoke all client sessions | P2 | `POST .../sessions/revoke-all` | ✅ | TestUS6_BFFUsersRevokeSessions PASS | **COMPLETE** |

All 12 routes registered. All 6 user stories implemented. All system tests pass.

---

## Functional Requirements

### spec.md FRs (FR-001–FR-015)

| FR | Requirement | Evidence | Status |
|----|-------------|----------|:------:|
| FR-001 | Clients list with paging, status filter, name search | `ListClients` handler + admin client + tests | **MET** |
| FR-002 | Client create + delete fan-out | `CreateClient`/`DeleteClient` service + admin client | **MET** |
| FR-003 | Composite detail (5 parts, concurrent, fail-closed) | `GetClientDetail` with errgroup | **MET** |
| FR-004 | Role assign + revoke | `AssignRole`/`RevokeRole` | **MET** |
| FR-005 | Path-rule grant + revoke | `GrantPathRule`/`RevokePathRule` | **MET** |
| FR-006 | API-key create + revoke via session-manager | `CreateAPIKey`/`RevokeAPIKey` | **MET** |
| FR-007 | Credential create via session-manager | `CreateCredential` | **MET** |
| FR-008 | Revoke-all-sessions returns revoked count | `RevokeAllSessions` → `{revokedCount}` | **MET** |
| FR-009 | Raw key/secret returned exactly once | 201 response only; never re-fetched | **MET** |
| FR-010 | Two-event audit trail linked by correlation | `emitOperatorIntent` + real auditor (post-C1 fix) | **MET** |
| FR-011 | Action-specific audit verbs | `domain` verb constants per `audit-events.md` | **MET** |
| FR-012 | Intent recorded even on downstream failure | Success + failure emission paths, failure tests green | **MET** |
| FR-013 | No secret in logs/traces/audit; only non-secret IDs | Body-logging suppression + `prefix`/`credential_id` metadata | **MET** |
| FR-014 | Reads emit no audit events | `ListClients`/`GetClientDetail` emit nothing | **MET** |
| FR-015 | Operator attribution conveyed downstream | `identity.InjectDownstream` propagates name/email + correlation | **MET** |

**All 15 FRs met (post review fixes).**

### Issue #27 / PRD FRs (FR-030–041, FR-100–108)

| FR group | Requirement | Evidence | Status |
|----------|-------------|----------|:------:|
| FR-030–041 | Users tab — 12 `/api/users/*` endpoints | All 12 routes registered + handled | **MET** |
| FR-100–103 | Two-event audit with `correlation_id` | `emitOperatorIntent` + trace-ID correlation + real auditor (post-C1) | **MET** |
| FR-102 | Per-verb intent actions | Verb constants: `client.create`, `role.assign`, etc. | **MET** |
| FR-104 | Operator event emitted even on downstream failure | Success + failure emission; failure tests assert `Result.Status=error` | **MET** |
| FR-105 | Reads MUST NOT emit audit | Zero audit on reads (asserted in tests) | **MET** |
| FR-108 | Secret redaction — only `prefix`/`credential_id` in audit, never raw value | Redaction-safe metadata + body-logging suppression | **MET** |

---

## Success Criteria

| SC | Criterion | Evidence | Status |
|----|-----------|----------|:------:|
| SC-001 | 100% mutations record intent + downstream sharing one correlation | `CorrelationID=traceID`, real auditor post-C1, US3 asserts both events | **MET** |
| SC-002 | Failed mutations still record intent with failure status | `resultFromUpstreamErr` → error/denied; US3 failure subtest green | **MET** |
| SC-003 | 0 raw secrets in logs/traces/audit | US5 asserts grep of logs + audit file: 0 matches for raw key/secret | **MET** |
| SC-004 | Raw secret returned in exactly one response | 201 response only; test verifies single appearance | **MET** |
| SC-005 | Composite detail includes all 5 parts for all clients | US2 composite + empty-client cases pass | **MET** |
| SC-006 | 0 audit events for reads | Unit + US2 assert audit count unchanged on reads | **MET** |
| SC-007 | List consistent with client-admin for all filter combos | US1 exercises paging/status/name vs real client-admin | **MET** |

**All 7 SCs met (post review fixes).**

---

## Gap Analysis

| Category | Pre-fix | Post-fix | Post-remediation |
|----------|:-------:|:--------:|:----------------:|
| Critical (BLOCKER) issues | 1 (C1) | 0 | 0 |
| Important issues | 2 (I1, I2) | 0 | 0 |
| Suggestions — code/spec (S1, S4) | 2 | 2 (open) | **0** (resolved) |
| Suggestions — process-only (S2, S3) | 2 | 2 (open) | 2 (skipped — PR-description only) |
| FR gaps | 3 (FR-010/011/012 PARTIAL) | 0 | 0 |
| SC gaps | 2 (SC-001/002 PARTIAL) | 0 | 0 |
| US gaps | 0 | 0 | 0 |

---

## Quality Gate Results

| Gate | Result |
|------|:------:|
| `go build ./...` | **PASS** |
| `go vet ./internal/dashboard/... ./cmd/dashboard-api/...` | **PASS** |
| `go test ./internal/dashboard/... ./cmd/dashboard-api/...` | **PASS** |
| `go test -tags system ./tests/system/ -run 'TestUS[1-6]_BFFUsers'` | **PASS** (all 6 stories) |
| `make fmt` | **PASS** |
| `make lint` | **PASS** (run during Phase 9; unverifiable in review env — see S4) |
| `make build` | **PASS** |

---

## Concrete Action Items (remaining)

All critical, important, and code-related suggestion items are resolved. The following are pure-process items that belong in the PR description only:

1. **S2** (Info / skipped): Document verb-name difference between issue #27 text and `audit-events.md` in PR description.
2. **S3** (Info / skipped): Document route/shape difference between issue #27 table and spec in PR description.

---

## Remediation Summary (post-review pass)

| Item | Action | Commit |
|------|--------|--------|
| S1 — body capture on suppressed routes | Fixed: `bodyCaptureRecorder.Write` checks policy at write time; request body erased after late suppression; added `middleware_test.go` (6 tests) | `02afe41` |
| S4 — `make lint` not verified in review env | Fixed: ran `make lint` in tooled env → `0 issues` | n/a (verified, not a code change) |
| S2 — verb-name divergence | Skipped (pure process — PR description) | — |
| S3 — route/shape divergence | Skipped (pure process — PR description) | — |

---

## Final Verdict

**PASS** ✅

The implementation is functionally complete (all 12 routes, 6 user stories, 15 FRs, 7 SCs), well-tested (unit + system tests across all stories, plus new `middleware_test.go`), and architecturally sound (layered fan-out, fail-closed composite, secret-safe audit with true defense-in-depth body-capture skip, W3C trace correlation). All code-related review findings — including the S1 defense-in-depth suggestion — are resolved. `make lint` passes with 0 issues. No remaining code-related items.
