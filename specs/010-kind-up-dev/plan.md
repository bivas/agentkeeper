# Implementation Plan: One-Command Kind Bring-Up (`make kind-up`) for Agentkeeper

**Branch**: `010-kind-up-dev` | **Date**: 2026-05-05 | **Spec**: `specs/010-kind-up-dev/spec.md`
**Input**: Feature specification from `/specs/010-kind-up-dev/spec.md`

## Revision History

| Cycle | Date | Trigger | HEAD | Summary |
|------:|------|---------|------|---------|
| LLD-0 | 2026-05-05 | Initial LLD authoring under `/speckit-plan` (PE post-PRD board approval `71d6ab1a-bf66-4898-9ebe-ae21542a0307`). | `e8a705183be7299be953b4827b826acd09dcbf4b` | Three-layer LLD landed (Make/Kind contract + 6 manifest fixes + audit `MultiAuditor` + HTTP sink); Track A (PO) and Track B (Codex LLD Reviewer) fanned out in same batch (AGE-12 / AGE-13). |
| LLD-1 | 2026-05-05 | **Both LLD review tracks returned FAIL in the same heartbeat.** Track A (Product Owner) on `AGE-12` posted FAIL with 7 findings (1 CRITICAL, 3 HIGH, 2 MEDIUM, 1 LOW) at 2026-05-05T16:08:23Z. Track B (Codex LLD Reviewer) on `AGE-13` posted FAIL with 4 findings (3 HIGH, 1 MEDIUM) at 2026-05-05T16:03:06Z. The two finding sets overlap on F-T2A↔B-2 (FR-080 AGE-7/AGE-10 traceability), F-T4A↔B-3 (kustomize-layout vs plan layout drift), and F-T5A↔B-1 (duplicate make-target contracts) but Track A added a CRITICAL US-2 test-gating drift (F-T1A) and reconciliation requirements on the audit pipeline design surface (F-T3A) + test file names (F-T6A) + kind-deploy-stack effect (F-T7A) that Track B did not separately call out. | _LLD-1 commit_ | Single consolidated re-plan addressing the union of both tracks' findings. Per PE AGENTS.md §3 + LLD REVIEW POLICY (Policy 9): LLD-stage re-plans on either track do NOT consume the post-implementation 5-cycle re-plan ledger cap and require no `re-plan-ledger` append. The per-finding remediation tables follow the Revision History (see "LLD-1 remediations" below); the closure addendum at the end of this file (renamed "LLD Closure Scope & Gating Policy") provides bidirectional linkage to BOTH `AGE-12` (Track A) and `AGE-13` (Track B). |
| Post-Impl Cycle 1 (Batch 1) | 2026-05-06 | **Post-implementation four-reviewer fan-out returned findings via the PO PRD Conformance Gate (AGE-48 verdict comment `d3017ae5-4f5a-400f-9584-2e8bb393a504`, 2026-05-06T05:26:16Z) — FAIL.** Routed by Task Owner via AGE-50 (`Re-Plan Cycle 1: kind-up-dev — FR-drift remediation`). Drives the cycle: 4 FR-drift findings — (1) Codex CXR-H1 + QR-M1 dedup `pkg/audit/http_sink.go:218-219, 297-299` — `event.ID = ""` cleared **before** the retry loop consumes it, dead `if eventID != ""` branch, `X-Agentkeeper-Request-Id` never emitted; `MultiAuditor.Write` does not backfill `primary.ID` to secondary sinks (FR-061 contract §1 Headers, High); (2) QR-M2 `kind/scripts/deploy-stack.sh:33-38` — `$?` inside `if ! ... ; then` always 0, kustomize-apply failures exit 0 (FR-006 + FR-200, Medium); (3) CISO-M1 `deploy/kustomize/secret-broker/base/networkpolicy.yaml` — broker egress NetworkPolicy lacks `client-auditor:8088` rule, FR-060 cross-pod centralisation silently defeated under NP-enforcing CNIs (FR-064, Medium / CWE-693); (4) QR-L1 `pkg/audit/multi.go:140-154` — `MultiAuditor.Health()` AND-composes `WriterReady` across sinks instead of gating on the primary, deviating from `audit-http-sink.md §4 Health` "primary is the gating signal" invariant (FR-061, Low). 13 Non-FR ride-along findings (CR-H1 unchecked tasks, QR-H1 OpenBao overlay Secret leak, CR-M1 dev/kind config-patch duplication, CR-L1…L5 contract-text drifts, QR-L2…L6, CXR-V1) fold into the same remediation commit set — they do NOT consume a separate cycle (PE AGENTS.md §3 + RE-PLAN LEDGER POLICY; AGE-50 routing comment). | _this cycle_ | Single consolidated post-implementation re-plan: (a) corrects the four FR-drift items with `pkg/audit/http_sink.go` event-ID preservation + `pkg/audit/multi.go` primary-ID backfill + primary-gated `Health` + `WriteBatch` OTel span parity + a hardened bash exit-code shape in `kind/scripts/deploy-stack.sh` + the FR-064 broker→auditor egress NetworkPolicy rule + a regenerated OpenBao golden; (b) adds the catching-test surface that today's gates would not have caught the FR-drift on (a `X-Agentkeeper-Request-Id` round-trip assertion in the US-2 system test, plus three new `multi_test.go` unit tests for primary-ID propagation + Health primary-gating + WriteBatch span); (c) reconciles the four contract-text drifts (CR-L1 `HTTPConfig` fields, CR-L2 `commonLabels:` → `labels:`, CR-L3 patch `target:` selector, CR-L5 `assert_provider` exit code) and the two plan-text drifts (`make test-kind` 20 m → 40 m matching the shipped Makefile; `dev/kind/auditor-config-patch.yaml` refactor preference to `configMapGenerator + behavior: merge` per `kustomize-layout.md` §4 Note); (d) closes the tasks.md bookkeeping debt (CR-H1 — flips T050-T070 + T080-T081 to `[X]` since they are implemented at HEAD `088632a` per the Phase 4 / Phase 5 commits). Per PE AGENTS.md RE-PLAN LEDGER POLICY this row is appended to the `re-plan-ledger` BEFORE editing this file (cycles used this batch: 1 / 5; Re-Plan HEAD column patched by PE after the re-plan commit pushes). The per-finding remediation table follows below ("Post-Impl Cycle 1 remediations"). |

### LLD-1 remediations (per finding)

The following changes were applied in this single LLD-1 commit. Per
the PE Approval Creation Policy this addendum is the closure-hygiene
artifact (Track B Finding 4); no board approval is created here.

**F-T1A (Track A · CRITICAL · SC-005 / Constitution Principle I drift on US-2 test gating).** US-2 system test placement reconciled to the default `make test-system` Testcontainers gate across all artefacts, satisfying SC-005 + Principle I literal compliance:

- `plan.md` Project Structure (`tests/system/` block): `tests/system/us2_audit_http_sink_test.go` (`//go:build system`) — already correct in LLD-0; preserved.
- `plan.md` Constitution Check Principle I rationale: preserved.
- `data-model.md` Cross-Entity Invariant 4: preserved (already specifies "a Testcontainers test in the existing system suite — NOT in `tests/system/kind/`").
- `contracts/audit-http-sink.md` §8 — REWRITTEN: replaced the §8 "System (in `tests/system/kind/`)" block (which named `tests/system/kind/us2_demo_flow_audit_test.go` under the opt-in `make test-kind` gate) with a §8 "System (default `make test-system` Testcontainers gate)" block specifying `tests/system/us2_audit_http_sink_test.go` (`//go:build system`) and the full Testcontainers fixture (postgres + auditor + broker, demo-flow + counter + JSONL assertions + restart-safety case via container teardown).

**F-T2A (Track A · HIGH) and B-2 (Track B · HIGH) — FR-080 `PROVIDER=openbao` follow-up issue ID standardised to AGE-7.** Per the Paperclip issue map verified by both reviewers (`AGE-7` = `AGE-1.D: PROVIDER=openbao path` = FR-082 OpenBao bring-up; `AGE-10` = `AGE-1.G: Follow-up issue creation — operator (long-term)` = FR-081 operator follow-up), `AGE-7` is the canonical FR-082 / FR-G2 citation. PE took the spec correction in this cycle (it is unambiguously a typo, not a PRD scope change) so all five LLD artefacts now agree:

- `spec.md`: lines 51 (US-3 OOS comment) and 511 (FR-080 normative text) updated AGE-10 → AGE-7.
- `plan.md`: §Summary, §Constraints (Q3=B scope envelope), §Decision 6 (literal diagnostic text), §Constitution Check (post-design) Principle V rationale all carry AGE-7.
- `research.md`: §R6 literal diagnostic text carries AGE-7.
- `quickstart.md`: §Header note + §8 (Provider switch) + §11 carry AGE-7 for the OpenBao follow-up; AGE-10 references for the FR-081 operator (§9 / §11) and `kustomize-layout.md` §8 are unchanged.
- `data-model.md`: no AGE-7/AGE-10 references in this file (the PROVIDER switch entity was a notional reference; nothing to update here).

**F-T3A (Track A · HIGH) — Audit pipeline design surface reconciled DOWN to `contracts/audit-http-sink.md` (the contract is the explicit "Source of truth" per its preamble).** The plan and research are now conformed to the contract on:

- **Public Go API** (contract §3): the new exports are `audit.NewHTTPAuditor(cfg HTTPConfig, logger *zap.Logger) (Auditor, error)` and `audit.NewMultiAuditor(logger *zap.Logger, sinks ...Auditor) (Auditor, error)`. The `audit.Auditor` interface is unchanged. The earlier-drafted `audit.NewAuditor(cfg Config, httpCfg HTTPSinkConfig, logger) (Auditor, error)` top-level constructor is dropped — each calling service's `cmd/<service>/main.go` instead defines a small private `newAuditor(cfg, logger)` helper that branches on `cfg.Auditor.BaseURL == ""` (per contract §5).
- **Config struct** (contract §3 + §5): `audit.HTTPConfig{BaseURL, Timeout, MaxAttempts, Backoffs []time.Duration, HTTPClient *http.Client}` (5 fields including the optional test override). Per-service `AuditorConfig{BaseURL, Timeout, MaxAttempts}` (3 fields). The earlier-drafted `BackoffInitial`/`BackoffMax` knobs are dropped in favour of the explicit `Backoffs []time.Duration` slice.
- **Retry policy** (contract §2): `MaxAttempts = 4` (1 initial + 3 retries — was 5 in LLD-0 plan/research), `Backoffs = [100 ms, 500 ms, 2 s]` with `±20%` symmetric jitter (was exponential `100 ms · 2^n` capped at `1.6 s` with full jitter), per-attempt `HTTPTimeout = 5 s` (was `2 s`).
- **OTel surface** (contract §6): metric `audit_http_emit_total` carries `status ∈ {success, retry, failure, rejected}` (LLD-0 plan said `accepted/failed/retried/dropped`); `audit_http_emit_duration_seconds` is labelled by `status` (LLD-0 plan said unlabelled); `audit_http_emit_attempts` histogram is added (LLD-0 plan had `audit_http_retry_attempts_total` counter); `audit_multi_sink_failures_total{sink_index, error_kind}` is the multi-auditor failure counter (LLD-0 plan had no equivalent); the `audit_http_sink_healthy` gauge is dropped (LLD-0 plan had it; the contract uses `MultiAuditor.Health()` composition instead).
- **Sentinel errors** (contract §3): `pkg/audit/errors.go` gains `ErrAuditorRejected` (4xx terminal) and `ErrEmissionFailed` (bounded retries exhausted). The plan's project-structure tree updated to list `errors.go` as EDIT.
- Updated artefacts: `plan.md` (§Performance Goals, §Constraints, §Constitution Check row V rationale, §Project Structure `pkg/audit/` and `cmd/*/` blocks, §Decision 3, §Decision 4) and `research.md` (§R3, §R4).

**F-T4A (Track A · HIGH) and B-3 (Track B · HIGH) — `deploy/kustomize/dev/` shape pinned to the subdirectory layout.** The canonical layout (per `contracts/kustomize-layout.md` §1 + §6 + §7 + §4) is now consistently described across `plan.md` / `data-model.md` / `kustomize-layout.md` / `quickstart.md`:

- DB-credential Secrets live under `deploy/kustomize/dev/db-secrets/base/{client-admin-db.yaml, session-manager-db.yaml}` + `kustomization.yaml` (NOT directly under `dev/`).
- Postgres credentials Secret lives under `deploy/kustomize/postgres/base/secret-credentials.yaml` (the postgres base owns its own credentials, not the `dev/` tree).
- Broker encryption-key Secret stub lives under `deploy/kustomize/secret-broker/base/secret-encryption-key.yaml` — kept inside the broker base so the broker Deployment's `secretRef` resolves in-base for `make kustomize-check` / OpenBao golden regeneration. The `agentkeeper.io/dev-only: "true"` label + `# DEV-ONLY` header keep FR-042's production-vs-DEV separation grep-visible.
- Single Kind aggregation overlay `deploy/kustomize/dev/kind/kustomization.yaml` composes `postgres/base` + the four service bases + `dev/db-secrets/base` via `resources:`, propagates `agentkeeper.io/dev-only: "true"` via `labels`, and injects per-service auditor config via `configMapGenerator` entries with `behavior: merge`. `make kind-deploy-stack` applies this single overlay (`kubectl apply -k deploy/kustomize/dev/kind/`).
- No separate `deploy/kustomize/agentkeeper/` aggregation root is introduced — the `dev/kind/` overlay is the SINGLE Kind aggregation root.
- Updated artefacts: `plan.md` (§Project Structure, §Decision 5, §Constitution Check II rationale, §Structure Decision narrative, §Constraints "No production-path regressions" bullet, §Entities list); `research.md` (§R5).

**F-T5A (Track A · MEDIUM) and B-1 (Track B · HIGH) — Phase 1 contracts listing and on-disk contract set.** The on-disk contract set is now exactly `audit-http-sink.md`, `kustomize-layout.md`, `make-target-contract.md` (the speculative `contracts/make-targets.md` and `contracts/service-config.md` files are no longer present in the working tree). `plan.md` §Documentation block + §Phase 1 Contracts subsection now list those three contracts and ONLY those three; `kustomize-layout.md` is now explicitly enumerated as the authoritative reference for FR-020…FR-027 and FR-040…FR-043. The per-service `auditor.*` config block (FR-060) is authoritatively documented in `audit-http-sink.md` §5 (the package that owns the wire format also owns the configuration surface) — no separate `service-config.md` exists.

**F-T6A (Track A · MEDIUM) — Test file names pinned across plan, research, contracts, and data-model.** LLD-0 had a name drift: the plan's `tests/system/kind/` block used the longer, narrative names `us3_kind_wait_recovery_test.go` / `us4_kind_down_idempotent_test.go` / `us5_manifest_regression_matrix_test.go` while `contracts/make-target-contract.md` and `contracts/kustomize-layout.md` used the shorter `us3_wait_diagnostics_test.go` / `us4_idempotent_down_test.go` / `us5_manifest_regression_test.go`; `data-model.md` followed the contract names. LLD-1 chose the **plan's narrative names** as canonical (they are more descriptive of what each test asserts and the `_matrix_` suffix on US-5 is informative for a six-row regression fixture) and reconciled the contracts + data-model **up** to that choice:

| Story | Canonical name (LLD-1) | LLD-0 sources of drift |
|-------|------------------------|------------------------|
| US-1 | `tests/system/kind/us1_kind_up_smoke_test.go` | (no drift — both plan + contracts agreed) |
| US-2 | `tests/system/us2_audit_http_sink_test.go` (`//go:build system`, default gate — see F-T1A) | plan + data-model said `tests/system/us2_audit_http_sink_test.go`; `contracts/audit-http-sink.md` §8 said `tests/system/kind/us2_demo_flow_audit_test.go` (rejected — see F-T1A) |
| US-3 | `tests/system/kind/us3_kind_wait_recovery_test.go` | plan said `us3_kind_wait_recovery_test.go`; contracts said `us3_wait_diagnostics_test.go` |
| US-4 | `tests/system/kind/us4_kind_down_idempotent_test.go` | plan said `us4_kind_down_idempotent_test.go`; contracts said `us4_idempotent_down_test.go` |
| US-5 | `tests/system/kind/us5_manifest_regression_matrix_test.go` | plan said `us5_manifest_regression_matrix_test.go`; contracts + data-model said `us5_manifest_regression_test.go` |

Updated artefacts in this cycle: `contracts/make-target-contract.md` (Diagnostic Format footer + Cross-target invariants + Test mapping table — all LLD-0 short names → canonical long names), `contracts/kustomize-layout.md` §9 (US-5 row), `data-model.md` §Validation rules (US-5 reference). `plan.md` §Project Structure and `research.md` §R7 are already canonical from LLD-0.

**F-T7A (Track A · LOW/MEDIUM) — `kind-deploy-stack` effect.** Pinned to a single `kubectl apply -k deploy/kustomize/dev/kind/` against the aggregation overlay (which composes `postgres/base` + four service bases + `dev/db-secrets/base` via `resources:`). This is the single canonical shape across `plan.md` §Decision 1 + §Project Structure narrative and `contracts/make-target-contract.md` §`kind-deploy-stack`. The earlier-drafted multi-apply variant was dropped together with the speculative `agentkeeper/` aggregation root.

**B-4 (Track B · MEDIUM) — Closure addendum / Revision History hygiene.** This Revision History section + the per-finding remediation tables above + the "LLD Closure Scope & Gating Policy" addendum at the bottom of this file (which now references both AGE-12 and AGE-13) are jointly the closure-hygiene artifact Track B Finding 4 asked for. No board approval is created here per the PE Approval Creation Policy.

### Post-Impl Cycle 1 remediations (per finding)

The following corrective actions were defined in this cycle. They land
as one cohesive commit set executed by the Software Engineer per
`tasks.md` §Phase 9 (Post-Impl Cycle 1 — FR-drift remediation +
Non-FR ride-along). Cycle 1 is a post-implementation cycle and consumes
1 / 5 of Batch 1 on the `re-plan-ledger`; LLD-stage re-plans (Track A /
Track B returns) are governed by Policy 9 and are NOT counted.

**Finding 1 (Codex CXR-H1 + QR-M1 dedup · FR-061 · High) — `pkg/audit/http_sink.go` event-ID lifecycle bug + `pkg/audit/multi.go` secondary-sink ID backfill gap.** Two co-located corrective edits (one root cause: the event ID is created server-side by the auditor *and* set client-side by the FileWriter primary; the wire contract requires echoing the FileWriter-assigned ID back to the auditor as `X-Agentkeeper-Request-Id` for log correlation, but the current code clears it before the retry loop reads it):

- **`pkg/audit/http_sink.go` (lines 213-249):** capture the inbound `event.ID` into a local variable BEFORE `event.ID = ""` (line 218); pass that captured ID into `doAttempt(ctx, endpoint, body, capturedID)` and into `recordSuccess` / `recordRejected` / `recordFailure`. The post-fix shape preserves the contract §1 Body invariant (the wire body still ships `id: ""` so the auditor populates server-side) AND the contract §1 Headers invariant (the request still carries `X-Agentkeeper-Request-Id: <event.id>`). The dead `if eventID != ""` branch at lines 297-299 becomes provably live again under the new lifecycle.
- **`pkg/audit/multi.go` (`Write`, lines 80-93):** after the primary `Write` succeeds and assigns `primary.ID`, set `e.ID = primary.ID` BEFORE delegating to each secondary sink. Today the secondary HTTP sink receives the un-populated `Event{ID: ""}` (because `FileWriter.Write` mutates a copy, not the original), so the `X-Agentkeeper-Request-Id` correlation fails twice: once in the http_sink `event.ID = ""` reset (Finding 1a) and once in the multi-auditor's failure to forward the assigned ID (this finding's root cause). Adding the `e.ID = primary.ID` line in `MultiAuditor.Write` (and a test in `multi_test.go` asserting the ID round-trip — see Cycle 1 catching-test set) closes the loop.

The natural companion catching test is QR-L5 / Finding 16 (X-Agentkeeper-Request-Id assertion in `tests/system/us2_audit_http_sink_test.go`); both fold into the same SE PR.

**Finding 2 (QR-M2 · FR-006 + FR-200 · Medium) — `kind/scripts/deploy-stack.sh` exit-code drift.** Bash semantics: `$?` inside the `then` branch of `if ! cmd; then ...` always evaluates to `0` because the negated test succeeded (the original command's exit code is consumed by `if !`). The current shape at lines 33-38 reports `kubectl apply -k failed (exit 0)` and exits 0 even when the apply failed — a literal violation of FR-006 ("Failure of any step MUST abort the orchestration with a non-zero exit code") and FR-200 ("silent failure paths in the Make-target diagnostics are forbidden"). Corrective shape (without `set -e` interaction issues):

```bash
local rc=0
kubectl --context "kind-${KIND_CLUSTER_NAME}" apply -k "${OVERLAY}" || rc=$?
if [[ ${rc} -ne 0 ]]; then
    echo "kind-deploy-stack: kubectl apply -k failed (exit ${rc})" >&2
    exit "${rc}"
fi
```

The `|| rc=$?` form captures the actual exit code without tripping `set -euo pipefail` (the `||` short-circuit treats the failure as handled). A new unit-style bash assertion test under `kind/scripts/deploy-stack_test.sh` (or a focused subtest in the existing US-1 `tests/system/kind/us1_kind_up_smoke_test.go` that injects a deliberately bad overlay and asserts the script exits non-zero with the failure-summary line) is the catching test for this FR-drift.

**Finding 3 (CISO-M1 · FR-064 · Medium / CWE-693) — broker egress NetworkPolicy missing `client-auditor:8088`.** Add a fourth egress rule to `deploy/kustomize/secret-broker/base/networkpolicy.yaml` after the existing DNS / session-manager / client-admin egress rules:

```yaml
    - to:
        - podSelector:
            matchLabels:
              app: client-auditor
      ports:
        - protocol: TCP
          port: 8088
```

The auditor's existing ingress rule (already present on the auditor base from FR-026 / Q1=A) admits traffic from peers carrying `agentkeeper.io/role: internal-service` — the broker pod template already carries that label (T026 / Phase 3) so the symmetric policy posture is satisfied once the egress rule lands. After this manifest change `make kustomize-regenerate` MUST run and the regenerated OpenBao golden file MUST be committed (FR-027 / R9 / Cycle 1 §Decision 9 cadence). The catching test fixture is row 6 of `tests/system/kind/us5_manifest_regression_matrix_test.go` extended with a seventh row that drops the new egress rule and asserts the canonical `networkpolicy-drop` 3-line diagnostic on a peer auditor POST — but because Kind's default `kindnetd` CNI does not enforce NetworkPolicies (per Finding 3 rationale; Calico/Cilium-strict are needed), the catching test is documented as `t.Skipf("kindnetd does not enforce NP — manual verification required for Calico/Cilium overlays")` so it stays an explicit reviewer-visible artifact rather than silently green.

**Finding 4 (QR-L1 · FR-061 · Low) — `MultiAuditor.Health()` violates the primary-gating invariant.** `audit-http-sink.md §4 Health` pins: *"the primary is the gating signal for `/healthz` semantics; a secondary HTTP-sink degradation surfaces only via metrics + log."* Current code at `pkg/audit/multi.go:140-154` AND-composes every constituent sink's `Healthy` and writes the AND result onto BOTH `Healthy` AND `WriterReady` — so a healthy file primary + an unhealthy HTTP secondary reports composite `WriterReady=false`, falsely degrading `/healthz`. Corrective shape:

```go
func (m *MultiAuditor) Health() HealthStatus {
    status := m.sinks[0].Health()
    // Best-effort secondary check: log degradation but do NOT downgrade
    // the primary's gating signal. Per audit-http-sink.md §4 Health,
    // /healthz reflects the durability tier (primary), and secondary
    // sink degradation surfaces via audit_multi_sink_failures_total
    // + audit.multi.sink_failure log only.
    for i := 1; i < len(m.sinks); i++ {
        if !m.sinks[i].Health().Healthy {
            m.logger.Warn("audit.multi.secondary_unhealthy", zap.Int("sink_index", i))
        }
    }
    return status
}
```

Catching test: `TestMultiAuditor_HealthGatesOnPrimary` in `pkg/audit/multi_test.go` asserts that an unhealthy stub secondary does NOT flip `Healthy=false` or `WriterReady=false` on the composite result.

**Finding 5 (CR-H1 + Codex CXR-V1 dedup · Non-FR / Critical-bookkeeping) — `tasks.md` 23 unchecked boxes despite full implementation.** T050-T070 (Phase 4 / US-2) and T080-T081 (Phase 5 / US-3) carry `- [ ]` markers despite the Phase 4 commit (`bf63721 implement phase 4 - US-2 file-provider demo flow + central audit pipeline`) and Phase 5 commit (`34a47b9 implement phase 5 - US-3 standalone kind-wait + diagnostic loop`) at HEAD `088632a` having shipped them. Cycle 1 flips them to `[X]` as part of the bookkeeping commit set; this is a `chore(specs)` artefact-hygiene fix, NOT a fresh implementation phase. The flip is a Phase 9 task (T140) so the audit trail is single-commit-attributable.

**Finding 6 (QR-H1 · Non-FR / High) — OpenBao overlay leaks dev-only encryption-key Secret literal.** PO PRD Conformance Gate classified this Non-FR because FR-042's text-literal scope lists only the Kind-only Postgres manifest set + `client-admin-db` / `session-manager-db` Secrets — not the broker base's `secret-broker-encryption-key`. The PO verdict notes the long-term resolution is FR-081 operator gate (out of this PRD's scope). For Cycle 1, the corrective action is documentation only: extend `deploy/kustomize/secret-broker/overlays/openbao/README.md` with a paragraph flagging that the inherited DEV-only encryption-key Secret is a placeholder for the FR-081 operator gate and that production overlays MUST replace it via cert-manager + a real KMS. The optional `delete` patch on the Secret in the overlay is deferred to FR-081 — adding it here would require a contract change in `kustomize-layout.md §2.4` (the broker base owns the in-base resolvability invariant) which is out of Cycle 1 scope.

**Finding 7 (CR-M1 · Non-FR / Medium) — `dev/kind/auditor-config-patch.yaml` 144-LOC duplication.** `kustomize-layout.md §4 Note` documents two equivalent shapes for injecting `auditor.base_url` into per-service ConfigMaps: (a) one strategic-merge patch per ConfigMap with the full `data.config.yaml` value re-rendered (more verbose) OR (b) `configMapGenerator` with `behavior: merge` (preferred — Kustomize handles the YAML merge). The implementer chose (a) at T039 / Phase 3, producing 144 LOC of duplicated config across the three calling services. Cycle 1 refactors to shape (b):

- `deploy/kustomize/dev/kind/kustomization.yaml` adds three `configMapGenerator` entries (`client-admin-config`, `session-manager-config`, `secret-broker-config`) each with `behavior: merge` and a small `literals: [config.yaml=...]` (or `files:` if cleaner) injecting only the `auditor:` block.
- `deploy/kustomize/dev/kind/auditor-config-patch.yaml` is deleted.
- The US-1 system test (T010 / T044) assertions on the post-render ConfigMap shape MUST still pass against the new generator-merged output.

This is a maintainability-hygiene refactor with no functional surface change.

**Finding 8 (CR-L1 · Non-FR / Low) — `audit-http-sink.md §3` HTTPConfig 5-vs-7 field count drift.** The contract pins five fields: `BaseURL`, `Timeout`, `MaxAttempts`, `Backoffs`, `HTTPClient`. The shipped `pkg/audit/auditor.go` `HTTPConfig` struct adds two more fields — `Service` and `Version` — populated by each calling service's `cmd/<service>/main.go` so the HTTP sink can render the contract §1 `User-Agent: agentkeeper-audit/<service>/<version>` header. The two extra fields ARE necessary (the contract §1 header is fixed text and SHOULD include service identity for per-service auditor-side correlation) — they belong in `HTTPConfig`, not in `AuditorConfig` (which is the per-service business-config shape). Corrective action: update contract §3 to add the two fields with their semantics, and update §5 if the per-service helper signature changes. The tasks.md SE-task is a contract-text edit only; no code change.

**Finding 9 (CR-L2 · Non-FR / Low) — `kustomize-layout.md §4` `commonLabels:` → `labels:` (Kustomize v5).** The Kustomize v5 release deprecated `commonLabels:` in favour of `labels:` (an array of `{pairs: {...}, includeSelectors: true|false}` maps). The shipped `deploy/kustomize/dev/kind/kustomization.yaml` and `deploy/kustomize/postgres/base/kustomization.yaml` use the modern `labels:` form (matching the implementation's Kustomize-v5 dependency); the contract text still spells `commonLabels:`. Corrective action: update §4 + §6 + §7 contract text to the modern `labels:` form so reviewers don't flag a false drift on follow-up work.

**Finding 10 (CR-L3 · Non-FR / Low) — `kustomize-layout.md §4` patch shape lacks `target:` selector.** The shipped `dev/kind/kustomization.yaml` patch entry uses the modern `patches: [{path: …, target: {kind: ConfigMap, labelSelector: …}}]` shape; the contract text shows `patches: [{path: ..., target: {kind: ConfigMap, labelSelector: ...}}]` already in §4 lines 208-213 BUT the legacy `patchesStrategicMerge:` shape is still hinted in the surrounding narrative. Corrective action: explicitly call out that the modern `patches:` + `target:` shape is the canonical form and remove any residual legacy hints.

**Finding 11 (CR-L4 · Non-FR / Low) — `make test-kind` timeout 40 m vs 20 m drift.** The shipped `Makefile:307-308` uses `-timeout=40m` (the actual measured wall-clock for a clean `make test-kind` run is ≈ 510 s ≈ 8.5 min, but the 5-test suite under timeout pressure occasionally hits 25-30 min on CI hardware). Plan §Decision 8 + tasks.md T019 say `-timeout=20m`. Cycle 1 reconciles plan-text + tasks-text DOWN to 40 m to match the shipped Makefile (the alternative — narrowing the Makefile back to 20 m — would risk flake). The change is a documentation alignment only; no code touches.

**Finding 12 (CR-L5 · Non-FR / Low) — `make-target-contract.md` `assert_provider` exit code drift (64 vs 1).** The contract Global variables block (line 40-41) says invalid PROVIDER MUST exit 64 (`EX_USAGE`); the shipped `kind/scripts/lib.sh` `assert_provider()` exits 1. Plan §Decision 6 rationalises the exit-1 shape (FR-080 only requires a "clear diagnostic", not a specific exit code). Cycle 1 reconciles contract text DOWN to exit 1 to match the implementation.

**Finding 13 (QR-L2 · Non-FR / Low) — `MultiAuditor.WriteBatch` missing OTel span.** `pkg/audit/multi.go:74-78` (`Write`) emits an `audit.MultiAuditor.Write` span; `pkg/audit/multi.go:102-113` (`WriteBatch`) does not. Add a parallel `audit.MultiAuditor.WriteBatch` span with attributes `{batch_size: len(events), sinks_count: len(m.sinks)}`. Catching test: `TestMultiAuditor_WriteBatchEmitsSpan` in `multi_test.go`.

**Finding 14 (QR-L3 · Non-FR / Low) — `pkg/audit/http_sink.go:256-273` inner `break` inside `switch` nested in `for`.** Bash-Go quirk: `break` inside a `switch` exits the switch, NOT the surrounding `for`. The current code uses `break` to fall through to the post-loop `recordFailure`/`exhausted:` block, which is correct (the `goto exhausted` on line 271 is the actual loop-exit). The defect is readability, not correctness. Add a clarifying comment:

```go
case attempt == s.cfg.MaxAttempts:
    // Bare `break` exits the switch; the surrounding for-loop terminates
    // naturally on the next iteration check. Falls through to `exhausted:`.
    break
```

Or refactor to `goto exhausted` for symmetry with the existing line 271 path. Implementer chooses — both satisfy the readability gate.

**Finding 15 (QR-L4 · Non-FR / Low) — postgres StatefulSet missing pod-level `runAsNonRoot`/`runAsUser`/`runAsGroup`.** The DEV-only Postgres StatefulSet at `deploy/kustomize/postgres/base/statefulset.yaml:14-18` does not set pod-level securityContext. Rationale: the `postgres:18-alpine` image's initdb step needs to chown the data directory before dropping privilege; tightening `runAsNonRoot` at the pod level breaks the init flow. Add a one-line YAML comment explaining the DEV-only initdb chown rationale so future reviewers see the intent. (A future operator-managed production deployment will use a hardened Postgres operator that handles initdb under separate identity — out of scope for this PRD.)

**Finding 16 (QR-L5 · Non-FR / Low) — `tests/system/us2_audit_http_sink_test.go:151-204` lacks `X-Agentkeeper-Request-Id` correlation assertion.** Natural companion to Finding 1's FR-drift fix. After Finding 1 lands, the broker's HTTP sink emits `X-Agentkeeper-Request-Id: <FileWriter-assigned ID>`. Extend the US-2 test with one assertion: capture the `X-Agentkeeper-Request-Id` header on the auditor's ingress side (the test's `httptest.Server` or auditorcontainer fixture exposes incoming request headers) and assert it matches the FileWriter-assigned ID stored in the auditor's persisted JSONL. This is the catching test that would have caught Finding 1 had it existed in Phase 4.

**Finding 17 (QR-L6 · Non-FR / Low) — postgres initdb `<<-EOSQL` heredoc shell-expands `${POSTGRES_USER}`.** `deploy/kustomize/postgres/base/initdb-configmap.yaml:24-31` uses an unquoted heredoc terminator. The `${POSTGRES_USER}` expansion inside the heredoc body is consumed by the postgres entrypoint's bash shell, NOT psql — so it's pre-expanded from the `POSTGRES_USER` env var (which comes from a controlled DEV-only Secret). The current shape is functionally correct on Kind and matches the existing `deploy/postgres-init/01-create-admin-db.sh` semantics. Defensive cleanup: change `<<-EOSQL` → `<<-'EOSQL'` (quoted terminator disables shell expansion) AND switch `${POSTGRES_USER}` to psql's `:USER` variable substitution via `psql -v USER="${POSTGRES_USER}"`. The change is purely defensive — the controlled Secret means the original shape isn't exploitable, but the quoted form removes a future foot-gun.

## Summary

Ship a single-command Kind bring-up of the Agentkeeper file-provider stack
that contributors can run from a clean machine in under 10 minutes
(SC-001). The deliverable is three layers cut along the spec's FR-A / FR-B
/ FR-C / FR-D / FR-E / FR-F partitioning:

1. **A new `make kind-*` contract** (FR-A, twelve targets) decomposed into
   small, idempotent Bash helpers under a new `kind/` directory. The
   Make recipes are thin orchestrators; the helpers (`kind/scripts/*.sh`)
   carry the conditional logic, ordered-readiness loop, diagnostics, and
   the `PROVIDER` switch (FR-080). `kind-wait` is standalone-runnable
   (FR-007) so the contributor's debugging loop is "re-run a target"
   rather than "tear down and redo".
2. **Six concrete manifest fixes** (FR-B, FR-C) inside `deploy/kustomize/`
   that make `kubectl apply -k deploy/kustomize/**` actually apply on
   Kind: image-name regression on the two `agentkeeper:latest`
   Deployments, the rename `deploy/kustomize/base/` →
   `deploy/kustomize/client-auditor/base/` (FR-022), the missing PVCs +
   encryption-key Secret on the broker base (FR-023), the namespace pin
   (FR-024), the broker readiness-probe path (FR-025), the broker- and
   auditor-NetworkPolicy / pod-label gap (FR-026, Q1=A), a new kind-only
   `deploy/kustomize/postgres/base/` manifest set (FR-040), kind-only
   DB-credential Secrets + a kind-only encryption-key Secret (FR-041,
   FR-042), and a regenerated OpenBao overlay golden (FR-027).
3. **Restart-safe central audit ingest** (FR-D, Q2=A board override).
   `pkg/audit` gains an additive HTTP sink (`pkg/audit/http_sink.go`)
   plus a small composing `MultiAuditor` (`pkg/audit/multi.go`) that
   keeps the existing FileWriter as the per-pod fallback while POSTing
   each event to the central `client-auditor` `/v1/events` endpoint.
   Every calling service (`client-admin`, `session-manager`,
   `secret-broker`) gets a new `auditor.base_url` ConfigMap key; when
   set, the multi-auditor is wired; when unset (today's docker-compose
   path), the FileWriter behaviour is preserved unchanged. The
   reconciled NetworkPolicies (FR-064) permit service → auditor traffic.
   Layer-boundary (FR-202): the HTTP client lives in `pkg/audit`, not in
   service business logic.

`PROVIDER=file` is the only path that lands in this feature (Q3=B);
`PROVIDER=openbao` exits with a clear diagnostic pointing at the
follow-up issue (FR-082 / AGE-7). The `PROVIDER` knob exists in the
Make contract from day one so the follow-up is a drop-in delta. The
OpenBao overlay golden file (FR-027) is regenerated in the same change
so `make kustomize-check` stays green after the rename, the namespace
pin, and the new pod-template labels.

Test strategy honours Constitution Principle I and spec SC-005: each of
US-1…US-5 ships with at least one stored end-to-end system test
(`//go:build system` for the Testcontainers-resident US-2 audit-pipeline
test, `//go:build kind` for the four Kind-host tests). `make test-kind`
is added as an opt-in gate for the Kind-host tests; `make test-system`
remains the default Testcontainers gate (no regressions). Validation
gates `make fmt`, `make lint`, `make test-unit`, `make test-system`,
`make vulncheck`, AND `make kustomize-check` MUST continue to exit 0
post-merge (FR-G3 / SC-006).

## Technical Context

**Language/Version**: Go 1.26+ (per `go.mod`; latest stable per
constitution §Technical Standards). No Go version bump is introduced.

**Primary Dependencies**: no **new** Go dependencies. The HTTP sink uses
the standard library (`net/http`, `encoding/json`, `context`, `time`,
`go.uber.org/zap`, `go.opentelemetry.io/otel`) — all already direct
dependencies of `pkg/audit`. The `client-auditor` ingress contract
(`POST /v1/events`, `POST /v1/events/batch`) already exists at
`internal/auditor/transport/http/routes.go:21` and `:22`; the broker /
admin / session services consume it as HTTP clients only. New
host-side tooling: `kind` v0.20+, `kubectl` v1.29+, `bash` 4+, `make`,
`docker` 20.10+ (documented in `docs/kind.md` per FR-100). No
host-side `helm` or `cert-manager` is required for the file path
(spec §Edge Cases — "Cluster-wide platform add-ons not present").

**Storage**:

- **Kind-only Postgres** (FR-040 / FR-C): an in-cluster
  `StatefulSet` ships under `deploy/kustomize/postgres/base/` with one
  `PersistentVolumeClaim` (default `standard` StorageClass, Kind's
  Rancher local-path provisioner per spec §Assumptions) and an
  `initdb` ConfigMap that creates both `agentkeeper_admin` and
  `agentkeeper_session` on first boot (mirroring the existing
  `deploy/postgres-init/01-create-admin-db.sh` semantics).
- **Existing PVCs preserved**: `secret-broker-audit`,
  `secret-broker-secrets`, and `client-auditor-data` already exist as
  PVC manifests on disk; the broker base just needs to *list* them in
  its `kustomization.yaml` (FR-023).
- **No new persistent stores** outside the kind-only Postgres set and
  the broker base PVC listings.

**Testing**: Go `testing` + `testify` + `Testcontainers-go` for the
existing system suite. Two new test surfaces:

- **Stored Testcontainers system test** for US-2 (Q2=A audit pipeline)
  under `tests/system/us2_audit_http_sink_test.go` (`//go:build
  system`). Spins up: (a) `postgres:18-alpine` via the existing
  `pgcontainer.Start` helper; (b) the `client-auditor` binary via
  `internal/testutil/auditorcontainer/` (new helper, mirrors the
  existing `pgcontainer` shape); (c) one in-process `secret-broker` (or
  the broker binary, decided in tasks) configured with the auditor's
  ephemeral host port; walks the FR-061 demo flow; asserts the
  auditor's `/v1/events` ingest fires (counter increments) AND the
  auditor's persisted JSONL file contains the expected events. This
  satisfies SC-003 + SC-005 for US-2 *via Testcontainers* (constitution
  Principle I literal compliance).
- **Stored Kind-host system tests** for US-1 / US-3 / US-4 / US-5 under
  `tests/system/kind/` (`//go:build kind`). They invoke the real
  host-side `make kind-*` targets via `os/exec` and assert exit codes
  + diagnostic substrings. They are NOT gated by `make test-system`
  (Docker-in-Docker spinning Kind is materially more complex without
  changing the test signal — see Complexity Tracking row 1). They are
  gated by a new `make test-kind` target documented in `docs/kind.md`
  and run in the contributor's local loop and an opt-in CI workflow
  (the CI workflow is *not* added in this PRD per spec §Out of Scope).

**Target Platform**: Linux containers on Kubernetes for the runtime
services (no change). New contributor-facing Kind path runs on
macOS / Linux / WSL2 hosts with Docker Desktop or Docker Engine.

**Project Type**: Multi-service Go repository (existing) plus a new
manifest set + a new contributor-facing Make/Kind toolchain. No new
service binary is introduced.

**Performance Goals**:

- SC-001: `make tools && make kind-up` completes in **< 10 min**
  wall-clock on a typical developer laptop with the documented
  prerequisites met. This budget covers Kind cluster create (~30 s),
  four `docker build` invocations (~3–5 min cold cache), `kind load
  docker-image` x4 (~30–60 s), Kustomize apply (~15 s), and ordered
  readiness wait (~60 s).
- SC-002: every `/healthz` returns 2xx within **1 s** via
  `make kind-port-forward` after `kind-up` returns 0.
- HTTP-sink emission latency: p99 < 50 ms steady-state when the
  auditor is co-located in the same cluster. Bounded retry budget
  caps end-to-end emission per the contract in
  `contracts/audit-http-sink.md` §2: **MaxAttempts = 4** (1 initial +
  3 retries), explicit backoff schedule **[100 ms, 500 ms, 2 s]** with
  ±20 % symmetric jitter, per-attempt **HTTP timeout 5 s**. Worst-case
  total ≈ 4 × 5 s + (100 ms + 500 ms + 2 s) × 1.2 ≈ 23.1 s, but the
  sink MUST respect `ctx.Done()` between attempts so the calling
  goroutine's context (typically 5–10 s for broker / session-manager
  request paths) bounds wall time well below the worst case.

**Constraints**:

- **Layer separation (FR-202, Constitution Principle III)** —
  `pkg/audit` is the only package that may import `net/http` for the
  audit egress path. Service business logic (`internal/admin/...`,
  `internal/session/...`, `internal/broker/...`) MUST consume the
  `audit.Auditor` interface only.
- **No silent failure (FR-200, Constitution Principle V)** — the
  HTTP sink, the Make-target diagnostics (`kind-wait`, `kind-up`),
  and the `PROVIDER=openbao` exit path all fail loudly with an
  actionable diagnostic line. The HTTP sink's "drop after retry
  exhaustion" is logged at `Error` level (`audit.http.failed`) and
  bumps the `audit_http_emit_total{status="failure"}` counter
  (per contract §6) — drop is loud, not silent.
- **Existing `make kustomize-check` stays green (FR-027 / SC-006)**
  — the OpenBao overlay golden file is regenerated in the same
  change. Any future LLD review or implementation must run
  `make kustomize-regenerate` after touching `deploy/kustomize/**`
  paths and commit the regenerated golden.
- **Q3=B scope envelope** — no cert-manager, no Stakater Reloader,
  no `agentkeeper-ca` ClusterIssuer, no in-cluster OpenBao
  Deployment, no KV-v2 / JWT-auth bootstrap. Those are explicitly
  the FR-082 / AGE-7 follow-up.
- **No production-path regressions** — the kind-only Postgres
  StatefulSet + its `postgres-credentials` Secret, the two
  DEV-only DB-credential Secrets (`client-admin-db`,
  `session-manager-db`), and the broker-base
  `secret-broker-encryption-key` DEV stub all carry the
  `agentkeeper.io/dev-only: "true"` label AND a top-of-file
  `# DEV-ONLY — do not apply to production` comment in every
  manifest (FR-042). The DEV-only Secrets and Postgres live under
  `deploy/kustomize/postgres/base/` and
  `deploy/kustomize/dev/db-secrets/base/`; the `dev/kind/`
  aggregation overlay propagates the dev-only label via
  `commonLabels` so production overlays remain physically separated
  (per `contracts/kustomize-layout.md` §8).

**Scale/Scope**:

- 12 new Make targets (FR-002 contract).
- 1 new top-level `kind/` directory (1 cluster spec + 6 helper
  scripts).
- 6 manifest gaps closed across 4 service bases + 1 new
  `postgres/base/` + 1 new `dev/db-secrets/base/` + 1 new
  `dev/kind/` aggregation overlay.
- ~150 LOC of new Go production code split across `pkg/audit`
  (HTTP sink + multi-auditor + constructor) and `cmd/{client-admin,
  session-manager, secret-broker}` (config-loading wiring for the
  new `auditor.base_url` knob).
- ~600 LOC of new Go test code (1 Testcontainers-based US-2 system
  test, 4 Kind-host system tests under a new build tag, plus unit
  tests for the HTTP sink, the multi-auditor, and the
  `auditor.base_url` config parsing on each service).
- 1 new `docs/kind.md` (~250 lines) covering FR-100's matrix.

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Principle | Status | Rationale |
|-----------|--------|-----------|
| **I. Test-First Delivery** | PASS | Each of US-1…US-5 has at least one stored end-to-end system test. **US-2 (audit pipeline)** is fully Testcontainers-based at `tests/system/us2_audit_http_sink_test.go` (`//go:build system`, runs inside `make test-system`) — Postgres + the `client-auditor` binary + the new HTTP sink end-to-end. **US-1 / US-3 / US-4 / US-5** are stored Go tests at `tests/system/kind/` (`//go:build kind`, gated by the new `make test-kind` opt-in target) that invoke the real host `make kind-*` targets via `os/exec` against a real Kind cluster — Testcontainers-style discipline (stored Go test, realistic dependency, asserts behavioural outcome) but with the host's `kind` binary as the dependency rather than a Testcontainers container, because Kind itself *is* a Docker-in-Docker tool and standing it up inside another Testcontainer is materially more complex without changing the test signal (see Complexity Tracking row 1). TDD ordering: every new file is preceded by a failing unit test (HTTP sink, multi-auditor, `auditor.base_url` parsing on each service config), and each Kind-host system test lands as a failing skeleton before its underlying Make target / manifest fix is implemented (Phase 4 §Tasks ordering). |
| **II. Simple, Production-Grade Design** | PASS | No new packages or interfaces are introduced beyond the minimum needed to satisfy FR-061 + FR-202. The audit HTTP sink is a single Go file (`pkg/audit/http_sink.go`) implementing the existing `audit.Auditor` interface; the `MultiAuditor` (`pkg/audit/multi.go`) is a 30-line composer that fans `Write` / `WriteBatch` / `Close` / `Health` to an ordered `[]Auditor`. Two simpler alternatives considered and rejected: (a) **Wrap `FileWriter` directly with HTTP-emit-on-write** — rejected because it forces every consumer to take the HTTP behaviour and breaks the "additive when configured" semantics in FR-061; (b) **Add a separate goroutine pump that tails the JSONL file** — rejected because it adds a fan-out asynchrony layer (channel + buffer + worker) and would lose the synchronous "events arrive at the auditor in the same order they're recorded locally" property that SC-003 leans on. The Make/Kind contract is twelve thin recipes that delegate to single-responsibility Bash helpers under `kind/scripts/` — no Go orchestrator, no operator, no Helm chart. The kind-only Postgres set is a single `StatefulSet` + `Service` + `initdb` ConfigMap (no operator, no high-availability, no chart). |
| **III. Explicit Layer Boundaries** | PASS | The audit HTTP sink is sited in `pkg/audit` (infrastructure layer). Service business logic (`internal/admin/...`, `internal/session/...`, `internal/broker/...`) consumes the existing `audit.Auditor` interface only; no new HTTP client is acquired in any business package (FR-202 asserted by a `golangci-lint` `forbidigo` rule documented in `contracts/audit-http-sink.md` §6). The Kind manifests live entirely under `deploy/kustomize/**` and `kind/`; no Go code references manifest paths or assumes Kind-vs-production execution context. The `PROVIDER` switch is a Make-level binary (`PROVIDER=file` vs `PROVIDER=openbao`); the value is read by `kind/scripts/lib.sh` only — no runtime Go code branches on it. |
| **IV. Interface-Driven Composition** | PASS | The single new seam is at `pkg/audit/auditor.go`'s `Auditor` interface, which already exists; the HTTP sink and the `MultiAuditor` both implement it. No speculative interface is introduced in `cmd/*` — service-side wiring is a per-service private `newAuditor(cfg, logger)` helper that builds `audit.NewFileAuditor(...)` and (when `cfg.Auditor.BaseURL` is set) wraps it with `audit.NewHTTPAuditor(...)` via `audit.NewMultiAuditor(...)`. There is **no** new top-level `audit.NewAuditor(...)` constructor — see `contracts/audit-http-sink.md` §3 + §5 for the canonical Go API. The `PROVIDER` knob is a Make-level switch backed by helper-script branching, not a Go interface seam (the `openbao` follow-up will plug in at the manifest layer, not at any Go interface). |
| **V. Security, Errors, and Observability** | PASS | **Security**: kind-only DB-credential Secrets (under `deploy/kustomize/dev/db-secrets/base/`), the kind-only Postgres credentials Secret (under `deploy/kustomize/postgres/base/`), and the broker-base DEV-only encryption-key Secret all carry the `agentkeeper.io/dev-only: "true"` label so production overlays cannot consume them by accident (FR-042). NetworkPolicies are reconciled (FR-026 / Q1=A) instead of dropped on Kind — strict broker + auditor ingress rules are exercised. The HTTP sink rejects non-2xx responses and never silently drops events without an Error log + counter bump. **Errors**: every Make target has an explicit non-zero exit + a one-line diagnostic naming the failing resource (FR-007, FR-200). The `PROVIDER=openbao` path exits with a clear pointer at the follow-up issue (FR-080) — no silent fallback. **Observability** (per `contracts/audit-http-sink.md` §6 — single source of truth): the HTTP sink emits `audit_http_emit_total{status=success\|retry\|failure\|rejected}` counter, `audit_http_emit_duration_seconds` histogram (labelled by `status` ∈ {`success`, `failure`, `rejected`}), `audit_http_emit_attempts` histogram (no labels — distribution of attempts per Write), and `audit_multi_sink_failures_total{sink_index, error_kind}` counter on the composing `MultiAuditor`. Structured Zap logs use the keys `audit.http.emit` (Info), `audit.http.retry` (Warn), `audit.http.failed` (Error), `audit.http.rejected` (Warn), and `audit.multi.sink_failure` (Warn). Span names: `audit.HTTPSink.Write` and `audit.MultiAuditor.Write`. The `client-auditor`'s existing `/healthz` and emitted-events counter are unchanged. |
| **Toolchain (Technical Standards)** | PASS | Required Make targets unchanged (`build`, `test`, `test-unit`, `test-system`, `lint`, `fmt`, `vulncheck`, `all`, `kustomize-check`, `kustomize-regenerate`). New targets are *additive*: `kind-create`, `kind-build`, `kind-load`, `kind-load-infra`, `kind-deploy-platform`, `kind-deploy-stack`, `kind-up-kustomize`, `kind-wait`, `kind-up`, `kind-down`, `kind-status`, `kind-port-forward`, plus the opt-in `test-kind`. `cobra`, `viper`, `zap`, OpenTelemetry, `testify`, `golangci-lint`, `gofmt`, `goimports` are all already wired and unchanged. |

**Complexity Tracking**: one justified deviation (Kind-host system tests
are not Testcontainers-resident). All other principles pass clean.

## Project Structure

### Documentation (this feature)

```text
specs/010-kind-up-dev/
├── plan.md              # This file (Phase 2 output of /speckit-plan)
├── research.md          # Phase 0 output — kind cluster spec, audit-sink design, manifest fix decisions
├── data-model.md        # Phase 1 output — entities (kind cluster, manifest set, audit pipeline, etc.)
├── quickstart.md        # Phase 1 output — contributor-facing run sheet (the runnable §6 of FR-100)
├── contracts/
│   ├── make-target-contract.md  # Phase 1 output — twelve Make targets: inputs, outputs, exit codes, idempotency, diagnostic format, test mapping
│   ├── audit-http-sink.md       # Phase 1 output — HTTP sink contract (POST /v1/events, retry, metrics) + per-service `auditor.*` config block (§5)
│   └── kustomize-layout.md      # Phase 1 output — post-feature `deploy/kustomize/` layout, per-base resource lists, FR-026 label matrix, `dev/kind/` aggregation overlay, postgres + dev/db-secrets bases
├── checklists/
│   └── requirements.md          # Created at /speckit-specify time (PO phase)
└── tasks.md             # Phase 2 output (NOT created by /speckit-plan — generated by /speckit-tasks after board LLD approval)
```

### Source Code (repository root — edit + new surfaces)

```text
# --- New top-level Make/Kind toolchain ---
kind/                                                    # NEW dir (FR-A scaffolding)
├── cluster.yaml                                         # NEW (FR-001 — Kind v1alpha4 cluster spec; single-node, default StorageClass)
└── scripts/
    ├── lib.sh                                           # NEW — shared bash helpers (kubectl wrapper, namespace ensure, PROVIDER guard)
    ├── wait.sh                                          # NEW (FR-007 — standalone-runnable ordered readiness with per-milestone log lines + diagnostic on failure)
    ├── status.sh                                        # NEW (FR-009 — one-shot Deployments/PVCs/Services health table)
    ├── port-forward.sh                                  # NEW (FR-010 — multiplex broker:8080, admin:8081, session:8082, auditor:8088)
    ├── deploy-stack.sh                                  # NEW (FR-A — Kustomize apply orchestration; PROVIDER-aware)
    └── diagnose.sh                                      # NEW (FR-B/SC-004 — failure-mode → suggested-command map for kind-wait)

# --- Makefile (extended; existing targets preserved) ---
Makefile                                                 # EDIT — add 13 new targets (12 kind-* + test-kind); preserve `all`, existing recipes, `kustomize-check`

# --- Manifest fixes (FR-B / FR-C / FR-D) ---
deploy/kustomize/base/                                   # RENAME to deploy/kustomize/client-auditor/base/ (FR-022)
deploy/kustomize/client-auditor/base/
├── deployment.yaml                                      # EDIT (FR-020 — image: agentkeeper:latest → client-auditor:latest; FR-021 — imagePullPolicy: IfNotPresent)
├── networkpolicy.yaml                                   # PRESERVED (already permits agentkeeper.io/role: internal-service ingress; no edit)
├── service.yaml, configmap.yaml, pvc.yaml               # PRESERVED (moved with rename)
└── kustomization.yaml                                   # PRESERVED (FR-024 namespace: agentkeeper added)

deploy/kustomize/client-admin/base/
├── deployment.yaml                                      # EDIT (FR-020 — image: agentkeeper:latest → client-admin:latest; FR-021 — imagePullPolicy: IfNotPresent; FR-026 — pod-template labels role: broker-client + agentkeeper.io/role: internal-service; new env AGENTKEEPER_AUDIT_BASE_URL via configmap)
└── kustomization.yaml                                   # EDIT (FR-024 — namespace: agentkeeper)

deploy/kustomize/session-manager/base/
├── deployment.yaml                                      # EDIT (FR-026 — pod-template labels role: broker-client + agentkeeper.io/role: internal-service; new env AGENTKEEPER_AUDIT_BASE_URL via configmap)
└── kustomization.yaml                                   # EDIT (FR-024 — namespace: agentkeeper)

deploy/kustomize/secret-broker/base/
├── deployment.yaml                                      # EDIT (FR-025 — readinessProbe → /readyz; FR-026 — pod-template labels role: broker-client + agentkeeper.io/role: internal-service; new env AGENTKEEPER_AUDITOR_BASE_URL via configmap)
├── configmap.yaml                                       # EDIT (FR-060 — auditor.base_url config key; final value injected by the dev/kind/ overlay's configMapGenerator entries with behavior: merge)
├── networkpolicy.yaml                                   # EDIT (FR-064 — egress to client-auditor:8088; dev/kind/ overlay adds egress to postgres:5432)
├── pvc-audit.yaml                                       # NEW (FR-023 — secret-broker-audit PVC; per kustomize-layout.md §1)
├── pvc-secrets.yaml                                     # NEW (FR-023 — secret-broker-secrets PVC; per kustomize-layout.md §1)
├── secret-encryption-key.yaml                           # NEW (FR-023 — secret-broker-encryption-key DEV-only stub; satisfies the in-base resolvability invariant from kustomize-layout.md §2.4; production overlays replace this Secret value)
└── kustomization.yaml                                   # EDIT (FR-023 — list pvc-audit.yaml + pvc-secrets.yaml + secret-encryption-key.yaml; FR-024 — namespace: agentkeeper)

deploy/kustomize/secret-broker/overlays/openbao/
├── overlay-rendered.golden.yaml                        # REGENERATED (FR-027 — `make kustomize-regenerate` after rename + namespace pin + label additions)
└── README.md                                           # EDIT — update path references after FR-022 rename

# --- New kind-only Postgres base (FR-C / FR-040) ---
# Per contracts/kustomize-layout.md §6.
deploy/kustomize/postgres/base/                          # NEW dir (DEV-only)
├── statefulset.yaml                                     # NEW — postgres:18-alpine StatefulSet, 1 PVC via volumeClaimTemplates, envFrom postgres-credentials Secret (POSTGRES_USER, POSTGRES_PASSWORD, POSTGRES_DB)
├── service.yaml                                         # NEW — ClusterIP postgres:5432
├── initdb-configmap.yaml                                # NEW — CREATE DATABASE agentkeeper_admin (mirrors deploy/postgres-init/01-create-admin-db.sh)
├── secret-credentials.yaml                              # NEW (DEV-ONLY) — postgres-credentials Secret (POSTGRES_USER/PASSWORD/DB)
└── kustomization.yaml                                   # NEW — namespace: agentkeeper, commonLabels: agentkeeper.io/dev-only: "true"

# --- New DEV-only DB-credential Secrets (FR-C / FR-041) ---
# Per contracts/kustomize-layout.md §7. Lives under dev/db-secrets/base/
# (NOT under each service's base/) so production overlays cannot consume
# DEV credentials by accident (FR-042).
deploy/kustomize/dev/db-secrets/base/                    # NEW dir (DEV-only)
├── client-admin-db.yaml                                 # NEW (FR-041, DEV-ONLY) — Secret client-admin-db, key url → postgres://…/agentkeeper_admin
├── session-manager-db.yaml                              # NEW (FR-041, DEV-ONLY) — Secret session-manager-db, key url → postgres://…/agentkeeper_session
└── kustomization.yaml                                   # NEW — commonLabels: agentkeeper.io/dev-only: "true"

# --- New Kind aggregation overlay (FR-A / FR-060) ---
# Per contracts/kustomize-layout.md §4. This is the SINGLE Kustomize root
# `make kind-deploy-stack` applies (`kubectl apply -k deploy/kustomize/dev/kind/`).
# It composes the postgres base + the four service bases + the dev/db-secrets
# base, AND patches each calling service's ConfigMap to inject auditor.base_url.
# No separate `deploy/kustomize/agentkeeper/` aggregation root is introduced;
# the dev/kind/ overlay is the contributor-facing entry point for Kind.
deploy/kustomize/dev/kind/                               # NEW dir (DEV-only Kind aggregation)
└── kustomization.yaml                                   # NEW — namespace: agentkeeper; labels: [agentkeeper.io/dev-only: "true"] (Kustomize-v5 modern shape); resources: ../../postgres/base + ../../{client-auditor,client-admin,session-manager,secret-broker}/base + ../db-secrets/base; configMapGenerator: behavior: merge entries injecting auditor.base_url into client-admin-config / session-manager-config / secret-broker-config (preferred shape per kustomize-layout.md §4 Note — Post-Impl Cycle 1 refactor; auditor-config-patch.yaml deleted)

# --- Audit pipeline (FR-D) ---
# All field names, defaults, and constructor signatures pinned by
# contracts/audit-http-sink.md §3 (Public Go API additions) + §5
# (Per-service config block) — that contract is the single source of truth.
pkg/audit/
├── http_sink.go                                         # NEW — HTTPSink struct implementing Auditor; POST /v1/events; bounded backoff (MaxAttempts=4 default, Backoffs=[100ms,500ms,2s] ±20% jitter, HTTPTimeout=5s/attempt); OTel counters per contract §6
├── http_sink_test.go                                    # NEW — unit tests (httptest.Server fixture, retry-on-503, retry-on-408/429, 4xx-terminal, drop-after-exhaustion, sanitize-before-emit, ctx-cancel-respects-Done, 429-honours-Retry-After) — see contract §8 unit-test table
├── multi.go                                             # NEW — MultiAuditor; ordered sinks (file at index 0); Write fan-out (primary err propagates, secondary err logged + counted via audit_multi_sink_failures_total{sink_index, error_kind}); Close in reverse declaration order (LIFO); Health composition
├── multi_test.go                                        # NEW — unit tests (file-only, file+http, primary-failure-propagates, secondary-failure-swallowed, file-sink-must-be-index-0 invariant, Close LIFO order) — see contract §8
├── errors.go                                            # EDIT — add ErrAuditorRejected (4xx terminal), ErrEmissionFailed (bounded retries exhausted) per contract §3
└── auditor.go                                           # EDIT — add HTTPConfig{BaseURL, Timeout, MaxAttempts, Backoffs []time.Duration, HTTPClient *http.Client}; export NewHTTPAuditor(cfg HTTPConfig, logger *zap.Logger) (Auditor, error); export NewMultiAuditor(logger *zap.Logger, sinks ...Auditor) (Auditor, error); existing Auditor interface and existing exports UNCHANGED

# --- Service-side audit wiring (FR-D — config only; no business-logic touches) ---
# Per contract §5: each calling service adds a separate AuditorConfig block
# (NOT extending the existing Audit FileWriter struct). The service's
# constructor branches on AuditorConfig.BaseURL == "".
cmd/secret-broker/config.go                              # EDIT — add AuditorConfig{BaseURL, Timeout, MaxAttempts} field on AppConfig (defaults BaseURL="", Timeout=5s, MaxAttempts=4); env bindings AGENTKEEPER_AUDITOR_BASE_URL/_TIMEOUT/_MAX_ATTEMPTS via existing SetEnvKeyReplacer
cmd/secret-broker/config_test.go                         # EDIT — cover the new auditor.* env + yaml surface (default empty preserves file-only path; populated BaseURL routes through MultiAuditor)
cmd/secret-broker/main.go                                # EDIT — extract newAuditor(cfg, logger) helper per contract §5: builds NewFileAuditor; if cfg.Auditor.BaseURL=="" returns file alone; else builds NewHTTPAuditor and returns NewMultiAuditor(logger, file, http)
cmd/client-admin/config.go                               # EDIT — same AuditorConfig block
cmd/client-admin/main.go                                 # EDIT — same newAuditor(cfg, logger) helper
cmd/session-manager/config.go                            # EDIT — same AuditorConfig block
cmd/session-manager/main.go                              # EDIT — same newAuditor(cfg, logger) helper

deploy/client-admin-config.yaml                          # EDIT — add auditor.base_url/timeout/max_attempts example (commented, OFF by default for non-Kind path)
deploy/session-manager-config.yaml                       # EDIT — same
deploy/config.yaml (broker)                              # EDIT — same

# --- Documentation (FR-F) ---
docs/kind.md                                             # NEW — prerequisites, full Make-target table, PROVIDER scope, port-forward map, troubleshooting matrix, resource budget
docs/development.md                                      # EDIT (FR-101) — fix stale references to deploy/kustomize/base/ → deploy/kustomize/client-auditor/base/; add a one-paragraph pointer to docs/kind.md

# --- System tests (Constitution Principle I + SC-005) ---
# Per contracts/audit-http-sink.md §8 + contracts/make-target-contract.md
# §"Test mapping" — single canonical filename per user story.
tests/system/us2_audit_http_sink_test.go                 # NEW (//go:build system) — US-2 audit-pipeline Testcontainers test (postgres + client-auditor + broker, end-to-end); runs in default `make test-system`
tests/system/kind/                                       # NEW dir (//go:build kind) — gated by new opt-in `make test-kind`
├── us1_kind_up_smoke_test.go                            # NEW — assert `make kind-up` exits 0 on a clean cluster, four /healthz return 2xx, dev/kind/ overlay applies cleanly
├── us3_kind_wait_recovery_test.go                       # NEW — assert `make kind-wait` exits 0 after `kubectl delete pod` and non-zero with per-class diagnostic block on the four root-cause classes (image-pull-backoff, pending-pvc, missing-secret, crashloop) per make-target-contract.md §"Diagnostic Format"
├── us4_kind_down_idempotent_test.go                     # NEW — assert `make kind-down` followed by re-run both exit 0 and leave no residue (FR-008)
└── us5_manifest_regression_matrix_test.go               # NEW — six-row regression matrix; each row deliberately regresses one of the FR-B / FR-C gaps (image name, namespace, /readyz, broker PVC + Secret listing, FR-026 labels, OpenBao golden) and asserts non-zero exit + per-class diagnostic substring

internal/testutil/auditorcontainer/                      # NEW dir — Testcontainers helper for client-auditor binary
├── auditorcontainer.go                                  # NEW — mirrors pgcontainer shape; Start(ctx) returns *AuditorContainer with HostPort + JSONLDir methods
└── auditorcontainer_test.go                             # NEW — sanity test (Start + Close + healthz)

# --- Optional: golangci-lint configuration enforcement (FR-202) ---
.golangci.yml                                            # EDIT — add `forbidigo` rule denying `net/http` imports under `internal/admin/...`, `internal/session/...`, `internal/broker/...` for the `/auditor` path
```

**Structure Decision**: This repository is already organised as four
Go microservices (`client-auditor`, `client-admin`, `session-manager`,
`secret-broker`) sharing one Go module, one `Dockerfile` (single
shared runtime stage with four service-specific stages), one
`Makefile`, and per-service Kustomize bases under `deploy/kustomize/`.
This feature *extends* that layout in three places:

1. A new top-level `kind/` directory holds the cluster spec and the
   helper Bash scripts that the Make recipes delegate to. The Make
   recipes themselves stay in the existing `Makefile` (no per-feature
   Makefile fragmentation).
2. The Kustomize tree is normalised to a uniform
   `deploy/kustomize/<service>/base/` shape (FR-022 rename), gains a
   new `postgres/base/` service-shaped manifest set (DEV-only,
   FR-040), a new `dev/db-secrets/base/` (DEV-only DB-credential
   Secrets, FR-041), and a single new Kind aggregation overlay
   `dev/kind/` that composes the four service bases + the postgres
   base + the dev/db-secrets base AND injects the per-service
   `auditor.base_url` ConfigMap patch (FR-060). Contributors run
   `kubectl apply -k deploy/kustomize/dev/kind/` (or, equivalently,
   `make kind-deploy-stack`) to bring up the entire Kind topology
   from a single command. No separate `deploy/kustomize/agentkeeper/`
   aggregation root is introduced — the `dev/kind/` overlay is the
   one and only Kind aggregation root, and the `agentkeeper.io/dev-only`
   commonLabel on it is the static signal that production overlays
   MUST NOT consume the DEV-only Postgres / Secrets / patches
   (FR-042). The full layout, per-base resource lists, and the
   FR-026 label matrix are pinned authoritatively in
   `contracts/kustomize-layout.md`.
3. `pkg/audit` is extended with two small files (`http_sink.go`,
   `multi.go`) that satisfy FR-061 + FR-202 without touching service
   business logic. The new public Go API surface is exactly two
   constructors per `contracts/audit-http-sink.md` §3 —
   `audit.NewHTTPAuditor(HTTPConfig, *zap.Logger) (Auditor, error)`
   and `audit.NewMultiAuditor(*zap.Logger, ...Auditor) (Auditor, error)`.
   There is **no** new top-level `audit.NewAuditor(...)` constructor;
   each calling service's `cmd/<service>/main.go` instead defines a
   private `newAuditor(cfg, logger)` helper (per
   `contracts/audit-http-sink.md` §5) that builds `FileWriter` first
   and wraps it with `HTTPAuditor` via `MultiAuditor` only when
   `cfg.Auditor.BaseURL != ""`. This is the only Go-source touch
   outside `pkg/audit` itself.

The `tests/system/kind/` subdirectory and the new `//go:build kind`
build tag isolate Kind-host tests from the default
Testcontainers-resident system suite so `make test-system` continues
to run in CI without a host `kind` binary requirement.

## Phase 0: Outline & Research

### Decision 1 — Make/Kind contract decomposition (FR-A / FR-002)

**Decision**: Twelve Make targets (the contract is the unit of
stability) implemented as thin wrappers that delegate to
single-responsibility Bash helpers under `kind/scripts/`. The orchestrator
target `make kind-up` calls the others in the documented sequence
(`kind-create` → `kind-build` → `kind-load` → `kind-load-infra` →
`kind-deploy-platform` → `kind-deploy-stack` → `kind-wait`), with
`kind-load-infra` and `kind-deploy-platform` no-ops on the
`PROVIDER=file` path (reserved for the FR-082 follow-up).
`kind-wait` lives in `kind/scripts/wait.sh` and is standalone-runnable
(FR-007). `kind-port-forward` is a single `kubectl port-forward`
multiplex written so SIGINT cleans up child processes (FR-010).

**Rationale**: Bash + `make` is the simplest tool that satisfies the
spec (Constitution Principle II). A Go orchestrator binary or an
operator was considered and rejected — both add a build/test surface
that this feature does not need (FR-081 already tracks the longer-term
operator). The 12-target contract maps 1:1 to FR-002 so reviewers can
verify FR-002 by reading the `Makefile` `.PHONY` line.

**Alternatives considered**:

- *Single monolithic `kind-up` recipe* — rejected because it violates
  FR-007 (standalone wait) and FR-002 (idempotent composability).
- *Go-binary orchestrator under `cmd/agentkeeperctl/`* — rejected
  because it duplicates `kubectl` + `kind` + `kustomize` for no
  feature benefit and creates a new release surface.
- *Tilt or Skaffold* — rejected because they would introduce a new
  external tool dependency for contributors and conflict with the
  spec's "Make is the contributor-facing API" framing.

### Decision 2 — `kind-load` strategy (FR-005)

**Decision**: `make kind-load` invokes `kind load docker-image
<tag>` four times (one per service image) against the cluster name
from `KIND_CLUSTER_NAME`. `imagePullPolicy: IfNotPresent` is set on
every Deployment (FR-021) so kubelet uses the loaded image instead of
attempting a registry pull.

**Rationale**: `kind load docker-image` is the canonical Kind
mechanism for moving locally-built images into the cluster's
containerd. The alternative (push to a local registry +
`imagePullPolicy: Always`) adds a registry container to the Kind
topology for no benefit on a single-node dev cluster.

**Alternatives considered**:

- *Local registry sidecar* — rejected, adds infrastructure for no dev
  benefit.
- *Bind-mount images via `kind` extra-mounts* — rejected, requires
  cluster-spec gymnastics and is not idiomatic.

### Decision 3 — Audit HTTP sink design (FR-061 / FR-202 / Q2=A)

> **Source of truth.** The HTTP request shape, retry policy, public
> Go API, fan-out semantics, observability surface, forbidden patterns,
> and unit-test contract are pinned in
> `contracts/audit-http-sink.md` (§§1–8). This decision summarises;
> the contract governs.

**Decision**: Two new files under `pkg/audit`:

1. **`http_sink.go`** — a `HTTPSink struct` implementing `audit.Auditor`.
   Public constructor (per contract §3):

   ```go
   func NewHTTPAuditor(cfg HTTPConfig, logger *zap.Logger) (Auditor, error)
   ```

   `HTTPConfig` carries `BaseURL`, `Timeout` (per-attempt; default
   `5s`), `MaxAttempts` (default `4`), `Backoffs []time.Duration`
   (default `[100ms, 500ms, 2s]`; `len(Backoffs)` MUST equal
   `MaxAttempts-1`), and an optional `HTTPClient *http.Client`
   override for tests. `Write(ctx, event)` runs the existing
   `audit.Validate` + `audit.Sanitize`, sends the body byte-identical
   to `audit.Event` JSON serialisation (ID empty, Timestamp zero —
   the auditor populates them server-side per contract §1),
   POSTs to `{BaseURL}/v1/events`, retries on the contract §1
   retry-eligible status set with `±20%` symmetric jitter applied at
   sleep time, returns sentinel errors `ErrAuditorRejected` (4xx
   terminal) or `ErrEmissionFailed` (bounded retries exhausted).
2. **`multi.go`** — a `MultiAuditor struct` with `sinks []Auditor`.
   Public constructor (per contract §3):

   ```go
   func NewMultiAuditor(logger *zap.Logger, sinks ...Auditor) (Auditor, error)
   ```

   The first sink (index 0) MUST be the durable sink (typically
   `FileWriter`); errors from sinks at index ≥ 1 are logged +
   counted via `audit_multi_sink_failures_total{sink_index, error_kind}`
   but NOT returned to the caller. Errors from index 0 propagate.
   `Close` is **LIFO** (reverse declaration order — HTTP first, file
   last) and returns the first non-nil error.

There is **no** new top-level `audit.NewAuditor(...)` constructor.
Per contract §5, each calling service's `cmd/<service>/main.go`
defines a small private helper:

```go
func newAuditor(cfg *AppConfig, logger *zap.Logger) (audit.Auditor, error) {
    file, err := audit.NewFileAuditor(cfg.Audit.Config, logger)
    if err != nil {
        return nil, fmt.Errorf("audit file sink: %w", err)
    }
    if cfg.Auditor.BaseURL == "" {
        return file, nil
    }
    httpAud, err := audit.NewHTTPAuditor(audit.HTTPConfig{
        BaseURL:     cfg.Auditor.BaseURL,
        Timeout:     cfg.Auditor.Timeout,
        MaxAttempts: cfg.Auditor.MaxAttempts,
    }, logger)
    if err != nil {
        _ = file.Close(context.Background())
        return nil, fmt.Errorf("audit http sink: %w", err)
    }
    return audit.NewMultiAuditor(logger, file, httpAud)
}
```

This satisfies FR-061: when `auditor.base_url` is unset the existing
`FileWriter` behaviour is bit-identical (no `MultiAuditor` wrap, no
HTTP client construction). The per-service `AuditorConfig{BaseURL,
Timeout, MaxAttempts}` block is added to each of `cmd/{client-admin,
session-manager, secret-broker}/config.go` (the `client-auditor`
service does NOT add this block — it IS the central auditor).

**Rationale**:

- The existing `Auditor` interface is the right seam (FR-202 / IV);
  introducing a `MultiAuditor` rather than embedding HTTP into
  `FileWriter` keeps the file path's behaviour bit-identical when
  `auditor.base_url` is unset — that's what FR-061 ("when no
  `auditor.base_url` is configured, the existing file-sink behaviour
  MUST be preserved") demands.
- File-sink-first ordering means the local JSONL is always durable
  before the HTTP attempt, which matches the spec's
  restart-safety framing ("audit is restart-safe by design (Q2=A
  property)") — even if the auditor is unreachable for the entire
  retry budget, the per-pod file remains as the source of truth.
- HTTP-on-write (synchronous) was chosen over a background pump so
  the same goroutine that records the event also emits it, preserving
  ordering semantics and avoiding a buffer that could be lost on pod
  termination.

**Alternatives considered**:

- *Async background pump that tails the JSONL file* — rejected. Adds
  a background goroutine + buffer + worker, breaks ordering on retry,
  and violates Constitution Principle II (simplicity).
- *Wrap `FileWriter` directly with HTTP-emit* — rejected. Forces
  every consumer to take the HTTP behaviour and complicates the
  "additive when configured" constructor surface (FR-061).
- *Drop the file sink entirely when HTTP is configured* — rejected.
  Loses the per-pod debugging artifact and violates the
  restart-safety framing if the auditor is unreachable mid-flow.

### Decision 4 — Bounded backoff parameters

> **Source of truth.** The retry policy table lives in
> `contracts/audit-http-sink.md` §2; this decision restates it for
> the LLD reviewers' convenience.

**Decision**: `MaxAttempts = 4` (1 initial + 3 retries) with the
explicit backoff schedule `Backoffs = [100 ms, 500 ms, 2 s]` and
`±20%` symmetric jitter applied independently at each sleep. Per-
attempt `HTTPTimeout = 5 s`. The cumulative pure-backoff budget is
`(100 ms + 500 ms + 2 s) × 1.2` ≈ `3.12 s` worst case; the worst-case
end-to-end budget (including all 4 attempts at the per-attempt
timeout) is ≈ `4 × 5 s + 3.12 s = 23.1 s`. The sink MUST respect
`ctx.Done()` between attempts and MUST NOT sleep past `ctx` deadline,
so the caller's `ctx` (typically 5–10 s on broker / session-manager
request paths) is the operational ceiling. Retry is enabled on:

- `http.StatusRequestTimeout` (408) — transient.
- `http.StatusTooManyRequests` (429) — transient. Honour
  `Retry-After` header when present, clamped to ≤ next scheduled
  backoff so the bounded budget still applies.
- `http.StatusServiceUnavailable` (503) — transient.
- All other 5xx — transient (the contract narrows the retry-eligible
  5xx set in §1).
- `net.Error` connection / timeout / DNS errors — transient.

NOT retried: 4xx other than 408 / 429 (caller errors — return
`ErrAuditorRejected`); `context.Cancelled` /
`context.DeadlineExceeded`; 5xx responses the contract explicitly
excludes (e.g., 501 — the auditor lacks `/v1/events`, a configuration
error not a transient failure).

**Rationale**: 4 attempts at this schedule covers a single auditor
pod restart (~3–5 s `kubectl rollout restart` window) within the
caller's typical HTTP timeout. The explicit `Backoffs []time.Duration`
shape (vs `BackoffInitial`/`BackoffMax`) lets reviewers and operators
read the schedule directly off the `HTTPConfig` instance.

**Alternatives considered**:

- *Infinite retry with backoff cap* — rejected. Blocks the calling
  goroutine indefinitely when the auditor is genuinely down and
  violates SC-002's 1-second `/healthz` budget under cascading
  restart.
- *No retry, fail-fast on first error* — rejected. Loses transient
  auditor restart events and would degrade SC-003.
- *5-attempt exponential `100 ms · 2^n` schedule with `1.6 s` cap*
  — initial LLD-0 design; rejected at LLD-2 in favour of the
  explicit 4-attempt `[100 ms, 500 ms, 2 s]` schedule pinned in
  the contract because (a) the explicit slice is easier to reason
  about in code review than a generator function and (b) the
  contract owns the wire-level retry shape, not the plan.

### Decision 5 — Kind-only Postgres + DB Secrets (FR-040 / FR-041 / FR-042)

**Decision**:

- A single `StatefulSet` under `deploy/kustomize/postgres/base/`
  using `postgres:18-alpine` (matches the existing pin in
  `internal/testutil/pgcontainer/pgcontainer.go:141` per
  009-dependency-audit-remediation), one `volumeClaimTemplates` PVC
  on the default `standard` StorageClass, ClusterIP `Service` on port
  5432, and an `initdb` ConfigMap mounted at
  `/docker-entrypoint-initdb.d/01-create-admin-db.sh` whose body is
  a copy of the existing `deploy/postgres-init/01-create-admin-db.sh`.
- The two DB-credential `Secret`s (`client-admin-db`,
  `session-manager-db`) live under
  **`deploy/kustomize/dev/db-secrets/base/`** (per
  `contracts/kustomize-layout.md` §1 + §7), NOT directly under
  `deploy/kustomize/dev/` and NOT under any service's `base/`. Both
  carry the `agentkeeper.io/dev-only: "true"` label (also propagated
  via the base's `commonLabels`) AND a `# DEV-ONLY` header comment at
  the top of each manifest (FR-042). Their `url` keys resolve to
  `postgres://agentkeeper:agentkeeper-dev-only@postgres.agentkeeper.svc.cluster.local:5432/<db>?sslmode=disable`.
- The kind-only encryption-key `Secret` for the broker
  (`secret-broker-encryption-key`) lives under
  **`deploy/kustomize/secret-broker/base/secret-encryption-key.yaml`**
  (per `contracts/kustomize-layout.md` §1 + §2.4) — alongside the
  broker's `pvc-audit.yaml` and `pvc-secrets.yaml`. The base lists it
  so the broker base remains in-base resolvable; production overlays
  override the Secret value through their own overlay layer (the DEV
  stub carries the `agentkeeper.io/dev-only: "true"` label + a
  `# DEV-ONLY` header so a misapply is grep-visible). The 32-byte AES
  DEV value is a fixed documented constant (production uses
  cert-manager + a real KMS).
- The kind-only Postgres credentials Secret
  (`postgres-credentials`) lives under
  **`deploy/kustomize/postgres/base/secret-credentials.yaml`** (per
  `contracts/kustomize-layout.md` §6) and carries the same DEV-only
  label.
- The single Kind aggregation overlay
  **`deploy/kustomize/dev/kind/`** (per
  `contracts/kustomize-layout.md` §4) composes the
  `postgres/base` + the four service bases + the `dev/db-secrets/base`
  via `resources:` and propagates `agentkeeper.io/dev-only: "true"`
  via `commonLabels`. It is the SINGLE Kustomize root
  `make kind-deploy-stack` applies (`kubectl apply -k
  deploy/kustomize/dev/kind/`).

**Rationale**:

- Putting the DEV-only DB-Secrets in their own
  `dev/db-secrets/base/`, the kind-only Postgres credentials Secret
  inside `postgres/base/`, and aggregating both via the
  `dev/kind/` overlay makes the production / dev boundary physically
  obvious and enforced by Kustomization composition, not by overlay
  convention. A reviewer can grep for
  `agentkeeper.io/dev-only: "true"` (or for any path under
  `deploy/kustomize/dev/` plus `deploy/kustomize/postgres/`) to find
  every DEV-only artifact in one sweep.
- The broker's `secret-encryption-key` lives in the broker base (not
  in `dev/`) because the broker Deployment's `secretRef` MUST resolve
  in the base for `make kustomize-check` to pass (the OpenBao overlay
  golden is generated against the broker base alone, with no `dev/`
  composition). Keeping a labelled DEV-only stub in the base satisfies
  the "in-base resolvability" invariant from
  `contracts/kustomize-layout.md` §2.4 while preserving FR-042's
  production-vs-DEV separation through the explicit
  `agentkeeper.io/dev-only: "true"` label and header comment.
- StatefulSet (vs Deployment) gives the in-cluster Postgres stable
  network identity (`postgres-0.postgres`) and ensures the PVC stays
  bound across pod restarts.

**Alternatives considered**:

- *Postgres in a dev/overlay/postgres/ overlay of the four service
  bases* — rejected. Postgres is a service of its own, not an overlay
  of another service; treating it as a service-shaped manifest set is
  cleaner.
- *Inline the DEV Secrets under each service's `base/`* — rejected.
  Mixes production and dev artifacts in the same directory and
  violates FR-042's "production deployments do not consume them by
  accident" framing.

### Decision 6 — `PROVIDER=openbao` exit path (FR-080)

**Decision**: `kind/scripts/lib.sh` exposes `assert_provider()` that:

1. Reads `${PROVIDER:-file}`.
2. If `file`, returns 0 silently.
3. If `openbao`, prints `>> ERROR: PROVIDER=openbao is reserved for
   the in-cluster OpenBao bring-up tracked under issue
   AGE-7 (FR-082). Set PROVIDER=file (default) for this feature's
   in-scope file-provider path.` to stderr and exits 1.
4. Any other value: prints an "invalid PROVIDER" diagnostic listing
   the valid values, exits 1.

Every Make target whose semantics depend on `PROVIDER` calls
`assert_provider` first.

**Rationale**: A loud, named-issue exit avoids the silent fallback
that FR-080 explicitly forbids and keeps the `PROVIDER` knob in the
contract from day one so the FR-082 follow-up is a drop-in delta.

**Alternatives considered**:

- *Silent fallback to `file`* — rejected (forbidden by FR-080).
- *Skip the `PROVIDER` knob entirely until FR-082 lands* — rejected,
  forces a Make-contract change in the follow-up issue.

### Decision 7 — `kind-wait` ordered readiness + diagnostic (FR-007 / SC-004)

**Decision**: `kind/scripts/wait.sh` implements the ordered readiness
loop:

```text
postgres (StatefulSet)
  → client-admin (Deployment)
  → session-manager (Deployment)
  → secret-broker (Deployment)
  → client-auditor (Deployment)
```

For each step it runs `kubectl rollout status` with a per-step
timeout (default `KIND_TIMEOUT/N`, configurable per step via
`KIND_TIMEOUT_<STEP>`). Per-milestone progress lines are emitted to
stdout (`>> [1/5] postgres Ready (3.2s)`). On failure, the script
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
matrix) and trivialises the contributor's debugging loop. The
diagnostic table is the same one the regression-matrix system test
(US-5) asserts substring matches against, so a reviewer-facing change
to the table will fail US-5's test loudly.

**Alternatives considered**:

- *Stream `kubectl events` into the diagnostic* — rejected as
  noisier than helpful; the per-pod-state map is more actionable.
- *Use a Go binary instead of Bash* — rejected, adds a build/test
  surface for a 200-LOC orchestrator.

### Decision 8 — Stored Kind-host system tests (`//go:build kind`)

**Decision**: Add a new `tests/system/kind/` subdirectory with the
`//go:build kind` build tag for the four Kind-host stories (US-1 /
US-3 / US-4 / US-5). The tests invoke real `make kind-*` targets via
`os/exec` and assert exit codes + diagnostic substrings. They are
gated by a new opt-in Make target `make test-kind`:

```makefile
test-kind: $(TOOL_SENTINEL)
	$(GO) test $(GOFLAGS) -count=1 -tags=kind -timeout=40m ./tests/system/kind/...
```

The default `make test-system` target is unchanged and continues to
run only Testcontainers-resident tests. (The `-timeout=40m` value
matches the Makefile shipped at HEAD and the 8.5-minute typical
wall-clock + headroom for slower hardware; reconciled from the
LLD-0 / LLD-1 `20m` placeholder in Post-Impl Cycle 1.)

**Rationale**: Per Constitution Principle I and SC-005, every user
story needs an end-to-end system test. Kind itself is a host-Docker
artifact (containerd-in-Docker); standing it up inside a
Testcontainers container would require Docker-in-Docker via
`kindest/node` plus a privileged container, which materially
complicates the test harness without changing the test signal — see
Complexity Tracking row 1. A stored Go test that invokes the real
host `kind` binary preserves the same Test-First discipline (failing
test before implementation, asserts behavioural outcome on a
realistic dependency) without taking on the Docker-in-Docker
complexity. The opt-in `make test-kind` gate keeps the default
`make test-system` runtime stable.

**Alternatives considered**:

- *Docker-in-Docker Testcontainers + `kindest/node`* — rejected, see
  above (complexity without signal change).
- *Skip Kind-specific tests and rely on manual contributor
  verification* — rejected, violates Constitution Principle I and
  SC-005.

### Decision 9 — `make kustomize-check` regeneration cadence (FR-027)

**Decision**: Run `make kustomize-regenerate` after EVERY commit that
touches `deploy/kustomize/**`, including this PRD's rename + namespace
pin + label + PVC additions. The regenerated golden file is committed
alongside the source change; the PR reviewer (Track A + Track B + the
four post-implementation reviewers) verify the golden matches by
running `make kustomize-check` locally.

**Rationale**: The existing `kustomize-check` recipe gates
`test-system` so a forgotten regen would fail the next system run.
Making the regen a documented step in `tasks.md` for every overlay
touch closes the loop loudly.

## Phase 1: Design & Contracts

**Prerequisites:** Phase 0 (`research.md`) complete. Outputs of this
phase: `data-model.md`, `contracts/make-target-contract.md`,
`contracts/audit-http-sink.md`, `contracts/kustomize-layout.md`,
`quickstart.md`, plus the agent-context update.

### Entities (full detail in `data-model.md`)

- **Kind cluster (`agentkeeper`)** — single-node local Kubernetes
  cluster; lifecycle is per-contributor-session; state ephemeral.
- **Make-target contract** — twelve targets (FR-002), the
  contributor-facing API of this feature.
- **Kustomize manifest set** — uniform `deploy/kustomize/<service>/base/`
  shape, internally consistent (every mounted resource listed; every
  NetworkPolicy satisfied by labels; every readiness probe targets
  the right endpoint).
- **In-cluster Postgres (DEV-only)** — kind-only StatefulSet +
  Service + initdb ConfigMap + volumeClaimTemplate.
- **DEV-only DB-credential Secrets** — `client-admin-db` and
  `session-manager-db` under
  `deploy/kustomize/dev/db-secrets/base/` (per
  `contracts/kustomize-layout.md` §7).
- **DEV-only Postgres credentials Secret** —
  `postgres-credentials` under `deploy/kustomize/postgres/base/`
  (per `contracts/kustomize-layout.md` §6).
- **DEV-only broker encryption-key Secret stub** —
  `secret-broker-encryption-key` under
  `deploy/kustomize/secret-broker/base/secret-encryption-key.yaml`
  (per `contracts/kustomize-layout.md` §1 + §2.4); production
  overlays replace the value via overlay layering.
- **Audit pipeline** — per-service `audit.MultiAuditor`
  (FileWriter + HTTPSink), `auditor.base_url` ConfigMap key, central
  `client-auditor` Deployment + PVC, NetworkPolicies that permit
  service → auditor egress + auditor ingress.
- **NetworkPolicy + pod-label posture** — strict broker + auditor
  ingress rules satisfied by `role: broker-client` and
  `agentkeeper.io/role: internal-service` labels (Q1=A).
- **`PROVIDER` switch** — Make-level binary knob; `file` (in scope)
  vs `openbao` (loud-exit pointer at FR-082 follow-up).

### Contracts (full detail under `contracts/`)

- **`contracts/make-target-contract.md`** — twelve Make targets with
  inputs (env vars), outputs (stdout/stderr shape, exit codes),
  idempotency properties, helper-script delegation, the shared
  diagnostic format (root-cause classes for `kind-wait`), and the
  per-target test-mapping table. This is the authoritative reference
  for FR-002, FR-007, and SC-004. **Single canonical contract** for
  the Make-target surface — no other `make-targets*.md` exists.
- **`contracts/audit-http-sink.md`** — `HTTPSink` JSON contract
  (POST `/v1/events` body shape, response codes, retry-eligible
  status set, OTel metric names + units, the `forbidigo` lint rule
  that enforces FR-202). **§5 of this contract** is also the
  authoritative reference for FR-060: the per-service
  `auditor.base_url` / `auditor.timeout` / `auditor.max_attempts`
  ConfigMap + env-var bindings on each of the three calling services
  (no separate `service-config.md` is shipped — the per-service
  config block lives inside the audit-http-sink contract because
  `Auditor` is the package that owns the wire-format AND the
  configuration shape).
- **`contracts/kustomize-layout.md`** — post-feature
  `deploy/kustomize/` layout (per-service `<service>/base/` shape,
  the new `postgres/base/`, the new `dev/db-secrets/base/`, and the
  new `dev/kind/` aggregation overlay), per-base required-resource
  lists (FR-023), the FR-026 pod-template label matrix (Q1=A), the
  Kind aggregation overlay's `configMapGenerator` + `behavior: merge`
  shape (FR-060), the OpenBao golden regeneration cadence (FR-027),
  and the production-vs-DEV separation invariant (FR-042). This is
  the authoritative reference for FR-020…FR-027 and FR-040…FR-043.

### Re-Plan Ledger Hook

Per CTO AGENTS.md §10, the PE owns the `re-plan-ledger` document on
the parent PRD (AGE-1 / GH #19). This plan establishes the initial
implicit batch (batch 1, cycles used = 0/5, authorisation = implicit
LLD grant once the board approves). The ledger document will be
**created** on the first post-implementation four-reviewer finding
that requires a re-plan; LLD-stage Track A / Track B re-plans do
NOT count against the cap and do NOT require a ledger append (Policy
9 governs the LLD gate).

## Constitution Check (post-design)

Re-evaluation after Phase 1. All five principles still PASS with the
same rationale as the pre-research check:

- **I. Test-First Delivery** — PASS. Every story has a stored system
  test (one Testcontainers-resident, four Kind-host gated by opt-in
  `make test-kind`); every new Go file is preceded by a failing
  unit test in the tasks ordering.
- **II. Simple, Production-Grade Design** — PASS. Two new Go files
  in `pkg/audit`, six new Bash helpers in `kind/scripts/`, twelve
  new Make targets, three new Kustomize bases
  (`deploy/kustomize/postgres/base/`,
  `deploy/kustomize/dev/db-secrets/base/`,
  `deploy/kustomize/dev/kind/` aggregation overlay). The
  `dev/kind/` overlay is the single Kustomize root contributors
  apply for the Kind path; no separate
  `deploy/kustomize/agentkeeper/` aggregation root is introduced
  (one fewer layer, per kustomize-layout.md). No new operator, no
  new chart, no new Go package, no new external Go dependency.
- **III. Explicit Layer Boundaries** — PASS. The audit HTTP sink
  is sited in `pkg/audit` (infrastructure layer); a `forbidigo`
  rule enforces that `internal/{admin,session,broker}` cannot
  acquire `net/http` clients targeting the auditor.
- **IV. Interface-Driven Composition** — PASS. The single seam is
  the existing `audit.Auditor` interface. The new `MultiAuditor`
  composes ordered `[]Auditor` and is the simplest fan-out.
- **V. Security, Errors, and Observability** — PASS. DEV-only
  Secrets are physically separated under
  `deploy/kustomize/dev/db-secrets/base/` (and the postgres
  credentials Secret under `deploy/kustomize/postgres/base/`),
  every DEV manifest carries the `agentkeeper.io/dev-only: "true"`
  label, and the `dev/kind/` aggregation overlay propagates the
  same label via `commonLabels` so production overlays never
  consume any of these resources by accident (FR-042).
  NetworkPolicies are reconciled (Q1=A). HTTP sink emits four OTel
  signals + structured Zap logs at three levels. `PROVIDER=openbao`
  exits with a loud, named-issue diagnostic naming AGE-7 / FR-082
  (FR-080).

## Complexity Tracking

| Violation | Why Needed | Simpler Alternative Rejected Because |
|-----------|------------|--------------------------------------|
| US-1 / US-3 / US-4 / US-5 system tests are stored Go tests with `//go:build kind` rather than Testcontainers-resident (Constitution Principle I literal) | Kind itself is a host-Docker tool (containerd-in-Docker); Testcontainers spawns a containerized test fixture, so making US-1's `make kind-up` smoke run inside Testcontainers requires Docker-in-Docker via `kindest/node` plus a privileged container, which is materially more complex than running the same Go test against the host `kind` binary. The spec acknowledges this tension explicitly in §Out of Scope: "The Testcontainers gates remain authoritative for system test coverage; the Kind path is a contributor-experience layer, not a CI substitute." The Kind-host tests preserve the same Test-First discipline (failing test before implementation, realistic dependency) and are gated by an opt-in `make test-kind` so the default `make test-system` runtime is unaffected. | (a) **Skip Kind tests entirely** — rejected: violates Constitution Principle I and SC-005. (b) **Docker-in-Docker via `kindest/node` + Testcontainers** — rejected: requires privileged container + bind-mounting `/var/run/docker.sock` or nested-DinD, both of which complicate the harness, increase test runtime, and depend on host kernel features. (c) **Manual contributor verification only** — rejected: violates SC-005's "passing end-to-end system test" requirement. |
| **US-2 audit-pipeline test introduces a new `internal/testutil/auditorcontainer/` helper** | The existing `tests/system/` suite has no helper for spinning up the `client-auditor` binary as a Testcontainer. The US-2 test needs the auditor *and* Postgres *and* the broker wired together against the new HTTP sink — a non-trivial fixture that deserves a small reusable helper rather than an inline `exec.Command` in the test file. The helper mirrors the existing `internal/testutil/pgcontainer/` shape so the addition is symmetric. | (a) **Inline `exec.Command` for the auditor in the test file** — rejected: makes the test file ~100 LOC longer and cannot be re-used by future audit-pipeline tests. (b) **Use httptest.Server in-process for the auditor** — rejected: skips the JSONL persistence path that SC-003 ("audit history survives individual service-pod restarts") leans on; an in-process auditor cannot be restarted to verify durability. |

---

## LLD Closure Scope & Gating Policy (addendum, LLD-1)

This addendum is the bidirectional linkage required by the LLD
review-hygiene gates (Track B `Hygiene` checks 3 + 11 — see CTO
AGENTS.md §10 and PE AGENTS.md §3 + §LLD REVIEW POLICY) and is the
closure-scope companion to the Revision History row LLD-1 + the
per-finding remediation tables above. It is intentionally sited at the
bottom of `plan.md` so the file's first table (Revision History) and
its last section (this addendum) bracket the LLD with a discoverable
cycle ledger.

LLD-1 is a **consolidated re-plan addressing the union of Track A
(`AGE-12`, Product Owner — 7 findings) and Track B (`AGE-13`, Codex
LLD Reviewer — 4 findings) returns** in a single commit. The
remediation tables above name the per-finding artefact deltas; the
on-disk diff is the durable record.

### Closure-scope artifacts on this branch (`010-kind-up-dev`)

| Artifact | Role | Status at Post-Impl Cycle 1 (current) |
|----------|------|----------------------------------------|
| `plan.md` (this file) | Phase 2 LLD — entry point | Post-Impl Cycle 1 (post-implementation re-plan addressing 4 FR-drift + 13 Non-FR ride-along; cycle 1 / 5 of Batch 1 on `re-plan-ledger`) — see Revision History above |
| `spec.md` | Phase 0 spec (PRD-aligned) | Unchanged in Cycle 1 (no FR scope change; the four FR-drift items are correctness/contract drift on existing FRs FR-006, FR-061, FR-064, FR-200) |
| `research.md` | Phase 0 research log (R1…R9 decisions) | Unchanged in Cycle 1 (the Cycle 1 remediations are carried in this `plan.md` cycle row + `tasks.md` Phase 9) |
| `data-model.md` | Phase 1 entities | Unchanged in Cycle 1 |
| `quickstart.md` | Phase 1 contributor run sheet | Unchanged in Cycle 1 |
| `contracts/make-target-contract.md` | Phase 1 — sole canonical Make-target contract | **Updated by Cycle 1 SE-task T134** — `assert_provider` exit code 64 → 1 to match `kind/scripts/lib.sh` (Finding 12 / CR-L5) |
| `contracts/audit-http-sink.md` | Phase 1 — HTTP sink + per-service config block (FR-060 §5) | **Updated by Cycle 1 SE-task T131** — §3 HTTPConfig 5 → 7 fields (`Service`, `Version` added for User-Agent rendering — Finding 8 / CR-L1) |
| `contracts/kustomize-layout.md` | Phase 1 — sole canonical manifest layout contract | **Updated by Cycle 1 SE-tasks T132 + T133** — §4 / §6 / §7 `commonLabels:` → modern `labels:` form (Finding 9 / CR-L2); §4 patch shape `target:` selector form pinned (Finding 10 / CR-L3) |
| `tasks.md` | Phase 2 task breakdown — generated by `/speckit-tasks` after board LLD approval | **Updated by Cycle 1** — Phase 9 added (Post-Impl Cycle 1 — FR-drift remediation + Non-FR ride-along, T120-T141); Phase 4 + Phase 5 task-bookkeeping flipped to `[X]` (Finding 5 / CR-H1); T019 `-timeout=20m` → `-timeout=40m` (Finding 11 / CR-L4) |

### Gating policy reaffirmed (PE AGENTS.md §LLD REVIEW POLICY)

This LLD is gated on **parallel two-track review followed by board
approval**. The PE may not hand off to Task Owner or run
`/speckit-tasks` until **all three** of the following are true:

1. **Track A — Product Owner** (`AGE-12 — LLD Review: kind-up-dev`)
   has posted PASS with zero findings against this `plan.md` HEAD.
2. **Track B — Codex LLD Reviewer** (`AGE-13 — LLD Audit: kind-up-dev`)
   has posted PASS with zero findings against this `plan.md` HEAD.
3. **Board LLD approval** has been GRANTED. CTO is the only agent
   authorised to file `POST /api/companies/{companyId}/approvals` for
   the LLD gate; PE files only the readiness comment + reassigns the
   parent PRD to the CTO.

LLD-stage re-plans on either track (LLD-1 is one such cycle) are
**NOT** counted against the 5-cycle post-implementation re-plan cap
(PE AGENTS.md §3 — Policy 9 governs the LLD gate). The
`re-plan-ledger` document on the parent PRD (AGE-1) was initialised
on 2026-05-05T21:41:03Z (revision 1, batch 1, cycles 0/5) at Task
Owner activation time and is the post-implementation cycle counter.

**Post-Impl Cycle 1 (Batch 1)** is the first cycle on the ledger
(revision 2, 2026-05-06, cycles 1/5; trigger: PO PRD Conformance
Gate FAIL on AGE-48 dedup'ing the four-reviewer fan-out; routing:
AGE-50 from Task Owner). Re-Plan HEAD is patched into the ledger
column after the SE pushes the remediation commit set per
`tasks.md` §Phase 9. Cycle 1 consumes 1 of the 5 batch slots; if
post-Phase-9 the four-reviewer fan-out still reports findings, the
PE re-checks the ledger before editing `plan.md` / `tasks.md`
(cycle 2 / 5) per RE-PLAN LEDGER POLICY. At cycles = 5 / 5 the PE
HALTs and reassigns the PRD to the CTO for board cycle-cap
escalation per CTO AGENTS.md §10.

### Track linkage

| Track | Sub-issue | Audit checklist | First verdict | Gate |
|-------|-----------|-----------------|---------------|------|
| A | [`AGE-12 — LLD Review: kind-up-dev`](/AGE/issues/AGE-12) | PRD/PO alignment vs. spec.md FR/SC matrix and the spec→plan story coverage | FAIL · 7 findings (1 CRITICAL, 3 HIGH, 2 MEDIUM, 1 LOW) at 2026-05-05T16:08:23Z | Product Owner returns PASS or comments |
| B | [`AGE-13 — LLD Audit: kind-up-dev`](/AGE/issues/AGE-13) | 11-item engineering-rigor audit (Traceability + Consistency + Test Coverage + Scope Discipline + Hygiene) vs. `.specify/memory/constitution.md` + `.specify/templates/plan-template.md` | FAIL · 4 findings (3 HIGH, 1 MEDIUM) at 2026-05-05T16:03:06Z | Codex LLD Reviewer returns PASS or NEEDS RE-PLANNING |
| Parent PRD | [`AGE-1` — `feat(dev): make kind-up`](/AGE/issues/AGE-1) — board approval `71d6ab1a-bf66-4898-9ebe-ae21542a0307` GRANTED 2026-05-05 | n/a | n/a | n/a |
| LLD authoring | [`AGE-11` — `LLD: kind-up-dev`](/AGE/issues/AGE-11) | n/a | n/a | n/a |
| Post-Impl Cycle 1 routing | [`AGE-50 — Re-Plan Cycle 1: kind-up-dev`](/AGE/issues/AGE-50) — Task Owner → PE handoff for FR-drift remediation (4 FR + 13 Non-FR) | 4 FR-drift items dedup'd from PO PRD Conformance Gate FAIL on [AGE-48](/AGE/issues/AGE-48) (verdict comment `d3017ae5`, 2026-05-06T05:26:16Z) | FAIL · 4 FR-drift + 13 Non-FR ride-along | Task Owner re-fans the four-reviewer gate after PE re-plan + SE remediation commit; ledger cycle 1 / 5 |

### Re-request cadence

The LLD-1 commit on this branch was followed by two PE-authored
comments — one on `AGE-12` re-requesting Track A review, one on
`AGE-13` re-requesting the Track B audit — both pointing at the
LLD-1 HEAD. The two tracks remain independent: a single-track PASS
does not advance the LLD gate.

Post-Impl Cycle 1 cadence is different: the cycle is post-LLD-grant,
so the re-request cadence is **PE → Task Owner** (not PE → Track A /
Track B). After the SE pushes the Cycle 1 remediation commit set,
the PE patches the `re-plan-ledger` HEAD column with the actual
commit SHA and the Task Owner re-fans the parallel four-reviewer
gate (Code · Codex · Quality · CISO) — and the PO PRD Conformance
Gate after the four reviewers PASS — to verify all 17 findings are
closed and no new drift was introduced. If the second PRD
Conformance Gate FAILs, the PE checks the ledger again (cycle 2 / 5)
before re-editing `plan.md` / `tasks.md`.

---

**End of plan.**
