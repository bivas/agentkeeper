# Agentkeeper Stability Report — 7afa169 · 2026-07-01

**Verdict: PASS** — Every gate that ran passed in the final state; nothing
critical was skipped. Three gates failed initially and were remediated on
`gh-16-wave-2` (71 commits ahead of `main`, clean tree) before the run
completed green.

| Stage | Gate | Status | Duration | Evidence / root cause |
|-------|------|--------|----------|-----------------------|
| Phase 1 | lint | PASS | ~6s | `make lint` — 0 issues |
| Phase 1 | build | PASS | ~5s | `make build` — 6 binaries |
| Phase 1 | vulncheck | PASS | — | Initial FAIL: GO-2026-5004 in `github.com/jackc/pgx/v5` v5.9.1 (SQL injection via placeholder confusion; reachable via `internal/admin/postgres/role_repo.go`). Fixed by bumping pgx to v5.9.2; final run: "No vulnerabilities found." |
| Phase 1 | ui-lint | PASS | ~5s | `make ui-lint` |
| Phase 1 | test-unit | PASS | ~57s | 41 packages ok, 0 fail; `coverage.out` written |
| Phase 1 | ui-test | PASS | ~24s | 4 files / 20 tests |
| Phase 1 | docker-build | PASS | ~2m14s | 6 images built |
| Phase 2 | test-system | PASS | ~10m42s (initial run) | Initial FAIL: `TestUS3_BFFAuditExport_JSONLStreamedWithHeaders` and `TestUS3_BFFAuditExport_CSVStreamedWithHeaders` — export path set `Content-Length` on small bodies (violates FR-005/SC-003). Root cause: logging middleware recorders lacked `http.Flusher`, so flushes were no-ops and net/http buffered. Full re-run: all 32 packages green. |
| Phase 3 | fresh-kind e2e | PASS | ~966s (test-kind) | Initial FAIL(env): `make kind-up` aborted — host `/bin/bash` is Apple 3.2.57, repo requires Bash ≥ 4. Second FAIL: stale PIDS file left dead kubectl port-forwards → connection refused. Final: kind-down → kind-up (6 components Ready) → port-forward-bg → 25/25 PASS → teardown. HTTP API flow only — no UI/browser e2e. |

## Remediations applied

- **vulncheck** — GO-2026-5004 in pgx/v5 v5.9.1 → bumped to v5.9.2 (`c2bd8f3`)
- **test-system** — BFF audit export emitted `Content-Length` on streamed small
  bodies → added `Flush()`/`Unwrap()` on status/body recorders, unconditional
  flush after `WriteHeader` in the export path, plus a real-server unit test
  (`a487274`)
- **fresh-kind e2e** — Bash 3.2 preflight abort + stale port-forward PIDS →
  `brew install bash` (5.3.15) invoked with `PATH="/opt/homebrew/bin:$PATH"`
  (environment-only, no repo edits); harness now calls `kind-port-forward-stop`
  before starting forwards (`7afa169`)
- **Pre-regression config** — A1/A2 stage split (dual-use `AuditorConfig` →
  write/read types) and cross-cutting docs (`1a05542`; config/docs only, not a
  gate failure)

## Skipped / inconclusive

- None — Docker and kind present; all gates runnable.

## Environment

- **Go:** 1.26.4 (darwin/arm64)
- **Node:** v26.3.1
- **npm:** 11.16.0
- **Docker:** 29.5.3 (client + server, daemon running)
- **kind:** v0.32.0
- **kubectl:** client v1.36.2
- **Preflight:** `make tools ui-deps` succeeded (470 pkgs installed)

## Notes

- UI coverage = lint + jsdom unit tests only; no browser e2e exists. The
  dashboard is a static mockup and is not deployed on kind.
- Node engine mismatch: host v26 vs `web/dashboard` `package.json` engines
  `>=22 <23` → EBADENGINE warnings only (non-fatal; ui-lint and ui-test passed).
- Doc/skill stage-numbering drift: `docs/testing.md` numbers stages differently
  than `.cursor/skills/regression-testing/SKILL.md`; commands are identical.
- Remediation commits are on `gh-16-wave-2` and have not been pushed.
