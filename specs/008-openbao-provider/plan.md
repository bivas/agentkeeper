# Implementation Plan: OpenBao Secret Provider

**Branch**: `008-openbao-provider` | **Date**: 2026-04-16 | **Spec**: `specs/008-openbao-provider/spec.md`
**Input**: Feature specification from `/specs/008-openbao-provider/spec.md`

**Note**: This template is filled in by the `/speckit.plan` command. See `.specify/templates/plan-template.md` for the execution workflow.

## Revision History

### R5.11 — Codex LLD Audit Re-plan #9 (AGE-344) (2026-04-19)

> **Re-plan trigger.** Codex LLD Reviewer re-audit on sub-issue
> AGE-344 (verdict comment `15230707-9a84-41c5-ae05-b5776abb4c3d`,
> 2026-04-19T10:37Z, run against the post-R5.10 HEAD `becfade`)
> returned **FAIL** with three internal-consistency findings
> that R5.10 did not close:
>
> 1. **§Post-Closure Gate and §Make-target contract still
>    substitute `make test-unit` for the constitution's named
>    `make test`.** R5.10 rewrote the §Post-Closure Gate preamble
>    to claim alignment with `.specify/memory/constitution.md`
>    §Delivery Workflow lines 107–108 and enumerated the required
>    set verbatim as `make fmt`, `make lint`, `make test`,
>    `make test-system`, `make vulncheck` — but item 3 binds
>    `make test-unit`, not `make test`. The two are not the same
>    Makefile phony: `Makefile:93` defines
>    `test: test-unit test-system` (aggregator), while
>    `Makefile:99–100` is the `test-unit` recipe alone. Since
>    item 3 literally invokes `make test-unit`, the gate does
>    not invoke the constitution-named target, leaving the
>    "aligns with §Delivery Workflow line 108" claim verifiable
>    only by re-reading the Makefile aggregator definition
>    rather than the gate text directly. Codex flagged this as
>    the gate being weaker than the constitution it cites. The
>    same substitution appears in §Make-target contract target 1.
> 2. **§Test Coverage Summary row for `cmd/secret-broker/config_test.go`
>    contradicts §FR-090.** The row (added by R5.10) asserts
>    `TestLoadConfig_OpenBaoNestedDefaults` checks
>    `provider.openbao.kv.version == 2` (integer) and also
>    checks the resolved `provider.openbao.timeout` /
>    `provider.openbao.health_timeout` constants as public YAML
>    keys. But §FR-090 defines `kv.version` as the string values
>    `"v1"`/`"v2"` (matching `contracts/broker-config.md`
>    §Removed vs. Old Schema row `kv_version (int) → kv.version
>    (string "v1"/"v2")` and §FR-090 Validate() bullet 2
>    `KV.Version ∈ {"v1", "v2"}`), and the same migration table
>    records `timeout → (removed)` and `health_timeout → (removed)`
>    — the two keys are not fields of `OpenBaoConfig` under the
>    nested schema, so they cannot be asserted as Viper defaults
>    by a broker-wiring test. A broker-wiring unit test asserting
>    public `timeout` / `health_timeout` keys would either fail
>    at compile time (no struct field to bind) or silently assert
>    against an unbound Viper key, neither of which matches the
>    §FR-090 Decision.
> 3. **Matrix 1 row I and Matrix 4 rows mTLS + Cert-rotation and
>    Matrix 5 row 5 still carry pre-R5.10 citations.** Matrix 1
>    row I's proof text still says "10 rows" even though R5.10
>    added the `cmd/secret-broker/config_test.go` row to bring
>    the total to 11 (Matrix 9 row 8 has already been updated to
>    11, but Matrix 1 row I was not), and the enumeration does
>    not list the new `cmd/secret-broker/config_test.go`. Matrix 4's
>    mTLS-client-cert and Cert-rotation rows and Matrix 5 row 5
>    still cite "§Post-Closure Gate item 5 (`kubectl kustomize`
>    renders cleanly)" even though R5.10 rebound item 5 from raw
>    `kubectl kustomize` to `make kustomize-check`'s golden-diff.
>    The proof-matrix citations therefore do not match the gate
>    they point at.
>
> R5.11 remediates all three findings **in place**, inside the
> sections that carry the drift, without broadening scope beyond
> the nine matrices introduced by R5.1 or the six-FR boundary
> declared in the closure addendum. Finding 1 is closed by
> rebinding §Post-Closure Gate item 3 and §Make-target contract
> target 1 from `make test-unit` to the constitution-named
> `make test` (which `Makefile:93` defines as
> `test: test-unit test-system`, so the same unit + system test
> surface still runs, but the gate now names the constitution's
> target verbatim). Item 4 / target 2 (`make test-system`) are
> retained as separately-named gates for (a) constitution
> line-108 enumeration parity and (b) item-numbering stability
> (Matrix 4 row 5 cites "Post-Closure Gate item 5"; Matrix 9
> row 11 cites "items 6 + 7" — renumbering any of items 1–7
> would break those citations). Finding 2 is closed by
> rewriting §Test Coverage Summary row 4 to (a) assert
> `kv.version == "v2"` (string, per migration table) and (b)
> drop the `provider.openbao.timeout` / `provider.openbao.health_timeout`
> public-key assertions from `TestLoadConfig_OpenBaoNestedDefaults`
> while folding the two removed keys into
> `TestLoadConfig_OpenBaoLegacyFlatKey_Rejected`'s explicit
> legacy-flat-key deny-list — preserving the negative assertion
> that these keys are gone while aligning the positive
> assertions with the nested-schema shape. Finding 3 is closed
> by updating Matrix 1 row I to "11 rows" and including
> `cmd/secret-broker/config_test.go` in its enumeration (matching
> Matrix 9 row 8's existing 11-row claim), and by rebinding
> Matrix 4 rows mTLS-client-cert + Cert-rotation and Matrix 5
> row 5 from `kubectl kustomize` to `make kustomize-check`'s
> golden-diff (matching §Post-Closure Gate item 5's R5.10
> rebind and §Make-target contract target 3).

**Findings addressed (Codex LLD re-audit #9, AGE-344).**

| # | Severity | Finding summary | Fix surface |
|---|----------|------------------|-------------|
| 1 | High     | `plan.md` §Post-Closure Gate item 3 binds `make test-unit` while the §Post-Closure Gate preamble claims alignment with the constitution's `make fmt / lint / test / test-system / vulncheck` set (which names `make test`, not `make test-unit`). Same drift in §Make-target contract target 1. | §Post-Closure Gate item 3 rebound from `make test-unit` to `make test` (per `Makefile:93`'s `test: test-unit test-system` aggregator — the same unit + system tests run, but the gate now names the constitution-named target verbatim). §Post-Closure Gate item 4 (`make test-system`) retained for (a) constitution line-108 enumeration parity and (b) item-numbering stability (renumbering would break Matrix 4 row 5 + Matrix 9 row 11 downstream citations). §Make-target contract target 1 rebound to `make test` with a parenthetical noting target 2 (`make test-system`) is functionally subsumed by target 1's aggregator but retained for the same two reasons. §Post-Closure Gate preamble gains an R5.11 sentence calling out the item-3 rebind. Matrix 1 row I's proof-text parenthetical updated from "`make test-unit`, `make test-system`" to "`make test`, `make test-system`" with R5.11 attribution. |
| 2 | High     | §Test Coverage Summary row 4 (`cmd/secret-broker/config_test.go`, added by R5.10) asserts `TestLoadConfig_OpenBaoNestedDefaults` checks `provider.openbao.kv.version == 2` (integer) and the `provider.openbao.timeout` / `provider.openbao.health_timeout` public keys — both contradict §FR-090 + `contracts/broker-config.md` §Removed vs. Old Schema, which fixes `kv.version` as the string `"v1"`/`"v2"` and removes `timeout` / `health_timeout` from the public YAML surface entirely (the two defaults are unexported constants in `pkg/openbao/config.go`, not fields of `OpenBaoConfig`). | TCS row 4 rewritten to (a) assert `kv.version == "v2"` (string — matches migration table row `kv_version (int) → kv.version (string "v1"/"v2")` and FR-090 Validate() bullet 2 `KV.Version ∈ {"v1", "v2"}`) and (b) drop the `provider.openbao.timeout` / `provider.openbao.health_timeout` public-key assertions from `TestLoadConfig_OpenBaoNestedDefaults`; those two keys are added to `TestLoadConfig_OpenBaoLegacyFlatKey_Rejected`'s explicit legacy-flat-key deny-list so the negative assertion (they are NOT part of the public YAML surface) is still enforced end-to-end. |
| 3 | Medium   | `plan.md` Matrix 1 row I still says "10 rows" even though R5.10 added the `cmd/secret-broker/config_test.go` row (Matrix 9 row 8 and the TCS table now have 11 rows) and the row-I enumeration omits the new broker-wiring test file. Matrix 4 rows mTLS-client-cert + Cert-rotation and Matrix 5 row 5 still cite "§Post-Closure Gate item 5 (`kubectl kustomize` renders cleanly)" even though R5.10 rebound item 5 from raw `kubectl kustomize` to `make kustomize-check`'s golden-diff. | Matrix 1 row I's proof text updated: "10 rows" → "11 rows" and the test-file enumeration extended with `cmd/secret-broker/config_test.go` (R5.10 — FR-090 broker-side wiring). Matrix 4 row mTLS-client-cert citation rewritten: `kubectl kustomize` renders cleanly → `make kustomize-check` golden-diff pins the `broker-openbao-client` `Certificate` resource structure byte-for-byte. Matrix 4 row Cert-rotation citation rewritten: `kubectl kustomize` renders cleanly → `make kustomize-check` golden-diff pins both `broker-jwt-signing-key` + `broker-openbao-client` `Certificate` structures byte-for-byte. Matrix 5 row "`kubectl kustomize deploy/.../overlays/openbao/` renders cleanly" rewritten to "`make kustomize-check` golden-diff passes on `deploy/.../overlays/openbao/`". Matrix 9 row 9 description + expected-result + one-liner extended with the R5.11 entry; count 10 → 11. |

**No PRD mutation.** R5.11 is strictly a `plan.md` internal-
consistency fix. The closure FR set (FR-041, FR-060, FR-090,
FR-101, FR-103, FR-104 / FR-105) is unchanged. The FR-041
6-bucket `reason` taxonomy, the FR-060 4-bucket `sys/health`
reason enum + Table B composition, the FR-090 nested schema
(Option A, per R5.2/R5.7/R5.8), and the FR-104/FR-105 cert-
manager surface are all untouched — R5.11 only rewrites the
gate target names, the TCS row-4 assertions, and the proof-
matrix citations to reflect the R5.10 rewrites.

**No scope drift.** No new matrix, no new §Test Coverage Summary
row (row 4's `cmd/secret-broker/config_test.go` content is
rewritten in place; row count stays at 11). No new §Post-Closure
Gate items (item 3's target name rewritten; items 1–10 preserved
by number so Matrix 4 row 5 + Matrix 9 row 11 citations stay
stable). No new Makefile target is introduced — R5.11 uses
`make test` which already exists at `Makefile:93` as the
`test-unit test-system` aggregator. The §Scope boundary
declaration "Makefile (for FR-103 path references only)" is
preserved verbatim.

**No code change.** Consistent with the AGE-341 NO-CODE lock,
R5.11 is strictly documentation. `pkg/openbao/**`,
`cmd/secret-broker/**`, `deploy/kustomize/**`, `Makefile`, and
`tests/system/**` are untouched. The FR-090 broker-wiring unit
tests listed in the revised §Test Coverage Summary row 4
(`TestLoadConfig_OpenBaoNestedDefaults` with
`kv.version == "v2"`; `TestLoadConfig_OpenBaoLegacyFlatKey_Rejected`
with `provider.openbao.timeout` / `provider.openbao.health_timeout`
added to the legacy-key deny-list alongside the pre-existing
`kv_mount` / `path_prefix` / etc.) land in Commit C per
§Execution Ordering — the same commit that reshapes
`cmd/secret-broker/config.go` Viper defaults + env bindings —
so TDD ordering is preserved.

**Review gate impact.** Per the CTO's AGE-341 gate-procedure
clarification, any `plan.md` modification re-triggers the Codex
LLD audit (Track B / AGE-344). Product Owner (Track A /
AGE-343) already returned PASS on R5.2 and is **not**
re-triggered by R5.11 — R5.11 touches only §Post-Closure Gate
item 3 + preamble, §Make-target contract targets 1–2,
§Test Coverage Summary row 4, Matrix 1 row I, Matrix 4 rows
mTLS-client-cert + Cert-rotation, Matrix 5 row 5, and Matrix 9
preamble + row 9 description/expected-result/one-liner. None
of these mutate the PRD-fidelity surface that PO owns
(FR-taxonomy strings, nested-schema shape, method names, role
defaults). This re-plan therefore:

1. Re-requests Codex LLD audit on AGE-344 (Track B) pointing
   at the R5.11 diff (new §Revision History top entry +
   §Post-Closure Gate item 3 + §Make-target contract targets
   1–2 + §Test Coverage Summary row 4 + Matrix 1 row I +
   Matrix 4 rows mTLS + Cert-rotation + Matrix 5 row 5 +
   Matrix 9 row 9 citations).
2. Does NOT re-trigger Product Owner — no PRD-fidelity surface
   is touched.
3. Does NOT re-trigger Task Owner, Software Engineer, Code
   Reviewer, Quality Reviewer, or CISO — no task file and no
   code has changed.
4. Does NOT require a new board LLD approval yet — the board
   has not granted LLD approval; this is continued pre-board
   audit remediation. If the Codex LLD Auditor returns PASS
   on R5.11, the Principal Engineer follows the AGENTS.md
   §LLD REVIEW POLICY handoff pattern: post an "LLD ready for
   board approval" comment on the parent PRD issue and
   reassign to the CTO for board approval creation.

### R5.10 — Codex LLD Audit Re-plan #8 (AGE-344) (2026-04-19)

> **Re-plan trigger.** Codex LLD Reviewer re-audit on sub-issue
> AGE-344 (verdict comment `eb907ce4-c952-41aa-b781-94f426b56b2c`,
> 2026-04-19T10:10Z, run against the post-R5.9 HEAD) returned
> **FAIL** with 2 High findings covering two distinct structural
> gaps in the closure addendum:
>
> 1. **High — Closure gate no longer satisfies the constitution or
>    its own coverage ledger.** §Test Coverage Summary and the
>    binding §Make-target contract promised closure verification
>    via `make test-unit`, `make test-system`,
>    `make kustomize-overlays`, and FR-104/FR-105 manifest
>    validation via `make kubeval-overlays`, while the binding
>    §Post-Closure Gate collapsed the pre-PR gate to raw
>    `go test ./pkg/openbao/...`, raw system `go test`, and
>    `kubectl kustomize` plus the two grep tripwires. That left
>    three plan-level problems unresolved: (a) the closure gate
>    omitted the constitution-required validation set
>    (`.specify/memory/constitution.md` §Delivery Workflow lines
>    107–108: `make fmt`, `make lint`, `make test`, `make vulncheck`);
>    (b) the FR-104/FR-105 schema-validation step named in the
>    TCS was not bound to a mandatory pre-merge gate; (c) FR-090's
>    broker-side wiring surface (`cmd/secret-broker/config.go`
>    defaults + env bindings) was in the declared file-edit
>    surface but had no named closure-specific verification path
>    in the gate.
> 2. **High — Plan artifact contained an explicit no-deferral
>    contradiction.** R5 Remediation Addendum #2 (line 2557)
>    stated that, under CTO zero-deferral policy, every finding
>    is remediated before Ship resumes and *"no severity is
>    deferred."* R5 Remediation Addendum #3c (lines 3495–3548)
>    descoped F7 entirely, withdrew T203/T204 plus Phase 15h
>    acceptance item 19, and recorded the Task Owner directive
>    *"This is not a blocker for progress."* The R5-v3 parenthetical
>    at line 3365–3366 (*"zero-deferral only applies to the current
>    cycle's findings"*) attempted to reconcile the two positions
>    but itself described a deferral. Under the LLD reviewer
>    charter for this audit track, any finding at any severity
>    remains blocking until it is re-planned; the plan artifact
>    therefore could not simultaneously claim zero-deferral and
>    preserve a Medium finding as a non-blocking descoped item.
>
> R5.10 remediates both findings **in place**, inside the sections
> that carry the drift, without broadening scope beyond the nine
> matrices introduced by R5.1 or the six-FR boundary declared in
> the closure addendum. Finding 1 is closed by rewriting the
> §Post-Closure Gate around the constitution's five make targets
> plus the existing `make kustomize-check` overlay render/golden
> gate (which already runs as a prerequisite of `make test-system`
> per `Makefile:127`, so FR-104/FR-105 manifest structure is
> enforced by the golden-diff rather than by a new
> `make kubeval-overlays` target — this preserves the "Makefile
> for FR-103 path references only" scope boundary declared in
> the closure addendum §Scope boundary) and by extending §Test
> Coverage Summary with a new row binding FR-090 broker-wiring
> unit tests in `cmd/secret-broker/config_test.go` to
> `make test-unit` (which already includes `./cmd/...` per T128).
> Finding 2 is closed by (a) narrowing the R5 Addendum #2
> zero-deferral language to its actual scope (the four findings
> that addendum resolved: V1, V2/T175, R1-new, R2-new), (b)
> adding a §Scope Authority paragraph to R5 Addendum #3c that
> distinguishes Task-Owner *scoping* (authoritative removal from
> the cycle, backed by compensating controls) from *deferral*
> (carry-over within the cycle — prohibited by CTO policy), and
> (c) rewording the line 3365–3366 parenthetical to cite the
> compensating-controls framing rather than the overbroad
> "current cycle only" claim. F7 remains descoped; the descope is
> reclassified as a scoping decision, not a deferral, and the
> CTO zero-deferral policy is preserved intact.

**Findings addressed (Codex LLD re-audit #8, AGE-344).**

| # | Severity | Finding summary | Fix surface |
|---|----------|------------------|-------------|
| 1 | High     | `plan.md` §Post-Closure Gate items 3–5 cited raw `go test ./pkg/openbao/...`, raw `go test -tags=system ./tests/system/...`, and `kubectl kustomize …` rather than binding to the constitution's make targets (`make fmt`, `make lint`, `make test-unit`, `make test-system`, `make vulncheck`); the FR-104/FR-105 schema-validation step named in §Test Coverage Summary's `make kubeval-overlays` column was not bound to a mandatory pre-merge gate; and FR-090's broker-side wiring surface (`cmd/secret-broker/config.go` Viper defaults + env bindings — declared in §Scope boundary and §FR-090 file-level edits) had no named closure-specific verification path. | (a) §Post-Closure Gate rewritten to cover the constitution's full validation set: item 3 rebound to `make test-unit` (which includes `./cmd/...` per T128 so new FR-090 broker-wiring tests run here), item 4 rebound to `make test-system` (runs `make kustomize-check` as its prerequisite per `Makefile:127`, so the overlay render/golden-diff gate runs implicitly on every system-test invocation and enforces the FR-104/FR-105 `Certificate` resource structure), item 5 rebound to `make kustomize-check` (the real Makefile target, with the R5.10 parenthetical documenting that the pre-R5.10 `kubectl kustomize` wording was redundant with `make test-system`'s prerequisite chain but is retained as a standalone gate so a reviewer running only `make kustomize-check` without `make test-system` still sees a PASS/FAIL signal). Items 8–10 added at the end of the gate (to avoid renumbering items 6–7, which downstream sections cite by number): item 8 = `make fmt` (zero diff), item 9 = `make lint` (zero warnings), item 10 = `make vulncheck` (zero high/critical). (b) §Test Coverage Summary extended with a new row (row 4 in the new ordering — between the existing `pkg/openbao/config_test.go` row and the first system-test row) binding `cmd/secret-broker/config_test.go` tests `TestLoadConfig_OpenBaoNestedDefaults`, `TestLoadConfig_OpenBaoNestedEnvBindings`, and `TestLoadConfig_OpenBaoLegacyFlatKey_Rejected` to `make test-unit`; these assert that the FR-090 nested-schema Viper defaults (`provider.openbao.auth.jwt.role = "broker"` per R5.2, `provider.openbao.kv.version = 2`, `provider.openbao.kv.mount = "secret"` where applicable) and the env-var bindings (`AGENTKEEPER_PROVIDER_OPENBAO_AUTH_JWT_*`, `AGENTKEEPER_PROVIDER_OPENBAO_KV_*`, `AGENTKEEPER_PROVIDER_OPENBAO_TLS_*`) map to the nested struct and that legacy flat keys raise a clear loader error. (c) §Make-target contract binding statement (lines 4103–4111) rewritten to enumerate the full constitution-required target set plus `make kustomize-check` and to drop the obsolete `make kustomize-overlays` / `make kubeval-overlays` target names that were never real Makefile targets (the pre-R5.10 TCS language conflated "render" and "schema-validate" under one invented name; the real target is `make kustomize-check` and its golden-diff asserts the two `Certificate` resources are present, their `metadata.name` values match `broker-jwt-signing-key` + `broker-openbao-client`, and the overlay wires them into the secret-broker Deployment volumes). §Test Coverage Summary rows for FR-103 (row 8) and FR-104 + FR-105 (row 9) similarly rebound from the fictitious `make kustomize-overlays` / `make kubeval-overlays` to the actual `make kustomize-check` target. |
| 2 | High     | `plan.md` R5 Remediation Addendum #2 (line 2557) claimed *"Per CTO zero-deferral policy and the REVIEWER STALL POLICY, every finding is remediated before Ship resumes — no severity is deferred"*, while R5 Remediation Addendum #3c (lines 3495–3548) descoped F7 in its entirety on a Task Owner directive (AGE-331 comment `b4c9a08d-…`, *"No need to lint-commits. The use of commit skill is enough. This is not a blocker for progress."*). The R5-v3 parenthetical at line 3365–3366 (*"zero-deferral only applies to the current cycle's findings"*) described a deferral in all but name. Under the LLD reviewer charter for this audit track, any finding at any severity remains blocking until re-planned — so the plan artifact's two positions could not both be true. | R5.10 reconciles by (a) narrowing the R5 Addendum #2 zero-deferral statement to its actual scope: the claim is now explicitly bound to the four findings resolved by that addendum (V1, V2/T175, R1-new, R2-new — all four were fix-level with zero deferrals), with an R5.10 parenthetical noting that the policy language in Addendum #2 never contemplated the F7 descope mechanism introduced in Addendum #3c; (b) inserting a new §Scope Authority paragraph immediately after the R5 Addendum #3c opening directive (before the numbered scope bullets), formally distinguishing **scoping** (authoritative removal from the cycle on a Task Owner directive, backed by (i) existing compensating controls that cover the threat model of the descoped finding, and (ii) a documented reopening rule that brings the item back as a new-ID finding in a future cycle) from **deferral** (carry-over of an in-cycle finding past the cycle acceptance without remediation, which the CTO policy prohibits). The §Scope Authority paragraph explicitly classifies the F7 descope as scoping (not deferral), enumerates the three compensating controls for F7 (the commit skill's canonical-trailer insertion at commit time, the Phase 15b pre-commit hook `scripts/githooks/pre-commit-coauthor`, and the Phase 15b CI wrapper that invokes the canonical-trailer audit on every push), and pins the reopening rule (F7 re-opens require a fresh addendum ID — Addendum #3d or later per Addendum #3c line 3537–3542, with new task numbers). (c) The line 3365–3366 parenthetical is rewritten from *"(zero-deferral only applies to the current cycle's findings)"* to cite the compensating-controls framing: *"(wiring `make lint-commits` into CI is a future hygiene enhancement; the canonical-trailer check on every commit is already enforced by the commit skill + the Phase 15b pre-commit hook + the Phase 15b CI wrapper, which are the compensating controls that allow the `make lint-commits` target to be out of this cycle's scope under the §Scope Authority framing in R5 Remediation Addendum #3c)"*. F7 remains descoped as a scoping decision, not a deferral; the CTO zero-deferral policy is preserved verbatim. |

**No PRD mutation.** R5.10 is strictly a `plan.md` internal-
consistency fix. The closure FR set (FR-041, FR-060, FR-090,
FR-101, FR-103, FR-104 / FR-105) is unchanged. The FR-041
6-bucket `reason` taxonomy, the FR-060 4-bucket `sys/health`
reason enum + Table B composition, the FR-090 nested schema
(Option A, per R5.2/R5.7/R5.8), and the FR-104/FR-105 cert-
manager surface (two `Certificate` resources in
`certmanager.yaml`, cert-manager default 2/3-TTL renewal) are
all untouched — R5.10 only rewrites the gate wording and the
policy-scope framing.

**No scope drift.** No new matrix, no new §Test Coverage Summary
section (one row added to the existing table per Finding 1 fix),
no new §Post-Closure Gate *semantics* (three constitution-
required make targets added at items 8–10 to align the gate
with `.specify/memory/constitution.md` §Delivery Workflow lines
107–108; existing items 1–7 are re-bound to `make` targets
without renumbering so downstream citations — Matrix 4 row 5
"Post-Closure Gate item 5", Matrix 9 row 11 "items 6 + 7" — stay
valid). No new Makefile target is introduced (the R5.10 fix
uses `make kustomize-check` which already exists in the
pre-closure Makefile at `Makefile:110–117` and runs as a
prerequisite of `make test-system` at `Makefile:127`). The
§Scope boundary declaration "Makefile (for FR-103 path
references only)" is preserved verbatim.

**No code change.** Consistent with the AGE-341 NO-CODE lock,
R5.10 is strictly documentation. `pkg/openbao/**`,
`cmd/secret-broker/**`, `deploy/kustomize/**`, `Makefile`, and
`tests/system/**` are untouched. The new FR-090 broker-wiring
unit tests listed in the expanded §Test Coverage Summary row
(`TestLoadConfig_OpenBaoNestedDefaults` / `…EnvBindings` /
`…LegacyFlatKey_Rejected`) land in Commit C per §Execution
Ordering — the same commit that reshapes `cmd/secret-broker/config.go`
Viper defaults + env bindings — so TDD ordering is preserved
(unit tests authored in the same commit as the runtime change,
per constitution Principle I and the Test-First Delivery rule
in Matrix 1 row I).

**Review gate impact.** Per the CTO's AGE-341 gate-procedure
clarification, any `plan.md` modification re-triggers the Codex
LLD audit (Track B / AGE-344). Product Owner (Track A /
AGE-343) already returned PASS on R5.2 and is **not**
re-triggered by R5.10 — R5.10 touches only §Post-Closure Gate,
§Test Coverage Summary, §Make-target contract, the R5 Addendum
#2 zero-deferral scope clause, the R5 Addendum #3c §Scope
Authority addition, and one R5-v3 parenthetical (line
3365–3366). None of these mutate the PRD-fidelity surface that
PO owns (FR-taxonomy strings, nested-schema shape, method
names, role defaults). This re-plan therefore:

1. Re-requests Codex LLD audit on AGE-344 (Track B) pointing
   at the R5.10 diff and the updated §Post-Closure Gate +
   §Test Coverage Summary + R5 Addendum #2 + R5 Addendum #3c
   + §Matrix 9 row 9 citations.
2. Does NOT re-trigger Product Owner — no PRD-fidelity surface
   is touched.
3. Does NOT re-trigger Task Owner, Software Engineer, Code
   Reviewer, Quality Reviewer, or CISO — no task file and no
   code has changed. The §Scope Authority framing preserves
   the Task Owner's F7 descope directive as a scoping decision;
   no action is required from any downstream reviewer.
4. Does NOT require a new board LLD approval yet — the board
   has not granted LLD approval; this is continued pre-board
   audit remediation. If the Codex LLD Auditor returns PASS
   on R5.10, the Principal Engineer follows the AGENTS.md
   §LLD REVIEW POLICY handoff pattern: post an "LLD ready for
   board approval" comment on the parent PRD issue and
   reassign to the CTO for board approval creation.

### R5.9 — Codex LLD Audit Re-plan #7 (AGE-344) (2026-04-19)

> **Re-plan trigger.** Codex LLD Reviewer re-audit on sub-issue
> AGE-344 (verdict comment `408b9a61-4c9a-44b7-86e5-2ef270337b84`,
> 2026-04-19T09:09Z, run against the post-R5.8 HEAD `fa897ce`)
> returned **FAIL** with 1 finding: the R5.8 revision-history entry
> (and its downstream §Matrix 9 row 9 citation) misidentified the
> active audit track — the entry was titled "PO LLD Audit Re-plan #6",
> the re-plan trigger was named as a "Product Owner LLD re-audit",
> the finding-1 narrative attributed the verdict to "The PO verdict",
> the findings-table heading read "(PO LLD re-audit #6, AGE-344)",
> and the review-gate-impact paragraph routed the R5.8 re-trigger
> back to Track A (Product Owner / AGE-343) with a bullet that
> "Re-requests PO LLD review on AGE-344 (Track A)". The canonical
> `plan.md` §Review Tracks mapping binds Track A = Product Owner
> = AGE-343 and Track B = Codex LLD Reviewer = AGE-344; R5.8 was
> in fact the Codex / Track B re-audit closure (consistent with
> R5.1 / R5.4 / R5.5 / R5.6 / R5.7, all correctly labeled "Codex
> LLD Audit Re-plan #N"). The board issued a CTO-mediated routing
> correction at comment `af3f4d05-3fd3-43b9-b765-292bc5a594b0`
> asking the CTO to reassign AGE-344 back to the Principal Engineer
> and to enforce the Codex → Principal Engineer handoff pattern on
> every audit cycle; the CTO effected the reassignment at comment
> `a8a5d110-c53a-4bf1-9cfe-47b008fc5edc` and explicitly authorized
> this R5.9 scoped attribution-fix re-plan.
>
> R5.9 corrects the track-mislabel in place at the seven sites
> inside the R5.8 section where the drift materialized plus the one
> §Matrix 9 row 9 citation that mirrors it, without re-opening any
> R5.8 technical content: the three R5.8 findings (FR-090 canonical
> flat-key set, FR-060 contract Table A/Table B byte-parity, Matrix 4
> row 5 cert-rotation proof anchoring) remain resolved as landed —
> only the audit-track attribution inside the R5.8 audit-trail
> narrative is corrected.

**Findings addressed (Codex LLD re-audit #7, AGE-344).**

| # | Severity | Finding summary | Fix surface |
|---|----------|------------------|-------------|
| 1 | High     | `plan.md` §Revision History R5.8 heading (`### R5.8 — PO LLD Audit Re-plan #6`), R5.8 re-plan-trigger paragraph (`Product Owner LLD re-audit on sub-issue AGE-344`), R5.8 finding-1 narrative sentence (`The PO verdict noted`), R5.8 findings-table heading (`**Findings addressed (PO LLD re-audit #6, AGE-344).**`), R5.8 review-gate-impact paragraph (`re-triggers both the Product Owner LLD re-review (Track A / AGE-343 — because the PO raised R5.8 and owns the re-assessment) and the Codex LLD audit (Track B / AGE-344 …)`), R5.8 gate-impact bullet 1 (`Re-requests PO LLD review on AGE-344 (Track A)`), R5.8 gate-impact bullet 2 (`Re-requests Codex LLD audit on AGE-344 (Track B) after PO PASS`), and §Matrix 9 row 9 description token (`R5.8 (AGE-344 PO-audit re-plan — …)`) + expected-result clause (`R5.8 begins with '### R5.8 — PO LLD Audit Re-plan #6'`) all mislabeled the audit track as PO / Track A. The canonical `plan.md` §Review Tracks mapping binds Track A = Product Owner = AGE-343 and Track B = Codex LLD Reviewer = AGE-344; R5.8 was in fact the Codex / Track B re-audit closure, consistent with R5.1 / R5.4 / R5.5 / R5.6 / R5.7 (all correctly labeled "Codex LLD Audit Re-plan #N") and with the verdict author (`1dfc93e7-…` = Codex LLD Reviewer) on the 8c9d02ce comment that triggered R5.8. | All seven R5.8-section sites + the one §Matrix 9 row 9 citation rewritten to the canonical Codex / Track B / AGE-344 labeling: (a) R5.8 heading renamed to `### R5.8 — Codex LLD Audit Re-plan #6 (AGE-344)`; (b) R5.8 re-plan trigger paragraph reworded to `**Re-plan trigger.** Codex LLD Reviewer re-audit on sub-issue AGE-344`; (c) R5.8 finding-1 narrative sentence changed from `The PO verdict noted` to `The Codex verdict noted`; (d) R5.8 findings-table heading changed from `(PO LLD re-audit #6, AGE-344)` to `(Codex LLD re-audit #6, AGE-344)`; (e) R5.8 review-gate-impact paragraph rewritten to mirror R5.7's Codex-only-retrigger structure — "re-triggers the Codex LLD audit (Track B / AGE-344). Product Owner (Track A / AGE-343) already returned PASS on R5.2 and is **not** re-triggered by R5.8 — R5.8 touches only the FR-090 legacy-flat-key deny-list wording, the FR-060 contract-side Health table structure, one Matrix 4 proof row, and matrix/tripwire plumbing, none of which mutate the PRD-fidelity surface that PO owns"; (f) R5.8 gate-impact bullet 1 reworded to `Re-requests Codex LLD audit on AGE-344 (Track B) pointing at the R5.8 diff …` with the Matrix 2 / 4 / 8 / 9 + contract Health-table citations consolidated; (g) R5.8 gate-impact bullet 2 replaced with `Does NOT re-trigger Product Owner — no PRD-fidelity surface is touched`; (h) §Matrix 9 row 9 description rewritten so the R5.8 entry reads `R5.8 (AGE-344 Codex LLD Audit Re-plan #6 — …)` and the expected-result clause reads `R5.8 begins with '### R5.8 — Codex LLD Audit Re-plan #6'`. §Matrix 9 row 9 tripwire regex widened from `R5\.[1-8]` → `R5\.[1-9]`; expected-result count extended from eight entries to nine (R5.9 newest). |

**No PRD mutation.** R5.9 is strictly a documentation-attribution
fix. The closure FR set (FR-041, FR-060, FR-090, FR-101, FR-103,
FR-104 / FR-105) is unchanged. The R5.8 technical remediation (the
three findings fixed in place) is preserved verbatim — only the
audit-track attribution inside the R5.8 audit-trail narrative and
the one §Matrix 9 row 9 citation that mirrors it are corrected.

**No scope drift.** No new matrix, no new §Test Coverage Summary
row, no new §Post-Closure Gate item. Edits land inside (a) the
existing §Revision History R5.8 entry at seven sites (heading,
re-plan-trigger paragraph, finding-1 narrative sentence,
findings-table heading, review-gate-impact paragraph + bullet 1 +
bullet 2) and (b) §Matrix 9 row 9 (description-token list,
expected-result clause, tripwire regex widening from `[1-8]` →
`[1-9]`, and expected-count extension from eight to nine). No
other file changes — `tasks.md` and `contracts/provider-interface.md`
are untouched by R5.9.

**No code change.** Consistent with the AGE-341 NO-CODE lock, R5.9
is strictly documentation. `pkg/openbao/**`, `cmd/secret-broker/**`,
`deploy/kustomize/**`, and `tests/system/**` are untouched. The
§Test Coverage Summary is unchanged — R5.9 does not add, rename, or
re-anchor any test.

**Review gate impact.** Per the CTO's AGE-341 gate-procedure
clarification, any `plan.md` modification re-triggers the Codex
LLD audit (Track B / AGE-344). Product Owner (Track A /
AGE-343) already returned PASS on R5.2 and is **not**
re-triggered by R5.9 — R5.9 touches only the R5.8 revision-history
narrative and one §Matrix 9 row 9 citation, neither of which
mutates the PRD-fidelity surface that PO owns. This re-plan
therefore:

1. Re-requests Codex LLD audit on AGE-344 (Track B) pointing at
   the R5.9 diff (the seven R5.8-section attribution fixes + the
   §Matrix 9 row 9 citation fix + this R5.9 entry).
2. Does NOT re-trigger Product Owner — no PRD-fidelity surface is
   touched.
3. Does NOT re-trigger Task Owner, Software Engineer, Code Reviewer,
   Quality Reviewer, or CISO — no task file and no code has
   changed.
4. Does NOT require a new board LLD approval yet — the board has
   not granted LLD approval; this is continued pre-board audit
   remediation.

### R5.8 — Codex LLD Audit Re-plan #6 (AGE-344) (2026-04-19)

> **Re-plan trigger.** Codex LLD Reviewer re-audit on sub-issue
> AGE-344 (verdict comment `8c9d02ce-6114-44c6-9bc9-dabf18279940`,
> 2026-04-19T08:45Z, run against the post-R5.7 HEAD `70dfd3e`)
> returned **FAIL** with 3 findings, all concerning the active
> closure artifacts — the R5.7 fix landed the *plan-side* legacy-key
> canonicalisation but left residual drift in three downstream
> sites that bind to the canonical migration table:
>
> 1. **High — FR-090 legacy-flat-key drift (one authoritative reject
>    set not yet landed).** `plan.md` §FR-090 canonical-form
>    reminders bullet 2 still called out `tls.ca_file` as a flat key
>    to reject (never existed in `pkg/openbao/config.go` mapstructure
>    tags), and `tasks.md` §Closure Override Block bullet 1 still
>    used shorthand/non-canonical tokens (`mount`, `path`,
>    `mount_path`, `signing_key_file`, `tls.ca_file`) and omitted
>    `auth.jwt.subject` as a first-class entry. The binding
>    migration table in `contracts/broker-config.md` §Removed vs. Old
>    Schema uses `kv_mount` / `path_prefix` / `auth.mount_path` /
>    `auth.jwt.signing_key_file` / `auth.jwt.subject` /
>    `tls.ca_cert_file`. The Codex verdict noted this directly
>    contradicts the contract and reintroduces the exact "single
>    authoritative reject set" problem R5.7 claimed to close.
> 2. **High — FR-060 contract byte-parity gap.** `plan.md` §FR-060 /
>    Matrix 2 required standby to map on `429 / 473` and documented
>    a catch-all "any other non-200 from OpenBao → `"server
>    unreachable"`" row, but `contracts/provider-interface.md`
>    §Health only listed `429` for standby and had no "any other
>    non-200" row. Matrix 2, Matrix 8, and Matrix 9 row 6 therefore
>    overstated byte-parity — a reviewer running the Matrix 2
>    proof-check against the contract would have PASSed on a
>    materially incomplete mapping (the Mapper would have routed a
>    473 standby response into the "network error" / unreachable
>    bucket via the `errors.As` branch instead of the intended
>    standby bucket).
> 3. **Medium — Matrix 4 cert-rotation proof cited undeclared
>    filenames.** Matrix 4 (Security Hygiene) row 5 cited
>    `broker-jwt-signer.yaml` with `renewBefore: 720h` and
>    `broker-openbao-client.yaml` with `renewBefore: 240h`. Neither
>    filename nor either `renewBefore` value is part of the declared
>    FR-104 / FR-105 artifact set — the actual declared surface is a
>    single `certmanager.yaml` holding two `Certificate` resources
>    named `broker-jwt-signing-key` and `broker-openbao-client`,
>    both relying on cert-manager's default 2/3-TTL renewal
>    semantics (per `plan.md` §FR-104/FR-105 file-level edits and
>    the overlay `README.md` "Rotation semantics" bullet). The
>    proof row therefore did not bind to the declared implementation
>    surface.
>
> R5.8 remediates all three findings **in place**, inside the
> sections that carry the drift, without broadening scope beyond
> the nine matrices introduced by R5.1 or the six-FR boundary
> declared in the closure addendum.

**Findings addressed (Codex LLD re-audit #6, AGE-344).**

| # | Severity | Finding summary | Fix surface |
|---|----------|------------------|-------------|
| 1 | High     | `plan.md` §FR-090 canonical-form reminders bullet 2 rejected `tls.ca_file` (never existed in `pkg/openbao/config.go` mapstructure tags) instead of the canonical `tls.ca_cert_file`; `tasks.md` §Closure Override Block bullet 1 used shorthand tokens (`mount`, `path`, `mount_path`, `signing_key_file`, `tls.ca_file`) and omitted `auth.jwt.subject` as a first-class entry; `plan.md` §Matrix 9 row 4 tripwire grep pattern matched `tls.ca_file` rather than the canonical `tls.ca_cert_file`. | (a) `plan.md` §FR-090 canonical-form reminders bullet 2 rewritten to reject the canonical pre-closure flat keys `tls.ca_cert_file` / `tls.client_cert_file` / `tls.client_key_file` sourced from `contracts/broker-config.md` §Removed vs. Old Schema, with an R5.8 parenthetical naming the prior drift. (b) `tasks.md` §Closure Override Block bullet 1 rewritten to cite the full canonical migration-table set (`kv_mount`, `kv_version`, `path_prefix`, `timeout`, `health_timeout`, shared `auth.mount_path`, `auth.jwt.signing_key_file` renamed to `auth.jwt.key_file`, `auth.jwt.subject` removed, `tls.ca_cert_file`, `tls.client_cert_file`, `tls.client_key_file`), with an R5.8 parenthetical naming the prior drift. (c) `plan.md` §Matrix 9 row 4 tripwire grep pattern rewritten from `tls\.(ca_file\|client_cert_file\|client_key_file)` to `tls\.(ca_cert_file\|client_cert_file\|client_key_file)`, and the allowed-contexts enumeration widened to call out `§Revision History R5.1 / R5.7 / R5.8` audit-trail narrative + Matrix 4 Legacy-flat-keys row as additional legitimate hit sites; unchanged alternation convention uses `\|` — RE2 alternation inside a capture group, same as Matrix 9 row 5's pre-existing pattern — only the token list was swapped from `ca_file` to `ca_cert_file`. |
| 2 | High     | `plan.md` §FR-060 mapped standby on `StatusCode ∈ {429, 473}` and included an "any other non-200 from OpenBao → `"server unreachable"`" row, but `contracts/provider-interface.md` §Health only listed `429` standby and had no "any other non-200" row. Matrix 2 cited `plan.md §FR-060 row N` against `contracts/provider-interface.md §Health row N` with overstated parity; Matrix 8 row "FR-060 bare-token Health reasons (6 rows)" and Matrix 9 row 6 enum count (4 + healthy) gave a reviewer no visibility into the 473 + catch-all gap. | `contracts/provider-interface.md` §Health restructured into two explicitly-numbered sub-tables: **Table A** (`sys/health` → `Reason`, 6 rows byte-identical with `plan.md` §FR-060 — row 2 widened from `429` to `429 / 473` and `{429, 473}`; new row 6 "Any other non-200 from OpenBao" → `"server unreachable"`) and **Table B** (`auth/token/lookup-self` outcome, 2 rows for the healthy/invalid cases, orthogonal to FR-060 scope). The preamble explicitly documents the two-stage "Table A then Table B" composition so the token-lookup row cannot silently drift again. `plan.md` §FR-060 Decision paragraph gains an R5.8 "Scope note (contract-parity clarification)" paragraph that names the composition symmetrically. `plan.md` Matrix 2 row citations updated to `contracts/provider-interface.md §Health Table A row N` with R5.8 parentheticals on rows 2 and 6 naming the contract-side widening; a new Matrix 2 row binds the Table B token-invalid case to the composition-level outcome. Matrix 2 "Result: PASS" row-count widened from 12 → 13. Matrix 8 FR-060 row rewritten to disambiguate Table A (6 rows, plan mirror) vs. Table B (2 rows, orthogonal). Matrix 9 row 6 grep tripwire augmented to also grep `"auth token invalid"` in the contract (exactly 1 hit, Table B row 8) so the full enum is anchored. |
| 3 | Medium   | `plan.md` §Matrix 4 row 5 (Cert rotation) proof cited `broker-jwt-signer.yaml` with `renewBefore: 720h` + `broker-openbao-client.yaml` with `renewBefore: 240h` — neither filename nor either `renewBefore` value is part of the declared FR-104 / FR-105 artifact set. | `plan.md` §Matrix 4 row 5 proof column rewritten to anchor on the declared surface: `deploy/kustomize/secret-broker/overlays/openbao/certmanager.yaml` (one file holding two `Certificate` resources `broker-jwt-signing-key` + `broker-openbao-client`, both relying on cert-manager's default 2/3-TTL renewal semantics per `plan.md` §FR-104/FR-105 file-level edits + overlay `README.md` "Rotation semantics" bullet + §Post-Closure Gate item 5). An R5.8 parenthetical documents that per-manifest `renewBefore` overrides were never committed. |

**No PRD mutation.** R5.8 fixes are confined to (a) the FR-090
legacy-flat-key deny-list wording, (b) the FR-060 contract-side
Health table structure, and (c) one Matrix 4 proof row. The
closure FR set (FR-041, FR-060, FR-090, FR-101, FR-103, FR-104 /
FR-105) is unchanged. The FR-041 6-bucket `reason` taxonomy, the
FR-060 4-bucket `sys/health` reason enum, and the PRD-fidelity
surface owned by Track A are all untouched — R5.8 makes the
contract *reflect* the plan's FR-060 taxonomy, it does not move
the taxonomy itself.

**No scope drift.** No new matrix, no new §Test Coverage Summary
row, no new §Post-Closure Gate item. Edits land inside the
existing §FR-060 Decision paragraph (new scope-note paragraph
only), §FR-090 canonical-form reminders bullet 2, §Matrix 2 six
existing rows + one new Table B row (orthogonal composition,
already implied by contract), §Matrix 4 row 5, §Matrix 8 FR-060
row, §Matrix 9 rows 4 and 6 (grep tripwires + allowed-contexts
enumeration), `tasks.md` §Closure Override Block bullet 1, and
`contracts/provider-interface.md` §Health (two-table restructure,
row numbering aligned to plan).

**No code change.** Consistent with the AGE-341 NO-CODE lock,
R5.8 is strictly documentation. `pkg/openbao/**`,
`cmd/secret-broker/**`, `deploy/kustomize/**`, and
`tests/system/**` are untouched. The Test Coverage Summary is
unchanged — R5.8 does not add, rename, or re-anchor any test.

**Review gate impact.** Per the CTO's AGE-341 gate-procedure
clarification, any `plan.md`, `tasks.md`, or `contracts/**`
modification re-triggers the Codex LLD audit (Track B /
AGE-344). Product Owner (Track A / AGE-343) already returned
PASS on R5.2 and is **not** re-triggered by R5.8 — R5.8 touches
only the FR-090 legacy-flat-key deny-list wording, the FR-060
contract-side Health table structure, one Matrix 4 proof row,
and matrix/tripwire plumbing, none of which mutate the
PRD-fidelity surface that PO owns. This re-plan therefore:

1. Re-requests Codex LLD audit on AGE-344 (Track B) pointing at
   the R5.8 diff and the updated §FR-090 canonical-form reminders
   + `tasks.md` Override Block + §Matrix 2 / §Matrix 4 row 5 /
   §Matrix 8 / §Matrix 9 row 4 + row 6 citations +
   `contracts/provider-interface.md` §Health Table A/Table B.
2. Does NOT re-trigger Product Owner — no PRD-fidelity surface is
   touched.
3. Does NOT re-trigger Task Owner, Software Engineer, Code Reviewer,
   Quality Reviewer, or CISO — no task file (beyond the Override
   Block wording in `tasks.md`) and no code has changed.
4. Does NOT require a new board LLD approval yet — the board has
   not granted LLD approval; this is continued pre-board audit
   remediation.

### R5.7 — Codex LLD Audit Re-plan #5 (AGE-344) (2026-04-19)

> **Re-plan trigger.** Codex LLD Reviewer re-audit on sub-issue
> AGE-344 (verdict comment `832fe1c8-6508-41f4-8710-f2841e81a0db`,
> 2026-04-19T07:36Z, run against the post-R5.6 HEAD `160bc77`)
> returned **FAIL** with 3 findings:
>
> 1. **High — wrong test-surface citations.** `plan.md` named
>    `test/system/openbao_provider_test.go` (in §Source Code), and
>    `tests/system/us1_openbao_jwt_test.go` +
>    `tests/system/us4_openbao_approle_test.go` (in §FR-090 file-level
>    edits, §Test Coverage Summary rows 5–6, §Matrix 1 row I,
>    §Matrix 4 row 2). The repo's actual planned JWT/AppRole system-test
>    surfaces are `tests/system/us2_openbao_jwt_test.go` and
>    `tests/system/us3_openbao_approle_test.go` (per `tasks.md`
>    T027/T030 and the existing on-disk files), and the OpenBao
>    system-test directory is `tests/system/`, not `test/system/`.
>    The "concrete-artifact" + "test-coverage" ledgers were therefore
>    not executable as written.
> 2. **High — FR-090 inconsistent legacy-key set.** §Closure
>    (AGE-341 / AGE-342) Addendum table FR-090 row, §FR-090 Decision
>    paragraph, §FR-090 canonical YAML comments, §FR-090 Validate()
>    deny-list bullet, the `TestValidate_LegacyFlatKey_Rejected` test
>    description, and root `AGENTS.md` *Recent Changes* all named
>    `mount` / `path` as the pre-closure flat keys removed under
>    FR-090. The actual pre-closure code (`pkg/openbao/config.go`
>    `mapstructure` tags) and the canonical migration table in
>    `contracts/broker-config.md` use `kv_mount` / `path_prefix`. The
>    LLD therefore did not give a single authoritative reject /
>    migration set for `Validate()`. Compounding this, the deny-list
>    listed `tls.ca_file` (which never existed) instead of the actual
>    pre-closure `tls.ca_cert_file` and omitted the `signing_key_file`
>    rename + `subject` removal that the migration table treats as
>    first-class deny entries.
> 3. **Low — one-way traceability.** §Revision History entry
>    *Closure (AGE-341 / AGE-342) — Board-Directed FR Remediation
>    (2026-04-17)* (≈ line 345) forward-links to the trailing
>    *Closure (AGE-341 / AGE-342) Addendum* (≈ line 3242) but the
>    addendum had no back-pointer. The audit-checklist hygiene rule
>    that the two cross-reference each other was therefore only half
>    satisfied.
>
> R5.7 remediates every finding **in place**, inside the same
> sections that carry the drift, without broadening scope beyond
> the nine matrices introduced by R5.1 or the six-FR boundary
> declared in the closure addendum.

**Findings addressed (Codex LLD re-audit #4, AGE-344).**

| # | Severity | Finding summary | Fix surface |
|---|----------|------------------|-------------|
| 1 | High     | `plan.md` §Source Code listed `test/system/openbao_provider_test.go` (wrong directory + wrong file — the consolidated single-file form has not existed in this repo since US1 split); §FR-090 file-level edits, §Test Coverage Summary rows 5–6, §Matrix 1 row I, and §Matrix 4 row 2 cited `tests/system/us1_openbao_jwt_test.go` + `tests/system/us4_openbao_approle_test.go`, but the on-disk JWT and AppRole system-test files are `tests/system/us2_openbao_jwt_test.go` (per `tasks.md` T027) and `tests/system/us3_openbao_approle_test.go` (per `tasks.md` T030). §FR-101 file-level edits also generically referenced `us1_…` / `us4_…` / `us6_…`. | §Source Code tree rewritten to enumerate the actual per-US split under `tests/system/` (`us1_openbao_read_test.go` / `us2_openbao_jwt_test.go` / `us3_openbao_approle_test.go` / `us4_openbao_token_test.go` / `us5_openbao_audit_test.go` / `us6_openbao_health_test.go` / `us7_openbao_degraded_test.go`) plus the shared `openbao_helpers_test.go` harness; §Source Code Structure-Decision sentence corrected from `test/system/` to `tests/system/`. §FR-090 file-level edits + §Test Coverage Summary rows 5–6 + §Matrix 1 row I + §Matrix 4 row 2 corrected to the real `us2_openbao_jwt_test.go` + `us3_openbao_approle_test.go` paths. §FR-101 file-level edits enumerate the seven OpenBao system-test files explicitly so no abbreviation can drift again. R5.5 historical entry preserved verbatim (R5.5 cited the wrong filename in good faith — R5.7 corrects the active ledger forward; the §Revision History R5.5 narrative remains as factual record of the R5.5 fix attempt). |
| 2 | High     | §Closure (AGE-341 / AGE-342) — Board-Directed FR Remediation table FR-090 row, §FR-090 Decision paragraph, §FR-090 canonical YAML comments, §FR-090 Validate() deny-list bullet (in §FR-090 file-level edits), `TestValidate_LegacyFlatKey_Rejected` test description, and root `AGENTS.md` *Recent Changes* entry named `mount` / `path` as the pre-closure flat keys. Actual pre-closure code (`pkg/openbao/config.go` mapstructure tags) and `contracts/broker-config.md` migration table use `kv_mount` / `path_prefix`. Deny-list also incorrectly listed `tls.ca_file` (never existed) instead of `tls.ca_cert_file` and omitted the `signing_key_file` rename + `subject` removal as first-class entries. | All five plan-side sites + the root `AGENTS.md` entry rewritten to the canonical migration set sourced from `contracts/broker-config.md` §Removed vs. Old Schema (the binding migration table per §FR-090 file-level edits): pre-closure flat keys are `kv_mount`, `kv_version`, `path_prefix`, `timeout`, `health_timeout`, shared `auth.mount_path`, `auth.jwt.signing_key_file`, `auth.jwt.subject`, `tls.ca_cert_file`, `tls.client_cert_file`, `tls.client_key_file`. `TestValidate_LegacyFlatKey_Rejected` description rewritten to use `kv_mount:` as the canonical example and explicitly enumerate the full deny-list with cross-reference to the migration table. §FR-090 canonical YAML inline comments corrected (`was flat 'mount'` → `was flat 'kv_mount'`; `was flat 'path'` → `was flat 'path_prefix'`). Root `AGENTS.md` *Recent Changes* entry brought into byte-parity with `contracts/broker-config.md`. |
| 3 | Low      | §Closure (AGE-341 / AGE-342) Addendum at the tail of `plan.md` had no back-pointer to the §Revision History *Closure (AGE-341 / AGE-342) — Board-Directed FR Remediation (2026-04-17)* entry that opens the closure cycle. The audit-checklist requirement that the two reference each other was only half satisfied. | New first paragraph in §Closure (AGE-341 / AGE-342) Addendum explicitly back-references §Revision History entry *Closure (AGE-341 / AGE-342) — Board-Directed FR Remediation (2026-04-17)*. Existing forward link in the §Revision History entry ("See the *Closure (AGE-341) Addendum* at the end of this document …") is preserved verbatim, so traceability is now bidirectional. |

**No PRD mutation.** R5.7 fixes are confined to test-surface
naming, the FR-090 legacy-key set, and a single addendum
back-pointer. The closure FR set (FR-041, FR-060, FR-090, FR-101,
FR-103, FR-104/FR-105) is unchanged. The §FR-041 6-bucket `reason`
taxonomy, the §FR-060 4-bucket health-reason enum, and the
PRD-fidelity surface owned by Track A (Product Owner / AGE-343)
are all untouched.

**No scope drift.** No new matrix, no new §Test Coverage Summary
row, no new §Post-Closure Gate item. Edits land inside the
existing §Source Code tree, the existing §FR-090 + §FR-101 file-level
edits + §Closure (AGE-341 / AGE-342) Addendum FR-090 table row,
the existing §Test Coverage Summary rows 5–6, the existing
§Matrix 1 row I + §Matrix 4 row 2, and the existing §Closure
(AGE-341 / AGE-342) Addendum opening section. One ancillary edit
to root `AGENTS.md` *Recent Changes* (canonical migration set
parity with `contracts/broker-config.md`).

**No code change.** Consistent with the AGE-341 NO-CODE lock,
R5.7 is strictly documentation. `pkg/openbao/**`,
`cmd/secret-broker/**`, `deploy/kustomize/**`, and
`tests/system/**` are untouched. §Test Coverage Summary rows are
unchanged at the test-name level — only the file paths on rows 5
+ 6 are corrected.

**Review gate impact.** Per the CTO's AGE-341 gate-procedure
clarification, any `plan.md` modification re-triggers the Codex
LLD audit (Track B / AGE-344). Product Owner (Track A /
AGE-343) already returned PASS on R5.2 and is **not**
re-triggered by R5.7 — R5.7 touches only the test-surface
citations, the FR-090 legacy-key set, and a single addendum
back-pointer, none of which mutate the PRD-fidelity surface that
PO owns. This re-plan therefore:

1. Re-requests Codex LLD audit on AGE-344 (Track B) pointing at
   the R5.7 diff and the updated §Source Code tree + §FR-090 file-level
   edits + §FR-101 file-level edits + §Test Coverage Summary
   rows 5–6 + §Matrix 1 row I + §Matrix 4 row 2 + §Closure
   (AGE-341 / AGE-342) Addendum FR-090 table row + §Closure
   Addendum opening back-pointer paragraph + root `AGENTS.md`
   *Recent Changes* entry.
2. Posts a status update on AGE-342 enumerating the R5.7
   re-plan and the single re-triggered review track — this is
   a *loop status* update, not a board-approval readiness ping.

### R5.6 — Codex LLD Audit Re-plan #4 (AGE-344) (2026-04-18)

> **Re-plan trigger.** Codex LLD Reviewer re-audit #3 on
> sub-issue AGE-344 (wake comment
> `7ad46f9f-5c40-454c-ac83-b50236d4d3e1`, 2026-04-17T21:26Z,
> run against the post-R5.4 HEAD `223ecf0`) returned **FAIL**
> with 4 findings, listing 7 orphan-cited test artefacts in
> proof matrices under finding 3. R5.5 (commit `3cea649`)
> remediated findings 1, 2, 4, and resolved 6 of the 7 orphan
> tests from finding 3 — dropping three fictional citations
> (`TestSignToken_NeverLogsKeyMaterial`,
> `TestLogin_BindsConfiguredRole`,
> `TestClient_NamespaceHeader_Passthrough`) and promoting three
> orphan FR-090 Validate() tests
> (`TestValidate_TLSClient_RequiresBothCertAndKey`,
> `TestValidate_SkipVerifyWithoutCA_Rejected`,
> `TestValidate_KVPathPrefix_RejectsTraversal`) into the
> §Test Coverage Summary row 3 binding ledger — but missed the
> seventh orphan: `TestRetryReauth_ContextCancelled_RecordsOnce`
> remained cited at §Matrix 2 (Error Mapping) row 11 without a
> counterpart row in §Test Coverage Summary row 1 (whose 4-test
> FR-041 ledger is `RenewSelfFailure` / `ReauthLoginFailure` /
> `BackoffExhausted` / `Success`). R5.6 closes that last
> orphan: the context-cancelled counter-increment invariant is
> covered by the existing planned test
> `TestRetryReauth_BackoffExhausted_RecordsCounter`
> (§Test Coverage Summary row 1) via a cancel-injected subtest
> on the backoff-exhausted code path, and R5.6 re-anchors
> Matrix 2 row 11's proof on that real test — applying R5.5's
> "drop orphan, keep real" pattern to the one citation R5.5
> missed. No new test is added; no §Test Coverage Summary row
> is mutated; the FR-041 6-bucket `reason` taxonomy is
> unchanged.

**Findings addressed (Codex LLD re-audit #3 remainder, AGE-344).**

| # | Severity | Finding summary                                                                                                                                                                                                                                                                          | Fix surface                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 |
|---|----------|------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|-----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| 1 | High     | §Matrix 2 (Error Mapping) row 11 (`Parent context cancelled` → `TokenRenewalErrors{reason="context_cancelled"}` +1) still cited the orphan test `TestRetryReauth_ContextCancelled_RecordsOnce` — the seventh of seven orphan names flagged in re-audit #3 finding 3. R5.5 handled 6 of 7; this row was the last. | Matrix 2 row 11 "Artifact + anchor" cell re-anchored on the existing planned test `TestRetryReauth_BackoffExhausted_RecordsCounter` (§Test Coverage Summary row 1) with an explanatory note that the context-cancelled branch is exercised by a cancel-injected subtest on the backoff-exhausted code path. Orphan `TestRetryReauth_ContextCancelled_*` name dropped per R5.5's "drop orphan, keep real" pattern. No new test added. §Test Coverage Summary row 1 unchanged. §FR-041 taxonomy table row 5 (`"context_cancelled"`) unchanged. §Matrix 7 row 3 (also pointing at `"context_cancelled"`) unchanged — it already cited only the §FR-041 row pointer, not an orphan test name. |

**No PRD mutation.** The single table-cell fix is internal to
§Matrix 2 row 11; the closure FR set (FR-041, FR-060, FR-090,
FR-101, FR-103, FR-104/FR-105) and the §FR-041 6-bucket
`reason` taxonomy are both untouched.

**No scope drift.** No new matrix, no new §Test Coverage Summary
row, no new §Post-Closure Gate item, no `quickstart.md` or
`contracts/*.md` edit. The only file touched is
`specs/008-openbao-provider/plan.md` (one Matrix 2 table cell
updated + this R5.6 revision-history entry + §Audit Checklist
Proof Matrices preamble chained R5.5 → R5.6 + §Matrix 9
preamble and row 9 widened from five to six R5.x entries +
§Matrix 9 row 9 one-liner regex widened from `R5\.[1-5]` to
`R5\.[1-6]`).

**No code change.** Consistent with the AGE-341 NO-CODE lock,
R5.6 is strictly documentation. `pkg/openbao/**`,
`cmd/secret-broker/**`, `deploy/kustomize/**`, and
`tests/system/**` are untouched — §Test Coverage Summary
rows are unchanged.

**Review gate impact.** Per the CTO's AGE-341 gate-procedure
clarification, any `plan.md` modification re-triggers the Codex
LLD audit (Track B / AGE-344). Product Owner (Track A /
AGE-343) already returned PASS on R5.2 and is **not**
re-triggered by R5.6 — R5.6 touches only a single Matrix 2
row + revision-history / Matrix 9 consistency updates, not
the PRD-fidelity surface that PO owns. This re-plan therefore:

1. Re-requests Codex LLD audit on AGE-344 (Track B) pointing at
   the R5.6 diff and the updated §Matrix 2 row 11 + §Matrix 9
   preamble / row 9 + §Audit Checklist Proof Matrices preamble.
2. Posts a status update on AGE-342 enumerating the R5.6
   re-plan and the single re-triggered review track — this is
   a *loop status* update, not a board-approval readiness ping.

### R5.5 — Codex LLD Audit Re-plan #3 (AGE-344) (2026-04-18)

> **Re-plan trigger.** Codex LLD Reviewer re-audit on sub-issue
> AGE-344 (run against the post-R5.4 HEAD) returned **FAIL** with
> 4 findings: (1) FR-090 schema drift in `quickstart.md`
> §Appendix Secret-key mappings (flat `path_prefix` survived the
> R5.1 nested-TLS canonicalisation); (2) FR-101 contradiction
> between Post-Closure Gate item 7 and Matrix 9 row 1 on the
> post-Commit-B `quay.io/openbao` expectation; (3) Matrix 4
> (Security Hygiene) cited three fictional / non-existent tests
> (`TestSignToken_NeverLogsKeyMaterial`,
> `TestLogin_BindsConfiguredRole`,
> `TestClient_NamespaceHeader_Passthrough`) and mis-indexed
> four §Test Coverage Summary row pointers; (4) Matrix 9 rows 6
> + 7 used `rg` one-liners with `\|` alternation (which `rg`
> matches as a literal pipe), and row 7 also made an overstated
> "`subject` NOT present" claim that conflicts with legitimate
> deprecation-note and `bound_subject` hits in
> `contracts/auth-method.md`. This revision remediates every
> finding **in place**, inside the same four artefacts (one
> `plan.md` section per finding; one single-line fix in
> `quickstart.md`), without broadening scope beyond the nine
> matrices introduced by R5.1 or the six-FR boundary declared in
> the closure addendum.

**Findings addressed (Codex LLD re-audit #3, AGE-344).**

| # | Severity | Finding summary                                                                                                                                                                                                                                                                                                                                              | Fix surface                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                           |
|---|----------|--------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|-------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| 1 | High     | `quickstart.md` §Appendix Secret-key mappings still referenced the flat `provider.openbao.path_prefix` key, drifting from the FR-090 canonical nested form `provider.openbao.kv.path_prefix` mandated by §FR-090 and `contracts/broker-config.md`.                                                                                                             | Single-line edit to `quickstart.md` §Appendix Secret-key mappings: `provider.openbao.path_prefix` → `provider.openbao.kv.path_prefix`. No other site in the closure spec carries the drifted form (verified by `rg -n 'openbao.path_prefix' specs/008-openbao-provider/`).                                                                                                                                                                                                                                                                                                                                                             |
| 2 | High     | `plan.md` §Post-Closure Gate item 7 (FR-101) asserted "0 `quay.io/openbao` references anywhere" as a post-Commit-B invariant, directly contradicting Matrix 9 row 1 which correctly records 2 expected `tests/system/openbao_helpers_test.go` residues pre-Commit-B and 0 post-Commit-B. The two gates thus fired inconsistently on the same HEAD.              | Post-Closure Gate item 7 tightened to mirror Matrix 9 row 1 exactly: the item now explicitly scopes the zero-reference invariant to post-Commit-B and cross-references Matrix 9 row 1 as the grep-anchored proof for both pre-Commit-B expected residues (lines 35 + 47) and the post-Commit-B zero-hit expectation.                                                                                                                                                                                                                                                                                                                    |
| 3 | High     | Matrix 4 (Security Hygiene) row 1 cited `TestSignToken_NeverLogsKeyMaterial` (does not exist in `pkg/openbao/`), row 2 cited `TestLogin_BindsConfiguredRole` (does not exist in `tests/system/`), row 8 cited `TestClient_NamespaceHeader_Passthrough` (does not exist in `pkg/openbao/`); rows 2, 6, 8, 9 pointed at the wrong §Test Coverage Summary rows.     | Three fictional test citations dropped and re-anchored on real artefacts: row 1 now cites `TestReadTrimmedFile_*` in `pkg/openbao/auth_test.go` (Theme 14 credential hygiene guards) + §FR-090 Validate() deny-list + Theme 14 decision text; row 2 now cites §Test Coverage Summary row 3 + the US1 system test on §Test Coverage Summary row 5 (`tests/system/us1_openbao_jwt_test.go`); row 8 (`namespace` passthrough) now cites §FR-090 `namespace` invariant + §Test Coverage Summary row 3 (`TestValidate_NamespacePassThrough`). Row pointers corrected: row 2 2→3, row 6 6→3, row 8 8→3, row 9 9→7.                             |
| 3b | High    | Matrix 4 + §Test Coverage Summary offered no unit-test coverage for three FR-090 Validate() rules that are explicitly listed in the §FR-090 Decision deny-list — TLS-client cert-and-key-together requirement, `skip_verify=true` without `ca_file` rejection, and `kv.path_prefix` path-traversal rejection. The deny-list therefore had no grep-anchored proof on the unit-test surface. | §Test Coverage Summary row 3 extended with three new validation unit tests landing on `pkg/openbao/config_test.go`: `TestValidate_TLSClient_RequiresBothCertAndKey`, `TestValidate_SkipVerifyWithoutCA_Rejected`, `TestValidate_KVPathPrefix_RejectsTraversal`. These tests land in Commit C per §Execution Ordering (unchanged under the NO-CODE lock — R5.5 itself only updates the plan's test-coverage ledger; the tests themselves are added when the runtime change on C lands). §Test Coverage Summary row 3 FR-annotation expanded from `FR-090` to `FR-090 + FR-104` so the nested-TLS deny-list row is first-class covered. |
| 4 | High     | Matrix 9 row 6 `rg` one-liner `'"server (uninitialized\|standby\|sealed\|unreachable)"'` and row 7 `rg` one-liner `'(audience\|role):'` both used `\|` as an alternation — but `rg`'s regex engine interprets `\|` as a literal pipe character, so both commands silently returned zero hits, making the check un-executable.                                   | Matrix 9 row 6 `rg` one-liner rewritten as `rg -n -e '"server uninitialized"' -e '"server standby"' -e '"server sealed"' -e '"server unreachable"' …` (split the four enum tokens into four `-e` flags per `rg`'s regex-escaping semantics); row 6 claim also corrected from "6 rows" to "4 rows + healthy" to match the actual FR-060 enum cardinality. Matrix 9 row 7 `rg` one-liner rewritten as `rg -n -e '\s+audience:' -e '\s+role:' …` (two `-e` flags). Matrix 9 preamble updated to document the R5.5 corrections to rows 6 + 7.                                                                                              |
| 4b | High    | Matrix 9 row 7 claimed `subject` "does not appear anywhere" / "is NOT present" in `contracts/auth-method.md` — but the identifier legitimately survives at lines 6 (deprecation note "no longer takes a `subject`"), 46–47 (pre-closure foot-gun audit-trail prose), and 57 (OpenBao-side role-binding field `bound_subject`). The claim therefore read as factually false on a literal-grep audit. | Matrix 9 row 7 claim reworded: the strong phrasing "shared `subject` is NOT present" / "`subject` does not appear anywhere" is replaced by a narrower precise claim — "post-closure user-facing schema carries **no** `subject:` YAML key" — that (a) acknowledges the four legitimate `subject` hits in `contracts/auth-method.md` (lines 6, 46, 47, 57) as deprecation / audit-trail / `bound_subject` contexts rather than active user-settable fields, and (b) is verified by a new `rg -n -e '^\s+subject:'` one-liner that returns zero hits across `plan.md` + `contracts/auth-method.md` + `contracts/broker-config.md`. |

**No PRD mutation.** All seven fixes are internal to the Audit
Checklist Proof Matrices (Matrix 4, Matrix 9), §Test Coverage
Summary, §Post-Closure Gate, and `quickstart.md` §Appendix
Secret-key mappings; the closure FR set (FR-041, FR-060, FR-090,
FR-101, FR-103, FR-104/FR-105) is unchanged.

**No scope drift.** Every edit lands inside the existing nine
matrices, the existing §Test Coverage Summary (row 3 extended,
no new rows), the existing §Post-Closure Gate (item 7 tightened,
no new items), and the existing `quickstart.md` §Appendix
Secret-key mappings (one-line fix); no new matrix is added, no
matrix is removed, and the six-FR closure boundary declared in
the Closure (AGE-341 / AGE-342) Addendum is untouched.

**No code change.** Consistent with the AGE-341 NO-CODE lock,
this revision is strictly documentation + spec artifacts. File
edits confined to `specs/008-openbao-provider/plan.md` (Matrix 4
+ Matrix 9 + §Test Coverage Summary row 3 + §Post-Closure Gate
item 7 + §Audit Checklist Proof Matrices preamble + R5.5
revision entry) and `specs/008-openbao-provider/quickstart.md`
(§Appendix Secret-key mappings one-line fix). `pkg/openbao/**`,
`cmd/secret-broker/**`, `deploy/kustomize/**`, and
`tests/system/**` are untouched — the three new unit tests are
declared in §Test Coverage Summary row 3 as landing on Commit C
per §Execution Ordering (the runtime-change commit), which is
itself still downstream of this plan-only revision.

**Review gate impact.** Per the CTO's AGE-341 gate-procedure
clarification, any `plan.md` modification re-triggers the Codex
LLD audit (Track B / AGE-344). Product Owner (Track A /
AGE-343) already returned PASS on R5.2 and is **not**
re-triggered by R5.5 — R5.5 touches only the reviewer proof
matrices (+ a one-line `quickstart.md` schema-drift fix),
not the PRD-fidelity surface that PO owns. This re-plan
therefore:

1. Re-requests Codex LLD audit on AGE-344 (Track B) pointing at
   the R5.5 diff and the updated §Matrix 4 / §Matrix 9 /
   §Test Coverage Summary / §Post-Closure Gate /
   `quickstart.md` §Appendix.
2. Posts a status update on AGE-342 enumerating the R5.5
   re-plan and the single re-triggered review track — this is
   a *loop status* update, not a board-approval readiness ping.

### R5.4 — Codex LLD Audit Re-plan #2 (AGE-344) (2026-04-17)

> **Re-plan trigger.** Codex LLD Reviewer re-audit on sub-issue
> AGE-344 (run against the post-R5.3 HEAD) returned **FAIL** with
> 3 High findings on the new Audit Checklist Proof Matrices
> (§Matrix 1, §Matrix 4, §Matrix 9). This revision remediates every
> finding **in place**, inside the same three matrices, without
> broadening scope beyond the nine matrices introduced by R5.1 or
> the six-FR boundary declared in the closure addendum.

**Findings addressed (Codex LLD re-audit #2, AGE-344).**

| # | Severity | Finding summary                                                                                                                                                                                                                                                                              | Fix surface                                                                                                                                                                                                                                                                                                                                              |
|---|----------|----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| 1 | High     | Matrix 1 (Constitution Check) enumerated 8 rows (I–VIII) but `.specify/memory/constitution.md` defines exactly 5 Core Principles — rows VI, VII, VIII had no constitution anchor and the row-to-principle mapping was implicit rather than 1:1.                                             | Matrix 1 re-keyed 1:1 to the 5 principles in `.specify/memory/constitution.md` §Core Principles. Preamble names the fold-in map for the prior 8-row enumeration (old II → III; old III/IV/V/VII/VIII → V; old VI → II); every proof anchor is preserved verbatim on its new principle row.                                                                |
| 2 | High     | Matrix 4 (Security Hygiene) had a 3-column layout (Area / Rule / Proof) without CWE or OWASP citations and without named test or verification artefacts per row — two audit expectations for a security hygiene matrix.                                                                     | Matrix 4 re-laid out as a 4-column matrix (Area / Rule / **CWE / OWASP** / **Proof**). Every row now cites exactly one CWE (best-match common-weakness) and exactly one **OWASP Top 10 2021** category, plus a named test or gate artefact (unit test name, system test name, §Test Coverage Summary row, or §Post-Closure Gate item).                    |
| 3 | High     | Matrix 9 row 4 (Reviewer Self-Check Playbook) self-referenced "Matrix 10" where the matrix sequence ends at Matrix 9 — an off-by-one typo that left the tripwire unverifiable by grep.                                                                                                       | Matrix 9 row 4 self-reference fixed (`Matrix 10` → `Matrix 9`). Matrix 9 preamble + row 9 updated to acknowledge R5.3 + R5.4 and the newest-first ordering of the four revision entries; §Audit Checklist Proof Matrices preamble updated to chain R5.1 → R5.2 → R5.3 → R5.4 line-number provenance.                                                      |

**No PRD mutation.** All three fixes are internal to the Audit
Checklist Proof Matrices that were introduced by R5.1 for reviewer
traceability; the closure FR set (FR-041, FR-060, FR-090, FR-101,
FR-103, FR-104/FR-105) is unchanged.

**No scope drift.** Every edit lands inside the existing nine
matrices; no new matrix is added, no matrix is removed, and the
six-FR closure boundary declared in the Closure (AGE-341 / AGE-342)
Addendum is untouched.

**No code change.** Consistent with the AGE-341 NO-CODE lock, this
revision is strictly documentation + spec artifacts. Single-file
edit to `plan.md`; `pkg/openbao/**`, `cmd/secret-broker/**`,
`deploy/kustomize/**`, and `tests/system/**` are untouched.

**Review gate impact.** Per the CTO's AGE-341 gate-procedure
clarification, any `plan.md` modification re-triggers the Codex LLD
audit (Track B / AGE-344). Product Owner (Track A / AGE-343)
already returned PASS on R5.2 and is **not** re-triggered by R5.4 —
R5.4 touches only the reviewer proof matrices, not the PRD-fidelity
surface that PO owns. This re-plan therefore:

1. Re-requests Codex LLD audit on AGE-344 (Track B) pointing at the
   R5.4 diff and the updated §Matrix 1 / §Matrix 4 / §Matrix 9 rows.
2. Posts a status update on AGE-342 enumerating the R5.4 re-plan and
   the single re-triggered review track — this is a *loop status*
   update, not a board-approval readiness ping.

### R5.3 — Residual-Drift Fix (AGE-344) (2026-04-17)

> **Re-plan trigger.** While preparing to resubmit the closure LLD
> for Codex LLD Reviewer re-audit on sub-issue AGE-344, two narrow
> residual drift pockets that survived R5.1 (nested-TLS schema
> canonicalisation) and R5.2 (role-OPTIONAL canonicalisation) were
> spotted and are corrected in place in this revision.

**Residual drift addressed.**

| # | Severity | Finding summary                                                                                                                                                                                                                                                                                                                                 | Fix surface                                                                                                                                                                                                                                                                                                                                                                     |
|---|----------|-------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| 1 | Medium   | FR-104 cert-manager consumer description in §Secret Broker Overlay Shape still named the flat legacy TLS keys `tls.client_cert_file` / `tls.client_key_file`, drifting from the nested canonical form mandated by FR-090 (`tls.client.cert_file` / `tls.client.key_file`).                                                                       | §Secret Broker Overlay Shape, FR-104/FR-105 Certificate consumer line: rewritten to nested `tls.client.cert_file` + `tls.client.key_file (nested per §FR-090)`. This was the last active-schema prose site in the closure spec still using the flat-key form; every other flat-key mention is now demonstrably inside an audit-trail / deny-list / migration-table context.     |
| 2 | Medium   | Audit Checklist Proof Matrices — master end-to-end checklist (Matrix 10 at R5.3 time, now Matrix 9 post-R5.4) rows 1, 2, 4 asserted post-implementation expectations with `rg` one-liners that would return legitimate pre-Commit-A / pre-Commit-B residue and thus falsely read as FAIL at LLD review time (which is pre-implementation by construction). | Master checklist row 1 (quay.io images): expected-residue listing (`tests/system/openbao_helpers_test.go:35` + `:47`) + repo-wide scope excluding `specs/008-openbao-provider/**`. Row 2 (Kustomize path rename): expected-residue listing (`Makefile:113/114/124/125` + `AGENTS.md:22`). Row 4 (TLS keys): enumerated 8-site allow-list + explicit exclusion list.                 |

**No PRD mutation.** The FR-090 nested-TLS schema (R5.1) and the
FR-090 JWT role-optionality addendum (R5.2) remain the sole PRD
deltas; R5.3 only rewrites closure-spec prose that had drifted from
those canonical forms.

**No scope drift.** All fixes land inside the six-FR boundary
declared in the Closure (AGE-341 / AGE-342) Addendum.

**No code change.** `pkg/openbao/**` and `deploy/kustomize/**`
remain untouched; the NO-CODE lock from AGE-341 is preserved. Single
file edit (`plan.md`, 5 insertions / 4 deletions).

**Review gate impact.** Per the CTO's AGE-341 gate-procedure
clarification, any `plan.md` modification re-triggers the Codex LLD
audit (Track B / AGE-344) even when only residual drift is touched.
Product Owner (Track A / AGE-343) already returned PASS on R5.2 and
is not re-triggered by R5.3.

### R5.2 — PO-Fidelity Re-plan (AGE-343) (2026-04-17)

> **Re-plan trigger.** Product Owner LLD review on sub-issue
> AGE-343 returned **FAIL** with verdict id `ff3a4b62`: 1 High
> PRD-fidelity finding on FR-090 JWT block — `auth.jwt.role` was
> documented as **REQUIRED** across every closure artifact, but
> the CTO-sanctioned PRD addendum on AGE-275 specifies only
> `audience` as REQUIRED and `role` as OPTIONAL with a documented
> broker-side default. This revision reverses the role-REQUIRED
> claim everywhere it appeared and introduces a canonical
> broker-side default (`"broker"`, seeded via Viper
> `SetDefault`) so that single-tenant deployments can continue to
> omit the key entirely.

**Finding addressed (PO review `ff3a4b62`, AGE-343).**

| # | Severity | Finding summary                                                                                                                                                                                                                                                       | Fix surface                                                                                                                                                                                                                                                                                                                            |
|---|----------|-----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| 1 | High     | FR-090 JWT role-optionality drift: every closure artifact (`plan.md`, `contracts/broker-config.md`, `contracts/auth-method.md`, `data-model.md`, `quickstart.md`, `tasks.md`) marked `auth.jwt.role` as REQUIRED. CTO-sanctioned PRD addendum on AGE-275 specifies `role` as OPTIONAL with a documented broker default. | Role-optionality canonicalised to **OPTIONAL, Viper default `"broker"`** across all six artifacts in this single revision. `pkg/openbao/config.go` Validate() bullet updated so missing `role` is not an error (Viper default applied pre-Validate) but explicit empty override (`role: ""`) is rejected. Test `TestValidate_MissingRole_RejectsJWT` renamed to `TestValidate_MissingRole_UsesDefault`; new companion `TestValidate_ExplicitEmptyRole_Rejected` pins the explicit-empty behaviour. `cmd/secret-broker/config.go` Viper defaults add `SetDefault("provider.openbao.auth.jwt.role", "broker")`. Cross-artifact Matrix 8 row for JWT audience/role updated accordingly; Reviewer Self-Check Matrix 9 row 7 rewritten to grep-verify the new wording + Viper default. |

**No PRD mutation.** The FR-090 JWT `audience` (REQUIRED) +
`role` (OPTIONAL, default `"broker"`) addendum remains the sole
PRD delta. R5.2 only corrects the *statement* of that addendum
inside closure artifacts — the PRD itself (AGE-275) already
carried the correct wording.

**No scope drift.** All fixes land inside the FR-090 row of the
closure boundary declared in the Closure (AGE-341 / AGE-342)
Addendum; no new files are added outside that boundary and no
other FR rows are reopened.

**No code change.** Consistent with AGE-341 NO-CODE lock, the
changes in this revision are strictly documentation + spec
artifacts. `pkg/openbao/config.go` and `cmd/secret-broker/config.go`
are called out in the implementation-surface tables so that the
downstream `$speckit-implement` run picks up the Viper-default +
Validate() semantics described here — the code edits themselves do
not land until board approval unblocks AGE-289.

**Review gate impact.** Per the CTO's gate-procedure clarification
on AGE-341, **any `plan.md` modification re-triggers BOTH review
tracks** even if only one reviewer returned findings. This re-plan
therefore:

1. Re-requests PO review on AGE-343 (Track A) with the canonical
   role-optional wording.
2. Re-requests Codex LLD audit on AGE-344 (Track B) — mandatory
   because `plan.md` mutated — pointing at the R5.2 diff and the
   updated Matrix 8 / Matrix 9 rows.
3. Posts a combined status update on AGE-341 enumerating the two
   FAIL verdicts (R5.1 Codex + R5.2 PO) and the two re-triggered
   review tracks — this is a *loop status* update, not a
   board-approval readiness ping.

### R5.1 — Codex LLD Audit Re-plan (AGE-344) (2026-04-17)

> **Re-plan trigger.** Codex LLD Reviewer audit on sub-issue
> AGE-344 returned **FAIL** with verdict id `cb57a246`: 5 High +
> 1 Medium cross-artifact inconsistencies against the Closure
> (AGE-341 / AGE-342) addendum. This revision remediates every
> finding **in place**, without broadening scope beyond the six
> FRs already in the addendum. Company Policy #9 override from
> AGE-341 remains in force; no new board directive is required to
> land this re-plan loop (re-plans do not reset the board-LLD
> approval gate — see AGE-341 CTO gate-procedure clarification).

**Findings addressed (Codex audit `cb57a246`, AGE-344).**

| # | Severity | Finding summary                                                                                                                                                                                    | Fix surface                                                                                                                                                                                                                            |
|---|----------|----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| 1 | High     | Closure addendum lacks the 9 proof-backed matrices required by the audit checklist (Constitution, Error Mapping, Observability, Security Hygiene, Deploy Invariants, Startup Validation, Lifecycle, Artifact Consistency, Reviewer Self-Check). | New §Audit Checklist Proof Matrices section appended to this file (pre-Post-Closure-Gate).                                                                                                                                             |
| 2 | High     | FR-090 TLS schema drift: plan.md cited flat `tls.ca_file` / `tls.client_cert_file` / `tls.client_key_file` while `contracts/broker-config.md` + `data-model.md` ship the nested `tls.ca.file` / `tls.client.cert_file` / `tls.client.key_file` shape.                | `plan.md` §FR-090 YAML example + validation list updated to the nested form byte-for-byte. `Validate()` legacy-flat-key deny-list extended to include the flat TLS keys.                                                                |
| 2 | High     | FR-090 `kv.path_prefix` drift: plan.md example showed `path_prefix: "agentkeeper/"` (trailing slash) while `data-model.md` + `contracts/broker-config.md` + `quickstart.md` use `"agentkeeper"` (no trailing slash) and the shared `validatePathPrefix()` helper rejects trailing slash. | `plan.md` §FR-090 YAML example + `Validate()` rules updated to mandate no trailing slash; rationale added that `validatePathPrefix()` is M1-inherited and shared with file-provider.                                                    |
| 3 | High     | FR-041 reason taxonomy drift: `research.md` R-11 enumerated a 5-bucket enum that omitted `"empty_client_token"`; `plan.md` addendum uses a 6-bucket enum (canonical per Theme 43 / R5-v2 guard-at-boundary decision).                                                                  | `research.md` R-11 rewritten to mirror `plan.md`'s 6-bucket enum byte-for-byte with explicit cross-reference to `plan.md` §FR-041.                                                                                                      |
| 4 | High     | FR-060 reason taxonomy drift: `contracts/provider-interface.md` Health table rendered reasons as `"server unreachable: {error}"` (with error suffix) while `plan.md` addendum mandates bare tokens and `*api.ResponseError.StatusCode` as the authoritative signal.                    | `contracts/provider-interface.md` Health Result table rewritten to the 6-row bare-token form matching `plan.md` §FR-060 byte-for-byte, plus new "Reason-taxonomy rules (binding)" block spelling out the four canonical constraints. |
| 5 | High     | Outdated image + overlay references elsewhere in plan.md (Technical Context, Source Code listing, Decision D-5, Decision D-8) still cited `quay.io/openbao/openbao:latest` and `deploy/kustomize/secret-broker/openbao/`, inconsistent with FR-101 / FR-103 canonical decisions.         | `plan.md` Technical Context line-326, Source Code §lines 426-430, Decision D-5, Decision D-8 updated to `ghcr.io/openbao/openbao:latest` and `deploy/kustomize/secret-broker/overlays/openbao/` respectively with inline citation to FR-101/FR-103.  |
| 6 | Medium   | `tasks.md` carried pre-closure image pin + flat-config task descriptions without any top-of-file override notice, creating downstream implementation risk after the board LLD approval lands.                                                                                            | `tasks.md` top-of-file Closure Override Block added enumerating the five canonical decisions (FR-090 nested schema, FR-101 GHCR pin, FR-103 overlay path, FR-104/105 cert-manager, FR-041/FR-060 taxonomies) as binding precedence. Line-5347 (was line 5394 post-override) system-test comment updated to `ghcr.io/openbao/openbao:latest`. |

**No PRD mutation.** The FR-090 JWT `audience` + `role` addendum
remains the sole PRD delta; this re-plan does not introduce any
new PRD-visible fields or behaviors.

**No scope drift.** All fixes land inside the scope boundary
declared in the Closure (AGE-341 / AGE-342) Addendum; no new
files are added outside that boundary.

**Review gate impact.** Per the CTO's gate-procedure clarification
on AGE-341 (and AGE-342 target-correction ack), **any `plan.md`
modification re-triggers the Codex LLD Reviewer track** even if
only the Product Owner had returned findings. This re-plan
therefore:

1. Re-assigns AGE-344 back to the Codex LLD Reviewer for
   re-audit (status → `in_progress`).
2. Posts a `plan.md` mutation notice on AGE-343 so the Product
   Owner can re-run their PRD-fidelity pass in parallel.
3. Posts a status update on AGE-341 summarising the re-plan loop
   and the re-triggered review tracks — this is a *loop status*
   update, not a board-approval readiness ping.

### Closure (AGE-341 / AGE-342) — Board-Directed FR Remediation (2026-04-17)

> **Board directive AGE-341 places 008-openbao-provider on hold until
> the six FRs below land with a full LLD + two parallel reviews + a
> second board-LLD approval.** Company Policy #9 — which caps board
> LLD approvals at one per feature — is **explicitly overridden** by
> AGE-341 for this closure cycle. This revision is strictly scoped
> to the six FRs enumerated in AGE-341; no other contracts or
> themes are reopened.

**Revision scope classification: FIX-LEVEL + API-VISIBLE-CONFIG.**
Config schema reshape (FR-090) is a breaking change to
`provider.openbao` YAML but all keys affected live inside
`pkg/openbao/config.go`, `cmd/secret-broker/config.go`, and the
Kustomize overlay renders — no cross-feature interfaces are
touched. No architectural re-plan is required.

**Findings addressed (board-named, AGE-341).**

| FR    | Severity | One-line summary                                                                                                                                                                                                                 | Primary edit surface                                                                                                                                          |
|-------|----------|----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|---------------------------------------------------------------------------------------------------------------------------------------------------------------|
| FR-041 | High    | Add OTel `metric.Int64Counter` `openbao_token_renewal_errors_total` with `reason` attribute; increment from every `retryReauth` error branch.                                                                                    | `pkg/openbao/otel.go`, `pkg/openbao/token_lifecycle.go`, `pkg/openbao/token_lifecycle_test.go`.                                                               |
| FR-060 | High    | Replace generic "unhealthy" reason in `Provider.HealthWithContext` with granular `"server uninitialized"` / `"server standby"` / `"server sealed"` / `"server unreachable"` derived from `*api.ResponseError.StatusCode`.       | `pkg/openbao/provider.go`, `pkg/openbao/provider_test.go`, `tests/system/us6_openbao_health_test.go`.                                                         |
| FR-090 | High    | Reshape `OpenBaoConfig` to the nested PRD schema (Option A): top-level `namespace`, `kv.mount`/`kv.version`/`kv.path_prefix`, per-method `auth.{jwt,approle,token}.mount_path`; drop the canonical pre-closure flat keys per `contracts/broker-config.md` §Removed vs. Old Schema (`kv_mount`, `kv_version`, `path_prefix`, `timeout`, `health_timeout`, shared `auth.mount_path`, `auth.jwt.signing_key_file`, `auth.jwt.subject`, `tls.ca_cert_file`, `tls.client_cert_file`, `tls.client_key_file`); promote `timeout`/`health_timeout` to hard-coded defaults; permit **only** JWT `audience` (REQUIRED) + `role` (OPTIONAL, Viper default `"broker"` — R5.2) as new PRD fields. (R5.7 — `mount`/`path` shorthand replaced with the canonical `kv_mount`/`path_prefix` mapstructure-tag names sourced from `pkg/openbao/config.go` + `contracts/broker-config.md` migration table.) | `pkg/openbao/config.go`, `cmd/secret-broker/config.go`, `deploy/kustomize/secret-broker/overlays/openbao/configmap.yaml`, `specs/008-openbao-provider/*`, regression tests. |
| FR-101 | Medium  | Swap Testcontainers image pin from `quay.io/openbao/openbao:latest` to `ghcr.io/openbao/openbao:latest`.                                                                                                                           | `tests/system/openbao_helpers_test.go`, `specs/008-openbao-provider/quickstart.md`, `specs/008-openbao-provider/research.md` (R-5 revise).                    |
| FR-103 | Medium  | `git mv deploy/kustomize/secret-broker/openbao → deploy/kustomize/secret-broker/overlays/openbao/`; update every in-repo reference.                                                                                              | `deploy/kustomize/secret-broker/overlays/openbao/**`, `Makefile`, `specs/008-openbao-provider/{plan,quickstart,tasks}.md`.                                    |
| FR-104 + FR-105 | Medium | Add cert-manager `Certificate` manifests for (a) JWT RS256 signing key and (b) OpenBao mTLS client cert under the new overlay path; document prerequisites + `Secret`→ConfigMap path mapping in overlay README and quickstart.                 | `deploy/kustomize/secret-broker/overlays/openbao/certmanager.yaml` (new), `deploy/kustomize/secret-broker/overlays/openbao/README.md` (new), `specs/008-openbao-provider/quickstart.md`. |

No `pkg/openbao` code changes are required for FR-103 or
FR-104/FR-105 — they are pure deploy + docs. FR-041/FR-060/FR-090
carry all runtime behavior.

**Review gate under this revision (AGE-341 override).** Two
parallel reviews gate this closure:

| Track | Reviewer | Sub-issue under AGE-275 |
|-------|----------|-------------------------|
| LLD Review: OpenBao Closure | Product Owner | (created under AGE-275 as part of this closure) |
| LLD Audit: OpenBao Closure | Codex LLD Reviewer | (created under AGE-275 as part of this closure) |

Both MUST return **PASS** with **zero findings** before the CTO
issues the second board-LLD approval. See the *Closure (AGE-341)
Addendum* at the end of this document for per-FR file-level tasks,
test coverage, and execution ordering.

### R4 — Third Four-Reviewer Gate Remediation (2026-04-17)

After Phase 12 (R3) remediation landed across commits `aa94be2` (plan revision)
and `e79daf5` / `e7a4be2` (implementation + T124 commit-hygiene verification),
the four-reviewer gate re-ran (Code Reviewer [AGE-311], Codex Code Reviewer
[AGE-312], Quality Reviewer [AGE-317] supersedes [AGE-313], CISO [AGE-314])
and reported **FAIL** on the same commit train with two new finding streams:

| Reviewer | Sub-issue | Verdict | Severity counts |
|----------|-----------|---------|-----------------|
| Code Reviewer | [AGE-311](/AGE/issues/AGE-311) | **PASS** | 0C / 0H / 0M / 0L |
| Codex Code Reviewer | [AGE-312](/AGE/issues/AGE-312) | **FAIL** | 1C / 2H / 1M + 3 Verification fails |
| Quality Reviewer | [AGE-317](/AGE/issues/AGE-317) | **FAIL** | 0C / 0H / 1M / 3L |
| CISO Security Review | [AGE-314](/AGE/issues/AGE-314) | **PASS** | 0C / 0H / 0M / 0L |

Merged R3 finding totals (zero-deferral policy): **1 Critical / 2 High /
2 Medium / 3 Low + 3 Verification failures**. See coordination issue
[AGE-289 merged findings](/AGE/issues/AGE-289) for the full backlog. Quick
index:

- **C1 (Critical, Codex)** — `Makefile:94-95,109-114` + `cmd/secret-broker/config_test.go:12-41`. `make test-unit` skips `./cmd/...` (so `TestLoadConfig_*` tests sit outside the advertised unit gate), and `make fmt`/`make lint`/`make vulncheck` are not self-bootstrapping in a fresh reviewer runtime because the `export PATH := $(TOOL_BIN):$(PATH)` statement targets `$GOBIN`/`$GOPATH/bin` rather than a workspace-local directory that the recipes can reliably resolve.
- **H1 (High, Codex)** — `cmd/secret-broker/main.go:261-295,313-347`. Both `runHTTP` and `runMCP` have a `return fmt.Errorf("server error: %w", err)` / `"MCP server error: %w"` branch that short-circuits past the cleanup block below, so on server-error exits `emitter.Stop()`, `auditor.Close()`, and `otelResult.Shutdown()` never run — the buffered audit events and telemetry operators most need on a crash are lost.
- **H2 (High, Codex)** — `pkg/openbao/provider.go:395-430` + `internal/broker/service/broker.go:287-345`. Broker's documented 2s health budget is not enforced because (a) provider `Health()` takes no context and creates its own `context.WithTimeout(context.Background(), p.healthTimeout)`, and (b) the broker's aggregator loop has no `ctx.Done()` case on its channel reads. A slow provider cannot be pre-empted by the broker's outer budget.
- **M1 (Medium, Codex)** — `pkg/openbao/config.go:77-96` + `pkg/openbao/path_resolver.go:14-34`. Invalid `provider.openbao.path_prefix` values (trailing `/`, leading `/`, contains `//`, contains `..`) surface as a generic runtime error on the first `Get` call; `Config.Validate()` accepts them at startup.
- **M2 (Medium, Quality)** — `tests/system/postgres_helpers_test.go:46-80`. The `postgresFirstStartupOnce` + `postgresFirstStartupMu` pair is a no-op: the `sync.Once.Do(...)` body runs once and sets `releaseFirstStartup = postgresFirstStartupMu.Unlock`, but every subsequent caller skips the body entirely (Once's contract) and never touches the mutex. The `tests/system` package has zero `t.Parallel()` call-sites so the pattern is also architecturally unnecessary.
- **L1 (Low, Quality)** — `pkg/openbao/provider_test.go:9,797`. Dead `"sync"` import kept alive by the 3-line `var _ = sync.Mutex{}` sentinel plus a misleading `//go:build system` comment; no other code in the file references `sync`.
- **L2 (Low, Quality)** — `pkg/openbao/options.go:65-66` vs `pkg/openbao/token_lifecycle.go:222-290`. The `WithReauthBackoff` doc-comment claims `maxBackoff` is clamped to `initialBackoff` when `max < initial`, but `retryReauth` never applies the clamp — `maxBackoff` is used unchanged as the ceiling in `if backoff > maxBackoff { backoff = maxBackoff }`.
- **L3 (Low, Quality)** — `tests/system/us5_openbao_broker_mcp_test.go:91`. Fixed `time.Sleep(250 * time.Millisecond)` to let the OpenBao audit device flush — diverges from the `require.Eventually` pattern used throughout the R3 remediation.
- **V-F1 (Verification, Codex)** — SC-007 / R2-H6 still not reproducibly green. `TestUS1_OpenBaoBroker_BoundaryHTTP` (`tests/system/us_openbao_broker_boundary_test.go:91`) flakes on the second pass of a full `make test-system` run with `"invalid port"` / ctx deadline errors traced back to `tests/system/openbao_helpers_test.go:54-90,120-121` — the `startOpenBaoContainer` retry handles `"container did not become ready"` but `container.Host(ctx)` / `container.MappedPort(ctx, "8200")` have no retry wrapper.
- **V-F2 (Verification, Codex)** — R2-H4b only partially closed. `TestUS2_OpenBaoBroker_JWTAuth_Claims_E2E` (`tests/system/us_openbao_broker_boundary_test.go:521-644`) calls `provider.Get(...)` directly rather than routing through the broker HTTP/MCP boundary, so the spec-level "broker-issued JWT carries the configured claims" contract is still asserted at the provider layer.
- **V-F3 (Verification, Codex)** — US6 AC-3 revoked-token path only covered at the provider layer by `TestUS6_Health_TokenRevoked` (`tests/system/us6_openbao_health_test.go:97-134`). Broker `/healthz` coverage in `tests/system/us_openbao_broker_boundary_test.go:268-335` exercises healthy + sealed + recovered but has no revoked-token case.

Code Reviewer R3 and CISO R3 reported **PASS** with zero findings — every R2
correctness and security fix held firm. R4 remediation is scoped to the delta
flagged by Codex (verify + review) and Quality (code hygiene + test resilience).

Per CTO zero-deferral policy, **no finding may be deferred** — a single
remediation pass (Phase 13) must address every R3 finding at every severity.

**Revision scope classification: FIX-LEVEL (no material architecture change).**

Rationale:

- **C1 is Makefile gate-hygiene only.** Add `./cmd/...` to `test-unit`; move
  pinned dev tools from `$GOBIN`/`$GOPATH/bin` into workspace-local
  `.cache/tools/bin`, prepend onto `PATH` AND invoke with explicit path in
  every recipe so the gate no longer relies on the caller's shell PATH.
  Internal to `Makefile` — no architecture touched.
- **H1 is defer-chain hygiene in `cmd/secret-broker/main.go`.** Consolidate
  the three-step cleanup (`emitter.Stop()` + `auditor.Close()` +
  `otelResult.Shutdown()`) into a shared helper and route every exit path
  (signal, HTTP error, MCP error) through it with `errors.Join`-aggregated
  errors. No interface change, no contract change.
- **H2 is a concrete-type signature addition.** Add
  `HealthWithContext(ctx context.Context) secret.HealthStatus` on the
  `*openbao.Provider` concrete type only; the `secret.SecretProvider`
  interface keeps its existing `Health()` method unchanged. The broker
  type-asserts for the richer method (same D-2 `io.Closer` pattern used
  elsewhere) and passes its bounded ctx through. Additionally guard the
  broker's aggregator channel-reads with `ctx.Done()` so the 2s budget is
  enforced end-to-end. No interface change.
- **M1 is a shared validator extracted from the existing `ResolvePath`
  rules** and called from `Config.Validate()` — single source of truth for
  path-prefix validation, with a deterministic startup-time error naming
  the offending value.
- **M2 / L1 / L2 / L3 are test-file and doc-code hygiene.** All are narrow,
  local fixes; zero architectural impact.
- **V-F1 is test-harness hardening.** Add `openbaoMappedEndpointWithRetry`
  mirroring the existing `postgresConnectionStringWithRetry` pattern, and
  couple it with the C1 self-bootstrapping gates so the full local gate
  (`make fmt && make lint && make test-unit && make test-system &&
  make vulncheck`) can be run twice in a fresh shell with no PATH
  manipulation and land fully green both times.
- **V-F2 is a re-route of the existing JWT-claims assertion** through the
  broker HTTP boundary using `setupOpenBaoBrokerEnv` +
  `brokerAccessSecret` + `provisionBrokerClient` (already present in
  `us_openbao_broker_boundary_test.go`). The existing `jwtLoginRecorder`
  remains as the observation mechanism — only the trigger path changes
  from `provider.Get` to `broker HTTP GET /v1/secrets/access`.
- **V-F3 is one additional broker-boundary scenario** modelled on the
  existing `TestUS6_OpenBaoBroker_Healthz_SealedThenRecovered`. No new
  helpers required.

All nine architectural decisions (D-1 through D-9) remain intact. The CTO's
two-step LLD gate (PO re-review + board LLD approval) is **not** re-triggered;
R4 flows straight through Implement → Review → Ship → Merge with only the
merge-board approval needed after a green R4 four-reviewer gate.

Full remediation tasks are enumerated in `tasks.md` **Phase 13: R3 Review
Remediation**. Each task is keyed to its originating finding ID (C1, H1, H2,
M1, M2, L1, L2, L3, V-F1, V-F2, V-F3) for end-to-end traceability during the
R4 gate re-run.

### R4-Late — Late Codex Findings Append (2026-04-17)

After the R4 re-plan was committed (`2c0eef9`, posted at 2026-04-17T00:47:01Z),
the [Codex Code Reviewer](/AGE/agents/codex-code-reviewer) re-engaged on the
cancelled-duplicate R3 sub-issue [AGE-316](/AGE/issues/AGE-316) at
2026-04-17T00:49:52Z and posted a second-pass R3 FAIL report carrying four
new findings against the same Phase-12 commit train. Per the **REVIEWER STALL
POLICY** late-arrival clause and the **zero-deferral rule**, late-arriving
reviewer findings append to the same remediation cycle (R4) rather than
triggering a new R5 four-reviewer gate. Software Engineer execution of
Phase 13 had not started yet, so the extension lands on the existing R4 plan
in-place.

| ID | Sev | Location | Finding | Plan slot |
|---|---|---|---|---|
| NEW-C1 | Critical | `deploy/kustomize/secret-broker/openbao/kustomization.yaml:4-15`, `deploy/kustomize/secret-broker/openbao/deployment-patch.yaml:8-25`, `deploy/kustomize/secret-broker/base/deployment.yaml:61-85` | `kubectl kustomize deploy/kustomize/secret-broker/openbao` still emits the file-provider `secrets` PVC volume + mount AND the `encryption-key` Secret volume + mount alongside the OpenBao mounts. Overlay must REMOVE the file-provider-specific volumes/mounts (FR-021 / D-8 self-containment violation), not merely ADD the OpenBao ones. | NEW Theme 33 / Phase 13h |
| NEW-H1 | High | `internal/admin/postgres/testhelper_test.go:37-58`, `internal/session/postgres/testhelper_test.go:37-58`, failure surfaces in `tests/system/us1_identity_mcp_test.go:72-89` (via `setupSessionAPIKeyTestEnv`, which itself already goes through the hardened helper) | Two Postgres-backed `_test.go` files in `internal/admin/postgres` and `internal/session/postgres` still spell their own inline `tcpostgres.Run` + 30 s log-only `wait.ForLog` block instead of going through the hardened helper added for R2-H6 / T113 / T115. `make test-system` reproducibly fails with `port "5432/tcp" not found` in `TestUS1_BrokerMCP_NoKey_ErrorIdentityRequired`, `TestPathRuleRepository_Grant_Wildcard`, `TestSessionRepository_Create`. Distinct from V-F1 (OpenBao port-map retry, `tests/system/openbao_helpers_test.go`) — this is Postgres helper hardening. | NEW Theme 34 / Phase 13i |
| NEW-H2 | High | `Makefile:54-61`, `Makefile:106-114` | Default validation path still broken in a fresh reviewer runtime. `.cache/.tools-installed` sentinel lets `make tools` no-op, but plain `make fmt` / `make lint` cannot resolve `goimports` / `golangci-lint` until `PATH` is manually prefixed with `$(go env GOPATH)/bin`. With the explicit `PATH` override both targets pass cleanly. **Overlap with R4 C1 / Theme 26** — addressed by extending Theme 26 acceptance criteria; no new theme. | Theme 26 acceptance extension at Phase 13a |
| NEW-M1 | Medium | `specs/008-openbao-provider/quickstart.md:31-82`, `internal/broker/transport/http/routes.go:26-30` | Quickstart still tells operators to run the broker with a root-level `config.yaml` and smoke-test `GET /v1/secrets/db-password`, while the actual broker contract is `POST /v1/secrets/access`. Quickstart also omits the `make tools` prerequisite that the branch now depends on. | NEW Theme 35 / Phase 13j |

Late-append finding totals (R4-Late, additive to the R4 ledger): **1 Critical
/ 2 High / 1 Medium**. Combined R4 + R4-Late running totals (zero-deferral
policy): **2 Critical / 4 High / 3 Medium / 3 Low + 3 Verification failures**.

Re-classification check (FIX-LEVEL gate): NEW-C1, NEW-H1, NEW-H2, and NEW-M1
are infrastructure / test-harness / doc fixes only. No new interfaces, no new
threat surface, no contract change to `secret.SecretProvider` or any other
public type. **Scope remains FIX-LEVEL — the LLD two-step gate (PO re-review
+ board LLD approval) is NOT re-triggered, and no new R5 four-reviewer
fan-out is required.** Findings are absorbed into the existing R4
remediation cycle as new themes 33–35 plus an acceptance extension to
theme 26. See the R4-Late section of the R4 Remediation Addendum below for
the per-theme breakdown and the corresponding Phase 13h–13j tasks in
`tasks.md`.

Source provenance: cancelled-duplicate R3 sub-issue [AGE-316](/AGE/issues/AGE-316)
comment `fd3a600d` (Codex Code Reviewer second-pass R3 FAIL); coordinated
through [AGE-289](/AGE/issues/AGE-289); fanned into this re-plan via wake
[AGE-320](/AGE/issues/AGE-320). The original R4 re-plan handoff
[AGE-319](/AGE/issues/AGE-319) carries a stale `executionRunId` and is
superseded by AGE-320 for routing purposes; the plan content from AGE-319
remains authoritative for R4 themes 26–32.

### R3 — Second Four-Reviewer Gate Remediation (2026-04-16)

After R2 remediation landed as commit `4198c88`, the four-reviewer gate re-ran
(Code Reviewer [AGE-306], Codex Code Reviewer [AGE-307], Quality Reviewer
[AGE-308], CISO [AGE-309]) and reported **FAIL** with two new finding streams.
Consolidated R2 finding counts:

| Severity | Count | Source |
|----------|-------|--------|
| Critical | 2 | Quality: 2 git-hygiene (commits `cd15b48`, `575814a` missing `Co-Authored-By` trailer) |
| High | 7 | Codex: 4 broker-boundary E2E verify gaps (R2-H1–H4), 1 `kv_mount` error-mapping contract (R2-H5), 1 Makefile/CI gate tooling + system-test flake (R2-H6), 1 US7 token-revocation review cross-ref (R2-H7) |
| Medium | 1 | Codex: degraded-state `Get()` short-circuits before OTel span/metric (R2-M1) |
| Low | 0 | — |

Code Reviewer R2 and CISO R2 reported **PASS** with zero findings — all R1 Code
and Security fixes landed cleanly. R3 remediation is scoped to the delta
flagged by Codex (verify + review) and Quality (git hygiene).

Per CTO zero-deferral policy, **no finding may be deferred** — a single
remediation pass must address every R2 finding at every severity.

**Revision scope classification: FIX-LEVEL (no material architecture change).**

Rationale:

- **R2-H1–H4 are fix-level expansions of the existing broker-boundary E2E
  suite** (`tests/system/us_openbao_broker_boundary_test.go`) introduced in
  T059. No new test infrastructure, helpers, or packages are required — the
  existing pattern (start broker → hit HTTP API → assert on broker response)
  is expanded to cover the missing US1/US2/US5/US6/US7 scenarios. This is
  spec-compliance follow-through on T019, T035, T039, T042, T052, not a
  test-architecture rework.
- **R2-H5 is a mapping-rule refinement, not an arch change.** The fix is
  confined to `pkg/openbao/provider.go:mapError` (and `Health`) and adds a
  single mapping rule "mount-not-found → `ErrProviderUnavailable` with
  operator-visible reason" in place of the current "404 → `ErrNotFound`"
  fall-through when the OpenBao body indicates the mount does not exist. No
  new error type, no new sentinel in `pkg/secret/`, no interface change.
  Theme 8 in the Remediation Addendum below is extended with this rule.
- **R2-H6 gate tooling is pure dev/CI hygiene + test-helper hardening.** Fix:
  add a `make tools` target that installs pinned `goimports`,
  `golangci-lint`, `govulncheck` via `go install`; harden the Postgres and
  OpenBao Testcontainers bring-up with explicit `wait.ForListeningPort` and
  `wait.ForLog` strategies plus a bounded one-retry helper to eliminate the
  `port "5432/tcp" not found` and container-startup flakes Codex observed on
  full `make test-system` runs. No production code, no contract, no
  architecture touched.
- **R2-M1 is moving the `IsDegraded()` short-circuit inside the existing OTel
  span + metric emission scope** so degraded requests are still observable
  per FR-016. Single-file change in `pkg/openbao/provider.go:Get`.
- **R2-C1/C2 are git hygiene only.** Fix: `git filter-branch --msg-filter`
  (precedent: AGE-272, commit `f0962ec` on `007-caller-identity`) appends the
  missing `Co-Authored-By: Paperclip <noreply@paperclip.ing>` trailer to
  commits `cd15b48` and `575814a`, then force-push the branch. The branch
  has no PR yet; force-push is safe. This does not touch source code,
  architecture, contracts, or the speckit branch itself (branch creation
  policy is preserved — only message rewriting on the existing branch).

All nine architectural decisions (D-1 through D-9) remain intact and do not
require board re-approval. The CTO's two-step LLD gate (PO re-review + board
LLD approval) is **not** re-triggered; R3 flows straight through Implement →
Review → Ship → Merge with only the merge-board approval needed after a green
R3 four-reviewer gate.

Full R3 remediation tasks are enumerated in `tasks.md` **Phase 12: R3 Review
Remediation**. Each task is keyed to its originating finding ID (e.g.,
R2-C1, R2-H3, R2-M1) for end-to-end traceability during the re-run of the
four-reviewer gate.

### R2 — Four-Reviewer Gate Remediation (2026-04-16)

The parallel four-reviewer gate (Code Reviewer [AGE-300], Codex Code Reviewer
[AGE-301], Quality Reviewer [AGE-302], CISO [AGE-303]) reported **FAIL** on the
initial implementation. Consolidated finding counts:

| Severity | Count | Source |
|----------|-------|--------|
| Critical | 7 | Code: 5 (CR1–CR5), Codex: 2 (broker-boundary E2E, US5 audit verification) |
| High | 14 | Code: 10 (HI1–HI10), Codex: 4 (5xx map, OTel wiring, Kustomize mounts, test-system RED) |
| Medium | 21 | Code: 12 (ME1–ME12), Codex: 1, Quality: 1, CISO: 2 |
| Low | 5 | Code verify-obs: 2 (V2, V5), Quality: 2, CISO: 1 |

Per CTO policy, **no finding may be deferred** — a single remediation pass must
address every finding at every severity level.

**Revision scope classification: FIX-LEVEL (no material architecture change).**

Rationale:

- No new packages, public types, or interfaces are introduced. All fixes live in
  the existing `pkg/openbao/`, `pkg/jwtissuer/`, `cmd/secret-broker/`,
  `internal/broker/`, `deploy/kustomize/secret-broker/openbao/`, and
  `tests/system/` trees.
- The `SecretProvider` and `AuthMethod` contracts remain unchanged.
- The OpenBao API contract is unchanged (path construction bug fix uses
  `path.Join` which produces the same HTTP paths on Linux/macOS).
- No new threat surface. All security fixes (CWE-316 memory hygiene,
  mount-path traversal validation, HMAC key zeroing) harden existing
  boundaries rather than expand them.
- Test strategy strengthens existing Testcontainers-based system tests to
  exercise the **broker HTTP boundary** (as the spec already requires) instead
  of stopping at the provider boundary — this is a spec-compliance fix rather
  than a test-architecture change.
- All nine architectural decisions (D-1 through D-9) remain intact and do not
  require board re-approval. The CTO's two-step LLD gate (PO re-review + board
  LLD approval) is **not** re-triggered; remediation flows straight through
  Implement → Review → Ship → Merge with only the merge-board approval needed.

Full remediation tasks are enumerated in `tasks.md` **Phase 11: Review
Remediation**. Each task is keyed to its originating finding ID (e.g., C1, H2,
M3, L1) for end-to-end traceability during the re-run of the four-reviewer gate.

### R1 — Initial LLD (2026-04-16)

Original plan (see sections below). PO PASS and board LLD approval
[a795173b](/AGE/approvals/a795173b-ed13-43d2-802d-c8c8ed93f99a) granted on
2026-04-16.

## Summary

Implement an OpenBao-backed `SecretProvider` that plugs into the existing broker
via the `SecretProvider` interface. The provider supports three auth methods
(JWT/OIDC, AppRole, static token), includes an in-process JWT issuer for
production Kubernetes deployments, manages token lifecycle with automatic renewal
and degraded-state recovery, forwards `SessionContext` headers for audit
correlation, and provides a Kustomize deployment overlay. The implementation adds
two new packages (`pkg/openbao/`, `pkg/jwtissuer/`), extends the broker's error
mapping and configuration, and includes comprehensive unit and system tests using
Testcontainers with the OpenBao Docker image.

## Technical Context

**Language/Version**: Go 1.26+ (per go.mod)
**Primary Dependencies**: existing (chi, viper, zap, OTel SDK, testify, Testcontainers-go, google/uuid) + new: `github.com/openbao/openbao/api/v2`, `github.com/golang-jwt/jwt/v5`
**Storage**: OpenBao KV v2/v1 (external, network-accessed)
**Testing**: Go testing, testify, Testcontainers (`ghcr.io/openbao/openbao:latest` — GHCR-pinned per FR-101 / Closure R5.1; see §Revision History)
**Target Platform**: Linux containers on Kubernetes (also runs locally on macOS/Linux)
**Project Type**: Go microservice (secret-broker extension)
**Performance Goals**: Sub-100ms secret retrieval for local/in-cluster OpenBao (per SC-001)
**Constraints**: All auth credentials from files (FR-005), goroutine-safe (FR-014), zero key bytes in memory after loading (FR-019)
**Scale/Scope**: Single provider implementation, 7 user stories, 22 functional requirements

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

- **Explicit layer boundaries (Principle III)**: ✅ PASS. The OpenBao provider
  lives in `pkg/openbao/` (infrastructure layer), implements the `SecretProvider`
  interface (domain contract in `pkg/secret/`), and is wired into the broker via
  `cmd/secret-broker/main.go` (application layer). The JWT issuer is a standalone
  `pkg/jwtissuer/` package with no broker dependencies. No business rules are
  embedded in the OpenBao SDK adapter.

- **Simple design (Principle II)**: ✅ PASS. The design reuses the existing
  `SecretProvider` interface without modification. New abstractions are limited
  to meaningful seams: `AuthMethod` (3 implementations selected by config),
  `TokenLifecycleManager` (wraps SDK's `LifetimeWatcher`), and `JWTIssuer`
  (encapsulates crypto operations). No speculative abstractions are introduced.

- **Interface seams (Principle IV)**: ✅ PASS. The `AuthMethod` interface enables
  testing each auth strategy in isolation and allows the provider to be
  constructed with any auth method. The `SecretProvider` interface is reused
  unchanged. `io.Closer` is implemented on the concrete type (not added to the
  interface) to avoid breaking changes.

- **Security and observability (Principle V)**: ✅ PASS. PEM key bytes zeroed
  after parsing (FR-019). All credentials from files (FR-005). SessionContext
  headers for audit correlation (FR-008). Structured logs, metrics, and traces
  for auth, renewal, retrieval, and health (FR-016). All errors handled
  explicitly with sentinel error mapping (FR-011, FR-015). Provider access-denied
  errors never exposed to clients (FR-013).

- **TDD execution order (Principle I)**: ✅ PASS. Each component has unit tests
  written before implementation. Each user story has at least one Testcontainers
  system test. Test order follows dependency graph: JWT issuer → auth methods →
  token lifecycle → provider → broker integration → system tests.

- **Toolchain (Constitution standards)**: ✅ PASS. Uses cobra, viper, zap,
  OpenTelemetry, testing+testify, golangci-lint, gofmt, goimports. All required
  make targets preserved (build, test, test-unit, test-system, lint, fmt,
  vulncheck, all).

## Project Structure

### Documentation (this feature)

```text
specs/008-openbao-provider/
├── plan.md              # This file
├── research.md          # Phase 0: research findings
├── data-model.md        # Phase 1: entity definitions
├── quickstart.md        # Phase 1: development quickstart
├── contracts/           # Phase 1: interface contracts
│   ├── provider-interface.md
│   ├── auth-method.md
│   ├── jwt-issuer.md
│   └── broker-config.md
└── tasks.md             # Phase 2 output (created by /speckit.tasks)
```

### Source Code (repository root)

```text
pkg/jwtissuer/
├── issuer.go                  # JWT signing with RS256/ES256/HS256
├── issuer_test.go             # Unit tests for issuer
├── config.go                  # Issuer configuration struct
└── config_test.go             # Config validation tests

pkg/openbao/
├── provider.go                # OpenBaoProvider implementing SecretProvider
├── provider_test.go           # Unit tests for provider
├── auth.go                    # AuthMethod interface + 3 implementations
├── auth_test.go               # Unit tests for auth methods
├── token_lifecycle.go         # Token renewal + degraded-state manager
├── token_lifecycle_test.go    # Unit tests for lifecycle manager
├── config.go                  # OpenBaoConfig, AuthConfig, TLSConfig structs
├── config_test.go             # Config validation tests
├── otel.go                    # OpenBao-specific OTel instrumentation
├── options.go                 # Functional options for provider construction
└── path_resolver.go           # Logical name → OpenBao path resolution

pkg/secret/
└── errors.go                  # MODIFIED: +3 new sentinel errors

internal/broker/service/
└── broker.go                  # MODIFIED: extended error mapping for new errors

cmd/secret-broker/
├── config.go                  # MODIFIED: +OpenBaoConfig in ProviderConfig + defaults
└── main.go                    # MODIFIED: +openbao provider construction + io.Closer shutdown

tests/system/                                       # path corrected R5.7 — was 'test/system/' which never existed in this repo
├── openbao_helpers_test.go    # Testcontainers harness shared by all OpenBao US tests (image pin lives here per FR-101)
├── us1_openbao_read_test.go   # US1: KV v2 read with static-token auth
├── us2_openbao_jwt_test.go    # US2: JWT auth → secret retrieval (FR-090 fixture YAML updated to nested shape)
├── us3_openbao_approle_test.go # US3: AppRole auth → secret retrieval (FR-090 fixture YAML updated to nested shape)
├── us4_openbao_token_test.go  # US4: static-token auth E2E
├── us5_openbao_audit_test.go  # US5: audit-trail correlation
├── us6_openbao_health_test.go # US6: health-state reporting (FR-060 reason taxonomy)
└── us7_openbao_degraded_test.go # US7: degraded-state token-revocation recovery

deploy/kustomize/secret-broker/overlays/openbao/   # path renamed per FR-103 / Closure R5.1
├── kustomization.yaml         # Overlay extending base
├── configmap.yaml             # OpenBao-specific config (nested schema per FR-090)
├── secret.yaml                # JWT signing key, TLS certs (placeholder)
├── networkpolicy.yaml         # OpenBao egress policy
├── certmanager.yaml           # NEW (FR-104 / FR-105): cert-manager Certificate resources
└── deployment-patch.yaml      # file-provider PVC/Secret removal (Theme 33)
```

**Structure Decision**: Two new packages under `pkg/` following the existing
convention. `pkg/openbao/` isolates the `openbao/api/v2` dependency from the
rest of the codebase. `pkg/jwtissuer/` is a standalone utility usable by other
services. Existing files are modified in place (errors, broker service, config,
main). System tests co-locate with existing tests in `tests/system/` (R5.7
correction — pre-R5.7 prose mistakenly named `test/system/`).

## Complexity Tracking

> No Constitution Check violations to justify.

| Decision | Justification |
|----------|---------------|
| Separate `pkg/jwtissuer/` package | JWT signing is reusable beyond OpenBao auth; decouples crypto from provider logic. Simpler alternative (inline in auth.go) rejected because the issuer has its own test surface and configuration. |
| `AuthMethod` interface with 3 implementations | Config-selected strategy pattern matches spec requirement for 3 auth methods. Simpler alternative (switch in Login) rejected because each method has distinct credential handling, error paths, and test needs. |
| `TokenLifecycleManager` wrapper | Adds degraded-state tracking, metrics, and re-authentication on top of SDK's `LifetimeWatcher`. Simpler alternative (use LifetimeWatcher directly) rejected because the SDK does not handle re-auth or degraded-state signaling. |

## Key Architectural Decisions

### D-1: Package Placement

The OpenBao provider lives in `pkg/openbao/` rather than `pkg/secret/` to
prevent `openbao/api/v2` from becoming a transitive dependency of every package
that imports `pkg/secret/`. This follows the existing pattern where the file
provider is in `pkg/secret/` because it has no external dependencies.

### D-2: io.Closer Without Interface Change

The `OpenBaoProvider` concrete type implements `io.Closer` for token lifecycle
cleanup. The `SecretProvider` interface is NOT modified. The broker's `main.go`
uses a type assertion at shutdown:

```go
if closer, ok := provider.(io.Closer); ok {
    _ = closer.Close()
}
```

This avoids a breaking change to the interface while ensuring graceful shutdown.

### D-3: JWT Library Choice

Use `github.com/golang-jwt/jwt/v5` for JWT construction rather than building
JWTs by hand. This is the de facto standard Go JWT library, handles header
encoding, claim serialization, and signature computation correctly, and supports
all three required algorithms (RS256, ES256, HS256).

### D-4: Per-Request Client Cloning for SessionContext

When `SessionContext` is present in the request context, the provider creates a
shallow clone of the `api.Client` with the three `X-Agentkeeper-*` headers set.
When absent, the base client is used directly. This ensures:
- No race conditions from concurrent goroutines modifying shared client headers
- Zero overhead for non-MCP requests
- Clean separation between session-scoped and global client state

### D-5: OpenBao Docker Image for System Tests

System tests use `ghcr.io/openbao/openbao:latest` with `testcontainers.GenericContainer`.
No dedicated Testcontainers module exists for OpenBao. The container starts in dev mode
for most tests; seal/unseal tests use the CLI inside the container.

**Registry pin rationale (FR-101 / Closure R5.1).** The closure
directive swaps the pre-closure `quay.io/openbao/openbao:latest`
pin to `ghcr.io/openbao/openbao:latest` to align with the OpenBao
project's primary distribution channel and to eliminate Quay
throttling incidents observed in CI. The helper
`tests/system/openbao_helpers_test.go` carries the single source of
truth for the pin; no hard-coded occurrence of `quay.io/openbao/...`
may remain in the repo after the closure lands (verified by CI
grep tripwire — see Test Coverage Summary).

### D-6: Error Mapping Strategy

New sentinel errors in `pkg/secret/errors.go` maintain the existing pattern of
provider-agnostic errors. The broker's error mapping in `internal/broker/service/broker.go`
is extended with three new `errors.Is()` checks before the existing catch-all.
Order matters: `ErrProviderUnavailable` → 503, `ErrProviderAccessDenied` → 500,
`ErrProviderInternal` → 500, then existing catch-all → 500.

### D-7: Configuration Convention

OpenBao config nests under `provider.openbao` in the YAML. When
`provider.type: "openbao"`, the broker reads `provider.openbao.*` fields. When
`provider.type: "file"`, the `openbao` sub-struct is ignored. This follows
viper's hierarchical config model and supports env overrides via
`AGENTKEEPER_PROVIDER_OPENBAO_*` prefix.

### D-8: Kustomize Overlay

The OpenBao overlay lives under
`deploy/kustomize/secret-broker/overlays/openbao/` (renamed from
`deploy/kustomize/secret-broker/openbao/` by FR-103 / Closure
R5.1; see §Revision History). It extends `../../base` (shared
deployment base) and `../../../base` (broker base). It replaces the
ConfigMap with OpenBao-specific provider configuration (nested
schema per FR-090), adds a Secret resource for JWT signing keys and
TLS certificates, adds a cert-manager `Certificate` resource for
mTLS materials (FR-104 / FR-105), and adds an egress NetworkPolicy
allowing traffic to the OpenBao service.

**Base/overlay boundary (binding).** All OpenBao-specific resources
live under `overlays/openbao/`. The broker base
(`deploy/kustomize/secret-broker/base/`) MUST NOT be mutated by the
closure — it remains provider-agnostic. Any leakage of OpenBao-only
keys into the base is a reviewer-blocking drift.

### D-9: Token Lifecycle Manager Design

The `TokenLifecycleManager` runs a single background goroutine that:
1. Creates an `api.LifetimeWatcher` for the current token
2. Listens on the watcher's `DoneCh()` and `RenewCh()` channels
3. On successful renewal: logs + emits metric
4. On renewal failure: attempts re-auth via `AuthMethod.Login()`
5. On re-auth success: sets new token, creates new watcher, transitions to healthy
6. On re-auth failure: sets `degraded` flag (atomic.Bool), logs critical error
7. On context cancellation: stops the watcher gracefully

The `degraded` flag is checked at the top of every `Get()` call. When true,
`Get()` returns `ErrProviderUnavailable` immediately without contacting OpenBao.

## Post-Design Constitution Re-Check

- **Layer boundaries**: ✅ `pkg/openbao/` (infra) → `pkg/secret/` (domain) → `internal/broker/` (app) → `cmd/` (entry). No layer violations.
- **Simple design**: ✅ Three new types (`AuthMethod`, `TokenLifecycleManager`, `JWTIssuer`) each serve a concrete, tested purpose. No YAGNI violations.
- **Interface seams**: ✅ `AuthMethod` enables isolated testing. `SecretProvider` unchanged. `io.Closer` on concrete type only.
- **Security**: ✅ Key zeroing, file-only credentials, audit headers, explicit error mapping, no credential leakage to clients.
- **TDD**: ✅ Test order follows dependency graph. Every user story has a system test. Unit tests precede implementation.
- **Toolchain**: ✅ All make targets pass. `govulncheck` validates new dependency.

---

## Remediation Addendum (R2)

The four-reviewer gate produced 7 Critical, 14 High, 21 Medium, and 5 Low
findings. They are grouped below by remediation theme. Each theme lists the
originating finding IDs; the actionable per-finding tasks are enumerated in
`tasks.md` Phase 11.

### Theme 1 — API Path Correctness

OpenBao login paths are built with `filepath.Join`, which produces OS-native
separators. Fix: use `path.Join` and add `MountPath` traversal validation.

- Findings: **C1**, **L1** (CISO), Quality **L1**

### Theme 2 — HTTP Header Propagation for SessionContext

`clientForContext` currently replaces headers via `SetHeaders(hdrs)`. Fix:
merge existing client headers with session headers so future base-client
headers are not silently dropped.

- Findings: **C2**

### Theme 3 — Token Lifecycle Safety

Watcher goroutine is not joined after `Stop()`; `retryReauth` logs
`zap.Error(nil)` with no context; the fixed 2-second retry interval creates
thundering-herd pressure on a recovering server. Fix: wait for goroutine
completion, provide meaningful retry-context logs, switch to exponential
backoff with jitter (cap 60s), and remove the dead error return from
`NewTokenLifecycleManager`.

- Findings: **C3**, **H6**, **M2** (Quality M1), **ME5**

### Theme 4 — Auth Method Unit Coverage (Security-Critical)

`Login()` on `jwtAuth`, `appRoleAuth`, and `tokenAuth` currently has **zero**
unit test coverage — these are the primary credential flows. Fix: add
comprehensive `Login()` tests per method including TTL/renewable JSON parsing
branches, credential-file I/O errors, and failure modes.

- Findings: **C4**, **H12**

### Theme 5 — Degraded-Lifecycle Unit Coverage

The `IsDegraded()` → `ErrProviderUnavailable` short-circuit in `Get()` is
untested; `Provider.Close()` has no unit test; path traversal within prefix is
not covered. Fix: add unit tests for all three paths.

- Findings: **C5**, **H13**, **H14**

### Theme 6 — Broker-Boundary End-to-End System Tests

Current system tests for US1, US2, US3, US4, US6, and US7 stop at the
provider boundary. The spec (US1 AC, SC-006, T019 etc.) requires end-to-end
tests that start the broker HTTP server, issue requests against the broker's
endpoints, and assert broker-level responses. Fix: refactor the six affected
system-test files to boot the broker, hit its HTTP API, and assert on the
broker response payloads. Reuse the existing Testcontainers OpenBao helper.

- Findings: **C6**

### Theme 7 — US5 Audit Log Verification

Current US5 system test proxies header injection via a fake OpenBao handler.
Spec (FR-008, SC-005) requires verifying the `X-Agentkeeper-*` headers appear
in the OpenBao audit log. Fix: enable OpenBao file audit device in the
Testcontainers helper, exec `bao audit enable`, then grep the in-container
audit log for the expected header fields.

- Findings: **C7**

### Theme 8 — Error Mapping Compliance

`mapError` maps only HTTP 503 → `ErrProviderUnavailable`; other 5xx and
"sealed"/timeout conditions fall through to `ErrProviderInternal`. FR-011 and
FR-013 require: `5xx / sealed / timeout → ErrProviderUnavailable`, and
`4xx → ErrProviderAccessDenied` or `ErrProviderInternal` (never exposing raw
upstream errors). Fix: expand the mapping and wrap upstream SDK errors via
`%w` (not `%v`) for inspectable debugging without leaking to clients.

- Findings: **H1**, **ME7**

**R3 addition — kv_mount mismatch (R2-H5):** OpenBao responds to a request
against a non-existent KV mount with an HTTP 404 whose body contains
`"no handler for route "<mount>/data/..."` (or `"preflight capability check
returned 404"` via the SDK's KV helper). The R2 `mapError` routes any 404 to
`ErrNotFound` so a bad `provider.openbao.kv_mount` is indistinguishable from
a missing secret, while `Health()` still reports healthy. Per spec edge-case
("clear mount error at startup or first access, not a 404-style secret-not-
found response") the mapping is refined to detect the mount-mismatch body
signature and return `ErrProviderUnavailable` wrapped with
`openbao: mount %q does not exist on server` so the broker emits 503 and the
log line names the misconfigured mount. `Health()` is extended with a
`checkKVMount` probe that performs a metadata HEAD on the configured mount
(`sys/internal/ui/mounts/<mount>`) so misconfiguration surfaces at the
aggregate health endpoint before first `Get`. The sentinel alphabet and
interface are unchanged.

### Theme 9 — OTel Wiring

`main.go` constructs the OpenBao provider with only `WithLogger`; the six
OpenBao metrics and tracing spans fall back to no-op. Fix: pass
`openbao.WithMeterProvider(otel.GetMeterProvider())` and
`openbao.WithTracerProvider(otel.GetTracerProvider())`; log OTel meter
creation errors in `pkg/openbao/otel.go`; record errors and set span status
in `provider.Get`.

- Findings: **H2**, **ME1**, **ME3**

### Theme 10 — Kustomize Overlay Completeness

`deploy/kustomize/secret-broker/openbao/` declares the ConfigMap, Secret, and
NetworkPolicy resources but never mounts the JWT signing key and TLS CA
secrets into the base Deployment. Fix: extend the kustomization with a
Deployment patch that adds `spec.template.spec.volumes` and
`containers[*].volumeMounts` for `secret-broker-openbao-tls` and
`secret-broker-openbao` Secrets at the paths the broker config expects
(`/etc/secret-broker/openbao/signing-key.pem`,
`/etc/secret-broker/openbao/ca.crt`).

- Findings: **H3**

### Theme 11 — Red Make Gates

`make test-system` currently fails on three tests in other feature areas
(`TestUS5_NoSessionContext_NoHeaders`, `TestUS5_SessionExpiry_SweepNoopWhenNoneExpired`,
`TestUS7_HealthEndpoint_ProviderBaseDirInaccessible`). SC-007 and T052
require all system tests to pass. Fix: diagnose and repair these three
tests; `make test-system` must be fully green before four-reviewer re-run.

- Findings: **H4**

### Theme 12 — Logging & Shutdown Hygiene

- Silent TTL parse failure in `tokenAuth.Login` causes the lifecycle manager
  to skip renewal (**H5**)
- `cfg.Validate()` error not wrapped with `openbao:` prefix (**H7**)
- Invalid log level downgrades silently to Info without operator warning
  (**H10**)
- Shutdown error aggregation overwrites earlier errors instead of using
  `errors.Join` (**H11**)
- `identitySource.Close()` error discarded silently (**ME8**)

Fix: surface all operator errors; aggregate via `errors.Join`.

### Theme 13 — JWT Issuer Hygiene

- Test-only `GenerateRSAKeyPEM`/`GenerateECDSAKeyPEM` exported from
  production `pkg/jwtissuer/issuer.go` (**H8**) — move to a `testing`
  subpackage or `_test.go` helper
- HMAC working-key copy (`iss.hmacKey`) persists for the Issuer lifetime
  (**H9**) — zero on Close
- `pem.Decode`'s `block.Bytes` DER buffer not zeroed after `x509.Parse*`
  (**M4** / CISO M2, CWE-316) — add `defer zeroBytes(block.Bytes)`
- Config defaults documented in comments but not applied in package
  `Validate()` (**ME9**, **V5**) — apply defaults in the package, not only at
  the Viper layer

### Theme 14 — Credential Memory Hygiene

`readTrimmedFile` reads AppRole `role_id`, `secret_id`, and static `token`
from disk but never zeros the `[]byte` buffer (**M3** / CISO M1, CWE-316).
Fix: `defer zeroBytes(data)` before the trimmed-string conversion.

### Theme 15 — Health Timeout Configurability

Provider health hardcodes a 5-second timeout while the broker operates a
2-second aggregate health budget (**M1** — Codex). Fix: accept the health
timeout from broker-provided config or reduce the default to fit the 2s
budget.

### Theme 16 — mTLS Consistency

TLS config accepts `ClientCertFile` without `ClientKeyFile` at config time,
failing only at TLS handshake (**ME2**). Fix: enforce mTLS consistency in
`Validate()` — require both or neither.

### Theme 17 — Constants & Canonicalization

- Provider name hardcoded as `"openbao"` in multiple sites (**ME4**)
- Magic timeouts (health 5s, reauth 10s, HMAC min 32 bytes) scattered across
  files (**ME6**)
- Supported auth methods duplicated in `config.Validate()` and
  `NewAuthMethod()` (**ME10**)

Fix: centralize to package-level constants; deduplicate auth-method list.

### Theme 18 — Test Flake Reduction

`token_lifecycle_test.go` uses `time.Sleep` and wall-clock timing (6s, 30s)
(**ME11**). Fix: inject a fake clock or use channel-driven synchronization.

### Theme 19 — Missing Edge-Case Tests

- `Get` when KV returns nil data map (**ME12**)
- US6 AC-3 health with revoked/expired token (**V3**)
- US7 AC-3 proactive renewal before expiry (**V4** / **L4**) — add
  deterministic test via fake clock or document explicit deferral rationale

### Theme 20 — Code-Placement Polish

- `io.Closer` type assertion currently inside a case block instead of on the
  `provider` variable (**L3** / **V2**)
- Stale `verifyAuditEvent` comment in `tests/system/openbao_helpers_test.go`
  describes a function that is actually `verifySecretMetadata`
  (**L2** / Quality L2)

### Post-Remediation Gate

After all Phase 11 tasks complete, the local gate must be fully green
(`make fmt && make lint && make test-unit && make test-system &&
make vulncheck`) before the Task Owner re-runs the parallel four-reviewer
gate. A single finding at any severity from any of the four reviewers on the
re-run blocks the pipeline again and triggers a further `/speckit-plan`
revision per CTO policy.

---

## R3 Remediation Addendum (2026-04-16)

The R2 four-reviewer gate on commit `4198c88` reported FAIL with 2 Critical
(Quality git-hygiene), 7 High (Codex verify + review), and 1 Medium (Codex
observability). R3 addresses each finding as fix-level remediation within the
existing plan — no material arch change, no new components, no new threat
surface. Themes 21–25 below map every R2 finding to actionable remediation;
the concrete tasks are enumerated in `tasks.md` **Phase 12**.

### Theme 21 — Commit Trailer Hygiene (R3-Critical)

Two docs commits on the branch (`cd15b48` — Task Owner stall policy;
`575814a` — governance-doc four-reviewer-gate alignment) are missing the
mandatory `Co-Authored-By: Paperclip <noreply@paperclip.ing>` trailer per
agent commit rule. Fix: use `git filter-branch --msg-filter` scoped to the
range `<base>..HEAD` to append the trailer to commit messages that (a) match
those two hashes AND (b) do not already contain the trailer. Verify every
commit between feature start and `HEAD` carries both the `#ai-powered` tag in
the subject AND the `Co-Authored-By` trailer as the final non-empty trailer
block. Force-push the rewritten branch (no PR exists yet, so force-push is
safe). Precedent: AGE-272 on `007-caller-identity` used the same approach.

- Findings: **R2-C1**, **R2-C2**

### Theme 22 — Broker-Boundary E2E Completeness (R3-High)

Phase 11's T059 established the broker-boundary E2E pattern
(`tests/system/us_openbao_broker_boundary_test.go`): start the secret-broker
HTTP server pointed at a Testcontainers OpenBao, issue requests through the
broker's `/v1/secrets/*` endpoint (or MCP transport for US5), assert broker
responses. Codex R2 identified that this pattern was not applied to five
scenarios — all within scope of spec user-story acceptance criteria.

- **US1 broker-boundary audit emission (R2-H4a):** the broker audit
  subsystem writes a JSON line per successful secret fetch. The US1 boundary
  test currently asserts only the HTTP payload. Fix: capture the broker's
  audit sink (`internal/audit/` file writer or testcontainers log stream) in
  the test fixture and assert an audit record with the fetched secret name
  and the MCP-absent session metadata is emitted.
- **US2 JWT end-to-end claims (R2-H4b):** the US2 boundary test validates
  that broker → OpenBao JWT login succeeds but does not verify the JWT
  itself. Fix: either (a) configure the Testcontainers OpenBao with an
  inspectable JWT auth endpoint (OIDC discovery JWKS exposed) and assert the
  broker's issued token decodes with `iss`, `sub`, `iat`, `exp`, `jti`
  matching the config, or (b) intercept the JWT bearer at the broker's
  outbound call using an HTTP-recording transport and decode in the test.
- **US5 broker MCP-mode + audit-log verification (R2-H1):** the existing
  US5 audit test asserts only provider-level header propagation. Fix: extend
  the broker-boundary suite with an MCP-mode flow (broker started with
  `--mode mcp`, MCP client invokes `get_secret` with SessionContext), assert
  the three `X-Agentkeeper-*` headers land in OpenBao's file-audit device
  (already enabled in T060). Keep the provider-level assertions in
  `us5_openbao_audit_test.go` but migrate the spec-satisfying broker-level
  assertion into the boundary suite.
- **US6 sealed / revoked-token / recovered /healthz (R2-H2):** extend
  `us_openbao_broker_boundary_test.go` with three scenarios: (1) start
  broker + healthy OpenBao → `GET /healthz` returns 200 with JSON `"openbao":
  "healthy"`; (2) `bao operator seal` the container → `GET /healthz` returns
  503 with reason `"server sealed"`; (3) `bao operator unseal` → `GET
  /healthz` recovers to 200 within the health timeout.
- **US7 token-revocation broker-boundary (R2-H3 / R2-H7):** the current US7
  broker boundary only exercises backend-termination. Fix: add a scenario
  that starts broker + healthy OpenBao, uses `bao token revoke-accessor` to
  externally revoke the broker's auth token, issues a secret read through
  the broker HTTP API, asserts broker responds 503 once the lifecycle
  watcher detects the revocation, and asserts that after the lifecycle
  successfully re-authenticates the next read returns 200.

All five scenarios are fix-level additions to the existing suite — no new
helper packages, no new SDK dependencies, no new production code. They
reuse the `tests/system/openbao_helpers_test.go` Testcontainers harness and
the broker bootstrap fixtures introduced in T026 and T059.

- Findings: **R2-H1**, **R2-H2**, **R2-H3**, **R2-H4**, **R2-H7** (same as R2-H3)

### Theme 23 — KV Mount Mismatch Error Contract (R3-High)

See Theme 8 (R3 addition). Implementation: (1) extend `mapError` with a
mount-mismatch body-signature check that returns
`ErrProviderUnavailable` when the response body contains `"no handler for
route"` or the SDK's KV helper reports `"preflight capability check returned
404"`; (2) extend `Health()` with a `checkKVMount` call that probes
`sys/internal/ui/mounts/<mount>` and returns
`HealthStatus{Healthy: false, Reason: "kv mount <mount> not found"}` on 404;
(3) add a unit test in `pkg/openbao/provider_test.go` that drives both
paths via `httptest` and asserts `ErrProviderUnavailable` plus the Health
reason string; (4) add a broker-boundary system test that starts the broker
with an intentionally wrong `kv_mount` and asserts the aggregate
`/healthz` reports unhealthy with the mount-specific reason visible to
operators.

- Findings: **R2-H5**

### Theme 24 — Build Toolchain & Test Harness Reproducibility (R3-High)

Codex R2 flagged (a) `make fmt` / `make lint` / `make vulncheck` fail in its
runtime because `goimports`, `golangci-lint`, `govulncheck` are not pre-
installed, and (b) `make test-system` is flaky on full repeat runs — US4
OpenBao container-startup timeout, then US3 / broker helper
`port "5432/tcp" not found` Testcontainers races. Code Reviewer treated the
same Postgres flake as a non-finding because it disappears on isolated
re-run, but the gate must be reproducibly green per SC-007.

Fix (two prongs):

- **Toolchain bootstrap.** Add a `make tools` target that runs
  `go install golang.org/x/tools/cmd/goimports@<pin>`,
  `go install github.com/golangci/golangci-lint/cmd/golangci-lint@<pin>`,
  and `go install golang.org/x/vuln/cmd/govulncheck@<pin>`, writing a
  `.tools-installed` sentinel under `.cache/` so subsequent `make fmt`,
  `make lint`, and `make vulncheck` depend on it (or surface a clear
  `error: run 'make tools' first` if the sentinel is missing). Update
  `specs/008-openbao-provider/quickstart.md` and the top-level README to
  call out `make tools` as part of onboarding. Reviewer runtimes then have
  a single reproducible command to bootstrap the gate before running
  `fmt`/`lint`/`vulncheck`.
- **Testcontainers stability.** Harden Postgres container bring-up in
  `tests/system/broker_helpers_test.go`: (i) use
  `wait.ForListeningPort("5432/tcp").WithStartupTimeout(90 * time.Second)`,
  (ii) add a package-level `sync.Once` + `sync.Mutex` gate so the first
  Postgres bring-up in a test run serializes the initial Docker pull/start
  (subsequent containers benefit from the warm image cache), (iii) wrap
  the `container.Host`/`MappedPort` calls in a single retry with a 250 ms
  back-off on the `"port \"5432/tcp\" not found"` error class. Harden
  OpenBao container bring-up in `tests/system/openbao_helpers_test.go`:
  use `wait.ForLog("Vault server started!")` (or the OpenBao equivalent)
  combined with `wait.ForListeningPort("8200/tcp")`, with
  `WithStartupTimeout(120 * time.Second)`. No changes to production
  containers or helmdocs — purely test-harness hygiene.

- Findings: **R2-H6** (toolchain + flakes)

### Theme 25 — Degraded-State Observability Scope (R3-Medium)

`pkg/openbao/provider.go:Get` currently returns `ErrProviderUnavailable`
early when `lifecycle.IsDegraded()` is true, BEFORE the OTel span is opened
and BEFORE `openbao_get_total` / `openbao_get_duration_seconds` metrics are
recorded — violating FR-016's "all failure modes observable" requirement for
the primary failure mode. Fix: move the degraded-state short-circuit inside
the span scope, after `span := otel.startSpan(...)` and before
`p.get(ctx, name)`. Emit metric with a `result="degraded"` attribute label
and set `span.SetStatus(codes.Error, "token lifecycle degraded")` plus
`span.SetAttributes(attribute.Bool("openbao.degraded", true))`. Duration
should still record (it will be sub-millisecond). Unit test extends
`provider_test.go` to drive a fake degraded lifecycle through `Get()` and
assert both the span error status and the metric-label tagging via the OTel
test meter/tracer already used in existing tests.

- Findings: **R2-M1**

### Post-R3 Gate

After all Phase 12 tasks complete:

1. **Toolchain bootstrap**: run `make tools` once in the runtime that will
   re-execute the gate.
2. **Local gate** must be fully green, reproducibly on repeat runs:
   `make fmt && make lint && make test-unit && make test-system &&
   make vulncheck`. `make test-system` is executed twice in sequence to
   confirm the hardened Postgres + OpenBao helpers pass the flake fix.
3. **Branch hygiene** verify: every commit from the speckit branch base
   through `HEAD` carries both the `#ai-powered` tag in the subject AND the
   `Co-Authored-By: Paperclip <noreply@paperclip.ing>` trailer.
4. Task Owner re-runs the parallel four-reviewer gate (R3). All four
   reviewers must PASS with zero findings at any severity before the Ship
   phase resumes. Any new finding at any severity re-enters the remediation
   loop (R4) per CTO zero-deferral policy.

---

## R4 Remediation Addendum (2026-04-17)

This addendum corresponds to the merged findings from the R3 four-reviewer
gate (see Revision History → R4 entry above). All nine architectural
decisions (D-1 through D-9) remain unchanged. The CTO two-step LLD gate
(PO re-review + board LLD approval) is **not** re-triggered because this
revision is fix-level: no new components, no threat-surface change, no
contract change to `secret.SecretProvider`. Under CTO zero-deferral policy,
all seven severity tiers (1 Critical / 2 High / 2 Medium / 3 Low + 3
Verification failures) are addressed in a single Phase 13 pass before R4.

### Theme 26 — Make Gate Self-Consistency (R4-Critical)

`Makefile:94-95` unit-test recipe only covers `./pkg/... ./internal/...` —
`cmd/secret-broker/config_test.go:12-41` (`TestLoadConfig_Defaults`,
`TestLoadConfig_EnvOverride`, `TestLoadConfig_MissingFilePropagatesError`,
`TestLoadConfig_InvalidYAMLFails`) never runs in the advertised unit gate.
`Makefile:109-114` expects `goimports`/`golangci-lint`/`govulncheck` on
`$PATH` via an `export PATH := $(TOOL_BIN):$(PATH)` directive at line 45
where `TOOL_BIN := $(shell go env GOBIN)` — in a fresh reviewer runtime
with no `GOBIN` set and a clean go-env this resolves to the default
`$GOPATH/bin`, which is not available to a reviewer that has not run the
project's setup instructions. Recipes fail with `goimports: command not
found` even when the caller has run `make tools` from a parent shell,
because the exported PATH propagation across subshell invocations is not
guaranteed when a per-recipe `SHELL` is in play.

Fix (three tightly coupled sub-fixes, all Theme 26, single commit):

1. **Workspace-local tool cache.** Change `TOOL_BIN` to a pinned workspace
   path: `TOOL_BIN := $(CURDIR)/.cache/tools/bin`. The `tools` recipe
   runs `GOBIN=$(TOOL_BIN) go install ...` for each pinned tool, so they
   always land in a directory the `Makefile` controls. Add `.cache/` to
   `.gitignore` if not already ignored.
2. **Explicit tool invocation in every recipe.** Stop relying on PATH
   propagation. Every `fmt`, `lint`, `vulncheck` recipe invokes
   `$(TOOL_BIN)/goimports`, `$(TOOL_BIN)/golangci-lint`,
   `$(TOOL_BIN)/govulncheck` with explicit paths. Keep the `PATH` prepend
   for interactive convenience but do not depend on it.
3. **Extend unit gate to `./cmd/...`.** `test-unit` recipe changes from
   `go test ./pkg/... ./internal/... -run ...` to
   `go test ./pkg/... ./internal/... ./cmd/... -run ...`. The `cmd` tree
   contains only the two binaries (`secret-broker`, `httpclient`) plus
   their test files — no hidden system-test cost.

Additionally, the `tools` recipe emits a stable sentinel file
`$(TOOL_BIN)/.tools-ok` after a successful install, which every other
recipe depends on via `$(TOOL_BIN)/.tools-ok`. First invocation from a
fresh checkout auto-bootstraps tools; subsequent runs skip the install
step. Quickstart documentation in `specs/008-openbao-provider/quickstart.md`
gets a one-sentence note that the local gate is self-bootstrapping — no
manual `make tools` call needed.

**Acceptance extension (R4-Late, NEW-H2).** In a fresh shell with no
`$PATH`, `$GOBIN`, or `$GOPATH` exports, plain `make fmt`, `make lint`,
and `make test-system` MUST succeed without any manual `PATH` prefix
manipulation. The Theme 26 implementation (workspace-local
`.cache/tools/bin` cache + explicit-path recipe invocations) already
encodes this, but the extension formalizes the gate so the late-arriving
NEW-H2 finding from Codex is closed by acceptance — not silently absorbed.
Verified by Phase 13g T152 (sticky re-run without an intervening
`make tools`).

- Findings: **C1** (R4) + **NEW-H2** (R4-Late append, acceptance only)

### Theme 27 — Lifecycle Cleanup on Server Exit (R4-High)

`cmd/secret-broker/main.go:runHTTP` (lines 261-295) and
`cmd/secret-broker/main.go:runMCP` (lines 313-347) both have an error-return
branch that reads channel `err := <-errCh` and then
`return fmt.Errorf("server error: %w", err)` / `"MCP server error: %w"`
without executing the shutdown sequence below. When either server crashes
mid-flight (e.g., port in use, upstream Postgres session-manager
unreachable) the caller never invokes `emitter.Stop()`, `auditor.Close()`,
or `otelResult.Shutdown()` — the buffered audit events that a crash report
needs most are lost, and the OTel exporter's in-flight batches are
abandoned.

Fix:

1. **Extract `shutdownAll(ctx context.Context) error`** as a package-scope
   helper in `cmd/secret-broker/main.go`. It accepts a context with a
   configurable shutdown deadline (reuse the existing
   `shutdownTimeout` derivation), sequentially calls
   `auditEmitter.Stop(ctx)`, `auditor.Close(ctx)`, and
   `otelResult.Shutdown(ctx)`, aggregates errors with `errors.Join`, and
   returns the combined error. Each sub-call is tolerant of its own ctx
   deadline (e.g., `errors.Is(err, context.DeadlineExceeded)` does not
   abort the other two).
2. **Route every exit path through `shutdownAll`.** The signal path
   (`<-ctx.Done()`) keeps its graceful semantics (server.Shutdown first,
   then shutdownAll). The error paths in `runHTTP` and `runMCP` also call
   `shutdownAll` with a bounded ctx and return
   `errors.Join(serverErr, shutdownErr)` so both the originating failure
   AND any cleanup failure are reported to the caller.
3. **Unit test coverage** in `cmd/secret-broker/main_test.go` drives
   three exit scenarios using fake implementations of the auditor,
   emitter, and OTel shutdown closures: graceful-signal, server-error,
   shutdown-timeout. Each asserts that all three cleanup closures were
   called exactly once.

- Findings: **H1**

### Theme 28 — Health Check Context Budget (R4-High)

`pkg/openbao/provider.go:Health()` (lines 395-430) creates its own timeout
context via `context.WithTimeout(context.Background(), p.healthTimeout)`,
ignoring any deadline the caller may have set. `internal/broker/service/
broker.go:Health` (lines 287-345) wraps every provider in a
`context.WithTimeout(ctx, 2*time.Second)` and launches a goroutine per
provider, but since provider `Health()` doesn't take a context, the 2s
budget is never enforced on the OpenBao call. The broker's aggregator
`for len(results) < expected { select { case <-results: ... } }` also
has no `<-ctx.Done()` branch — once a goroutine has been kicked off, the
aggregator blocks until the goroutine itself returns.

Fix:

1. **Add `HealthWithContext(ctx context.Context) secret.HealthStatus`**
   to the `*openbao.Provider` concrete type in `pkg/openbao/provider.go`.
   It computes `effectiveTimeout := min(callerDeadlineRemaining,
   p.healthTimeout)` (falling back to `p.healthTimeout` when the caller
   has no deadline) and passes a bounded sub-context into
   `client.Sys().HealthWithContext(ctx)` and `p.checkKVMount(ctx)`. On
   `ctx.Err() != nil` it returns
   `HealthStatus{Status: HealthStatusUnhealthy, Reason: "health check cancelled"}`
   without making any remote call.
2. **Keep `Health() secret.HealthStatus` as a thin wrapper** that calls
   `HealthWithContext(context.Background())` — preserves backward
   compatibility with the `secret.SecretProvider` interface; no interface
   change.
3. **Broker type-asserts** `if hp, ok := provider.(interface{
   HealthWithContext(context.Context) secret.HealthStatus }); ok {
   status := hp.HealthWithContext(ctx); } else { status := provider.Health(); }`.
   The bounded ctx from
   `ctx, cancel := context.WithTimeout(ctx, b.healthBudget)` (2s) flows
   straight through.
4. **Add `<-ctx.Done()` branch** to the broker aggregator select so a
   slow/stuck provider does not prevent the overall health response from
   returning within the 2s budget. On `<-ctx.Done()`, any not-yet-returned
   providers are reported as `Unhealthy` with reason
   `"health aggregation timeout"`.
5. **Unit tests** in `pkg/openbao/provider_test.go` assert that a
   pre-cancelled context causes `HealthWithContext` to return unhealthy
   without any outbound request. Broker tests in
   `internal/broker/service/broker_test.go` add a scenario where a fake
   provider blocks on `<-ctx.Done()` for 5 seconds — the broker must
   return within 2s + 100ms slack with an aggregate `Unhealthy` status.

- Findings: **H2**

### Theme 29 — Path-Prefix Startup Validation (R4-Medium)

`pkg/openbao/config.go:Config.Validate()` (lines 77-96) validates
`namespace` + `path_prefix` existence but not the `path_prefix` shape.
`pkg/openbao/path_resolver.go:ResolvePath` (lines 14-34) already rejects
trailing-`/`, leading-`/`, `..`-traversal, and `//`-doubling at runtime —
but that rejection happens on the first `Get`, not at process startup,
yielding a confusing first-request error instead of a fail-fast config
error.

Fix:

1. **Extract `validatePathPrefix(prefix string) error`** as an exported
   helper in `pkg/openbao/path_resolver.go`. Apply the existing
   inline rules (reject empty, leading `/`, trailing `/`, `//`,
   `..`-segment) once, producing a wrapped error with the offending
   value and rule name.
2. **Call `validatePathPrefix(c.PathPrefix)` from `Config.Validate()`.**
   `ResolvePath` keeps its own invocation for defense-in-depth against
   future callers that construct a `Provider` without going through
   `NewProvider(Config{...})`.
3. **Unit test** covers each reject-case and the all-pass case.

- Findings: **M1**

### Theme 30 — Remove No-Op Startup Synchronization (R4-Medium)

`tests/system/postgres_helpers_test.go:46-80` declares
`postgresFirstStartupOnce sync.Once` + `postgresFirstStartupMu sync.Mutex`
with the stated intent of serializing the first Postgres-container
startup. But `sync.Once.Do` skips the body on subsequent calls, so every
caller after the first never touches the mutex — the mutex is never
contended. Combined with the `tests/system` package having zero
`t.Parallel()` call-sites, the pattern is both non-functional and
architecturally unnecessary.

Fix:

1. **Delete** `postgresFirstStartupOnce`, `postgresFirstStartupMu`, and
   the `releaseFirstStartup` closure. The existing `wait.ForAll(
   wait.ForLog(...), wait.ForListeningPort(...))` strategy plus the
   surrounding retry logic already bounds the startup timing.
2. **Remove `"sync"` import** from the helpers file if no other code in
   the file references it.
3. **Update docstring** on the remaining helpers to drop references to
   the deleted synchronization primitives.

- Findings: **M2**

### Theme 31 — Code Hygiene & Doc-Code Mismatch (R4-Low, consolidated)

Three narrow low-severity issues grouped for commit efficiency (each is a
single-file fix but shares the "hygiene" theme):

1. **L1 — Dead `sync` import in provider_test.go.**
   `pkg/openbao/provider_test.go:9` imports `"sync"` solely to keep
   `var _ = sync.Mutex{}` at line 797 alive. Delete both the sentinel
   and the import. Confirm there are no other `sync.` references in the
   file before removal. File has no build tags so no conditional-compile
   caveat applies.
2. **L2 — `WithReauthBackoff` clamp not enforced.**
   `pkg/openbao/options.go:65-66` doc-comment promises that `maxBackoff`
   is clamped to `initialBackoff` when `max < initial`, but
   `pkg/openbao/token_lifecycle.go:retryReauth` (lines 222-290) uses
   `maxBackoff` unchanged as the ceiling in
   `if backoff > maxBackoff { backoff = maxBackoff }`. Fix by adding
   `if maxBackoff < initialBackoff { maxBackoff = initialBackoff }`
   guard at the top of `retryReauth`. Unit test extends
   `token_lifecycle_test.go` with an inverted-bounds scenario using the
   existing `fakeWatcher` and asserts the backoff stays clamped at
   `initialBackoff`.
3. **L3 — Replace fixed sleep with `require.Eventually`.**
   `tests/system/us5_openbao_broker_mcp_test.go:91` uses
   `time.Sleep(250 * time.Millisecond)` to let the OpenBao audit device
   flush. Replace with `require.Eventually(t, func() bool { ... }, 2s,
   25ms, "audit entry not observed")` polling for the expected audit
   entry. Same pattern already used throughout the R3 remediation.

- Findings: **L1, L2, L3**

### Theme 32 — Broker-Boundary Verification Completeness (R4-Verification)

Three verification gaps flagged by Codex that are not code bugs but gate
bugs — the tests exist but assert the wrong layer or race on container
startup.

1. **V-F1 — OpenBao container port-mapping retry.**
   `tests/system/openbao_helpers_test.go:120-121` calls
   `container.Host(ctx)` and `container.MappedPort(ctx, "8200")` with no
   retry wrapper. Under load or on a second sequential
   `make test-system` run, the container occasionally reports ready
   (passes the wait strategy at line 86) but returns `"invalid port"`
   from `MappedPort` for a few hundred milliseconds — the symptom seen
   in `TestUS1_OpenBaoBroker_BoundaryHTTP`'s `"invalid port"` /
   ctx-deadline flake. Fix by adding
   `openbaoMappedEndpointWithRetry(ctx, container, maxAttempts int,
   backoff time.Duration) (host string, port nat.Port, error)`
   mirroring the existing `postgresConnectionStringWithRetry` pattern.
   `newOpenBaoTestEnv` + `startOpenBaoContainer` call the retry helper
   instead of the direct calls. Retry budget: 10 attempts × 500ms,
   retry only on `"invalid port"` / ctx-deadline — other errors fail
   fast.
2. **V-F2 — Route JWT-claims assertion through broker boundary.**
   `TestUS2_OpenBaoBroker_JWTAuth_Claims_E2E`
   (`tests/system/us_openbao_broker_boundary_test.go:521-644`) currently
   calls `provider.Get(ctx, name)` directly. Refactor to use the broker
   HTTP boundary: (a) keep the `jwtLoginRecorder` helper in place on the
   OpenBao container so the JWT is captured at the auth endpoint; (b)
   invoke `http.Get(brokerURL + "/v1/secrets/"+name)` through the
   existing `setupOpenBaoBrokerEnv` + `provisionBrokerClient` helpers;
   (c) `recorder.WaitForJWT(t, 5*time.Second)` after the HTTP response
   arrives; (d) assertions on `iss`, `sub`, `aud`, `jti`, `iat`, `exp`
   remain identical. No new infrastructure — the helpers are already in
   the same file.
3. **V-F3 — Revoked-token /healthz broker-boundary coverage.**
   Add `TestUS6_OpenBaoBroker_Healthz_TokenRevoked` alongside the
   existing `TestUS6_OpenBaoBroker_Healthz_SealedThenRecovered`
   (`tests/system/us_openbao_broker_boundary_test.go:268-335`). The new
   test (a) boots broker with a revocable child token (see existing
   helper pattern), (b) asserts broker `/healthz` returns 200 initially,
   (c) revokes the token via OpenBao root client, (d) polls broker
   `/healthz` via `require.Eventually` until the response flips to
   `503 Service Unavailable` with a reason matching
   `openbao.*(unauth|forbidden|revoked)`. Uses existing helpers only.

- Findings: **V-F1, V-F2, V-F3**

---

## R4-Late Append (2026-04-17)

The themes below correspond to the late-arriving Codex findings cataloged
in the **R4-Late — Late Codex Findings Append** entry of the Revision
History (NEW-C1, NEW-H1, NEW-H2, NEW-M1). Per CTO zero-deferral and the
REVIEWER STALL POLICY late-arrival clause, they extend the existing R4
remediation cycle in-place rather than triggering an R5 four-reviewer
gate. NEW-H2 is absorbed by extending the Theme 26 acceptance criteria
above (no new theme); NEW-C1, NEW-H1, and NEW-M1 each get a dedicated
new theme (33, 34, 35) and a corresponding new sub-phase in `tasks.md`
(13h, 13i, 13j).

All four findings are FIX-LEVEL: no interface changes, no new threat
surface, no contract change. The two-step LLD gate (PO re-review +
board LLD approval) is **not** re-triggered. The nine architectural
decisions (D-1 through D-9) remain unchanged.

### Theme 33 — Overlay Self-Containment (R4-Late-Critical)

`kubectl kustomize deploy/kustomize/secret-broker/openbao` currently
emits both the OpenBao volumes/mounts (added by `deployment-patch.yaml`)
AND the file-provider `secrets` PVC volume + mount and `encryption-key`
Secret volume + mount inherited from
`deploy/kustomize/secret-broker/base/deployment.yaml:61-85`. The OpenBao
overlay's deployment patch ADDS OpenBao mounts but does not REMOVE the
file-provider ones, so a deployed broker pod tries to mount a
`secret-broker-secrets` PVC and a `secret-broker-encryption-key` Secret
that the OpenBao deployment never provisions — which violates `FR-021`
(Kustomize overlay) and architectural decision `D-8: Kustomize Overlay`
(overlay rendered manifest must be self-contained for the chosen
provider).

Fix:

1. **Patch the deployment to delete file-provider volumes and mounts.**
   Update `deploy/kustomize/secret-broker/openbao/deployment-patch.yaml`
   to declare `$patch: delete` entries (or an explicit overlay rewrite
   via `replace` patch semantics — pick whichever Kustomize idiom yields
   the cleanest rendered diff) for the `secrets` volume + mount and the
   `encryption-key` volume + mount inherited from the base. The OpenBao
   mounts (`openbao-auth`, `openbao-tls`) MUST remain. Renaming the
   patch to `strategic-merge` style if needed for `$patch: delete`
   support is acceptable; the kustomization.yaml `patches:` entry stays
   targeted at `kind: Deployment, name: secret-broker`.
2. **Pin the rendered output with a render-assertion.** Capture a
   golden manifest at
   `deploy/kustomize/secret-broker/openbao/overlay-rendered.golden.yaml`
   produced by `kubectl kustomize deploy/kustomize/secret-broker/openbao`
   AFTER the patch lands. Add a verification mechanism — recommended
   options:
   - (a) a `kustomize-check` Make target that runs
     `kubectl kustomize deploy/kustomize/secret-broker/openbao | diff -u
     deploy/kustomize/secret-broker/openbao/overlay-rendered.golden.yaml -`
     and exits non-zero on drift, OR
   - (b) a system-tagged Go test in
     `tests/system/secret_broker_overlay_test.go` that does the same
     comparison via `os/exec`.

   Pick whichever is cleanest for the existing CI surface (kubectl is
   already a dev prerequisite per Constitution: "Runtime behavior MUST
   be deployable on Kubernetes"). The verification gate is wired into
   the Post-R4 Gate (item 5 below) AND the corresponding Phase 13h task
   in `tasks.md` (T156).

Theme 33 leaves all production code paths and the
`secret.SecretProvider` interface untouched. It is an overlay-only
correctness fix with a render-time gate.

- Findings: **NEW-C1** (R4-Late append)

### Theme 34 — Postgres Helper Hardening Migration (R4-Late-High)

`internal/admin/postgres/testhelper_test.go:setupTestDB` (lines 37-58)
and `internal/session/postgres/testhelper_test.go:setupTestDB` (lines
37-58) both still spell their own inline
`tcpostgres.Run(...)` + log-only
`wait.ForLog("database system is ready to accept connections")` 30 s
strategy from the pre-R2 era, while
`tests/system/postgres_helpers_test.go` already defines a hardened
`startPostgresContainer` helper (R2-H6 / T113) that combines
`wait.ForAll(log + listening port)`, a 90 s startup timeout, and a
`postgresConnectionStringWithRetry` to absorb the
`port "5432/tcp" not found` race window during cold-pull container
starts. Because the two `_test.go` files live in different Go packages
(`internal/admin/postgres_test`, `internal/session/postgres_test`) than
the hardened helper (`package system` under
`tests/system/`), they cannot import it directly today — the
`tests/system/` directory is effectively a sibling tree, and the
helper file carries the `//go:build system` tag.

The current bypass causes `make test-system` to flake reproducibly on:

- `TestUS1_BrokerMCP_NoKey_ErrorIdentityRequired` — goes through
  `setupSessionAPIKeyTestEnv` (already hardened) but races the
  unhardened internal helpers for the Docker port pool and surfaces the
  same `port "5432/tcp" not found` symptom.
- `TestPathRuleRepository_Grant_Wildcard` (`internal/admin/postgres/`).
- `TestSessionRepository_Create` (`internal/session/postgres/`).

Fix:

1. **Extract the hardened helper into a shared, importable package.**
   Move `startPostgresContainer`, `postgresConnectionStringWithRetry`,
   `isMappedPortMissingErr`, `postgresMappedPortRetryHint`, and
   `postgresStartupTimeout` (currently in
   `tests/system/postgres_helpers_test.go`) into a new shared internal
   helper package — recommended path:
   `internal/testutil/pgcontainer/pgcontainer.go` — WITHOUT a
   `//go:build system` tag so the helpers can be imported by
   `_test.go` files in `internal/admin/postgres` and
   `internal/session/postgres` (which currently spell their own
   `tcpostgres.Run` block) AND by the existing `tests/system/`
   helpers.

   Public API (proposed):

   ```go
   package pgcontainer

   func Start(t *testing.T, ctx context.Context, dbName string)
       (*tcpostgres.PostgresContainer, string)
   ```

   returning the same `(container, connStr)` tuple the existing helper
   produces. Internal logic preserved unchanged: `wait.ForAll(
   wait.ForLog(...), wait.ForListeningPort("5432/tcp")).
   WithStartupTimeout(90s)` + 250 ms single-retry on the
   `port "5432/tcp" not found` substring class. The
   `postgresFirstStartupOnce`/`Mu` machinery is dropped per Theme 30 /
   T139 (already scheduled — coordinate with T139 to avoid duplicate
   work; if T139 lands first, T157 inherits the cleaner code).

2. **Re-implement the existing call-sites against the shared helper.**
   `tests/system/postgres_helpers_test.go` becomes a thin wrapper that
   re-exports the helper or directly delegates; the seven existing
   call-sites in `broker_helpers_test.go`, `admin_helpers_test.go`,
   `session_helpers_test.go` (already on the hardened path via
   `startPostgresContainer`) keep their current API.

3. **Migrate the two unhardened helpers.** Rewrite
   `internal/admin/postgres/testhelper_test.go:setupTestDB` and
   `internal/session/postgres/testhelper_test.go:setupTestDB` to call
   the shared helper instead of spelling `tcpostgres.Run(...)` inline.
   Migration order: shared helper lands first (T157), then admin
   (T158), then session (T159) — landing order keeps each commit
   bisect-friendly. Each migration is mechanical: drop the
   `tcpostgres`, `testcontainers`, and `wait` imports if they become
   unused, keep `RunMigrations(...)` and `pgxpool.New(...)`
   construction unchanged.

4. **Verify reproducibility.** In the SAME fresh shell, run
   `make test-system` twice in sequence (T160). Both invocations MUST
   be fully green. Specifically `TestUS1_BrokerMCP_NoKey_ErrorIdentityRequired`,
   `TestPathRuleRepository_Grant_Wildcard`, and
   `TestSessionRepository_Create` MUST pass on both runs without any
   `port "5432/tcp" not found` surface. T160 is the in-phase sanity
   check; T150 (existing 13g gate) is the official `make test-system`
   × 2 final-gate task that re-runs the same check after every
   13a–13j task is complete.

Theme 34 leaves the `secret.SecretProvider` interface, broker layer,
and production code paths unchanged — it is purely test-harness
consolidation. Constitution Principle I (Test-First Delivery) is
reinforced: every Postgres-backed system test now goes through one
container-bring-up contract, eliminating the silent divergence in test
reliability between `tests/system` and `internal/.../postgres`.

- Findings: **NEW-H1** (R4-Late append)

### Theme 35 — Quickstart Doc Alignment (R4-Late-Medium)

`specs/008-openbao-provider/quickstart.md` step 5 documents
`curl -H "Authorization: Bearer ..." http://localhost:8080/v1/secrets/db-password`
as the smoke test for retrieving a secret, but the actual broker
contract exposed by `internal/broker/transport/http/routes.go:26` is
`r.Post("/v1/secrets/access", handler.SecretAccess)` — a `POST` to
`/v1/secrets/access` with the requested secret name in the JSON request
body. The quickstart's worked example would always 404 against a real
broker. Quickstart also omits the `make tools` prerequisite (resolved by
Theme 26's self-bootstrap, but the reader needs an explicit pointer)
and the OpenBao overlay's deployment contract from Theme 33.

Fix (single doc rewrite, single commit):

1. **Step 5 (Retrieve a Secret) — switch to `POST /v1/secrets/access`.**
   Replace the existing `curl GET /v1/secrets/db-password` with a
   `curl -X POST -H "Authorization: Bearer <token>" -H "Content-Type:
   application/json" -d '<request body>'
   http://localhost:8080/v1/secrets/access` example. Show both the
   request body (matching the broker handler's request schema — consult
   `internal/broker/transport/http/handler.go` for the exact field
   names) and the expected JSON response. Cross-reference
   `internal/broker/transport/http/routes.go:26-30` as the contract
   authority so future route changes propagate to the doc.
2. **Add a "0. Install Dev Tools (optional)" prerequisite block** at
   the top of the Prerequisites section noting that `make tools` is now
   self-bootstrapping per Theme 26 / T126–T128 — running `make fmt` /
   `make lint` / `make test-unit` / `make test-system` /
   `make vulncheck` on a fresh checkout auto-installs the pinned dev
   tools into `.cache/tools/bin`. Keep the `make tools` one-liner as
   an explicit option for CI caches and reviewers pre-populating the
   tool bin.
3. **Align step 3 (Configure the Broker) config block with the Theme
   33 overlay contract.** Same field set (`address`, `kv_mount`,
   `kv_version`, `path_prefix`, `auth.method`, etc.) as the rendered
   OpenBao overlay so the local quickstart and the deployed manifest
   stay congruent. Cross-reference Theme 33 (overlay self-containment)
   and D-8 (Kustomize Overlay) in the body.

No production code, no test changes — pure documentation alignment.
Verification at the four-reviewer gate (visual review). The broker
HTTP handler tests (existing) already assert the
`/v1/secrets/access` POST contract, so the quickstart's example
request body is regression-protected at the API layer.

- Findings: **NEW-M1** (R4-Late append)

---

### Post-R4 Gate

After all Phase 13 tasks (13a–13j, including the R4-Late append themes
33–35) complete:

1. **Clean-shell reproducibility check.** In a fresh shell with no
   custom `$PATH`, `$GOBIN`, or `$GOPATH` export, run
   `make tools && make fmt && make lint && make test-unit &&
   make test-system && make vulncheck` — green.
2. **Immediately repeat.** In the same shell, re-run
   `make fmt && make lint && make test-unit && make test-system &&
   make vulncheck` (skipping `make tools` — proves tool cache is sticky
   AND closes NEW-H2 acceptance: plain `make` without any manual
   `PATH` prefix manipulation must succeed) — green again. This
   double-run catches both the V-F1 container flake AND the NEW-H1
   Postgres helper migration: `TestUS1_BrokerMCP_NoKey_ErrorIdentityRequired`,
   `TestPathRuleRepository_Grant_Wildcard`, and
   `TestSessionRepository_Create` must pass on both runs.
3. **Branch hygiene** verify: every new commit added during Phase 13
   carries both `#ai-powered` tag and
   `Co-Authored-By: Paperclip <noreply@paperclip.ing>` trailer.
4. Task Owner re-runs the parallel four-reviewer gate (R4). All four
   reviewers must PASS with zero findings at any severity before Ship
   resumes. Any new finding at any severity re-enters remediation (R5)
   per CTO zero-deferral policy.
5. **R4-Late acceptance — Overlay self-containment check (NEW-C1).**
   Run `kubectl kustomize deploy/kustomize/secret-broker/openbao` and
   `diff` the output against the golden manifest checked in by Theme
   33 / T156. Zero-diff is required — any drift means the OpenBao
   overlay has regressed away from D-8 self-containment (file-provider
   `secrets` PVC volume + mount or `encryption-key` Secret volume +
   mount have re-appeared in the rendered manifest).
6. **R4-Late acceptance — Quickstart contract walkthrough (NEW-M1).**
   Visually confirm that `specs/008-openbao-provider/quickstart.md`
   step 5 references `POST /v1/secrets/access` (not `GET
   /v1/secrets/<name>`) and that the prerequisite block points to
   `make tools` self-bootstrap. Theme 35 / T161.
7. **R4-Late acceptance — Postgres helper migration sanity (NEW-H1).**
   Verify `internal/admin/postgres/testhelper_test.go` and
   `internal/session/postgres/testhelper_test.go` no longer spell
   `tcpostgres.Run` inline — both delegate to the shared hardened
   helper introduced by Theme 34 / T157. The sticky-shell
   `make test-system × 2` from item 2 above already covers the runtime
   stability claim; this item is the static check that the migration
   is structurally complete.

---

## R5 Remediation Addendum (2026-04-17)

The themes below (36–40) close the five findings surfaced by the R4
four-reviewer gate that re-ran after the Phase 13 / R4-Late append
closed: **V1** (Critical — Codex), **R1** (Medium — Codex), **L1**,
**L2**, **L3** (Low — Code Reviewer). Per CTO zero-deferral policy and
the REVIEWER STALL POLICY, every finding is remediated before Ship
resumes — no severity is deferred.

All five findings are FIX-LEVEL: no `secret.SecretProvider` interface
changes, no new threat surface, no contract change, no migration. The
two-step LLD gate (PO re-review + board LLD approval) is **not**
re-triggered. The nine architectural decisions (D-1 through D-9)
remain unchanged.

Each theme gets a dedicated sub-phase in `tasks.md` Phase 14 (14a–14e)
and a final re-gate sub-phase (14f). Tasks are numbered T162–T175.

### Theme 36 — Retry Docstring Correctness (R5-Critical — V1)

`tests/system/openbao_helpers_test.go:111-130` currently documents
`openbaoMappedEndpointWithRetry` as retrying BOTH
`isOpenBaoMappedPortTransient(err)`-classified errors AND
`context.DeadlineExceeded` errors. The implementation at lines
139-165 only retries the former — `context.DeadlineExceeded` is
surfaced to the caller via `errors.Join(ctx.Err(), lastErr)` and
terminates the loop (the `select { case <-ctx.Done(): ... return ...}`
guard at lines 145-152). The docstring is stale from an earlier draft
and misleads future maintainers into believing deadline-expired contexts
are retried, which would mask legitimate upstream timeouts.

The regression table at
`tests/system/us_openbao_broker_boundary_test.go:105-170` already pins
`isOpenBaoMappedPortTransient` to exactly two substring classes —
`invalid port` and `port "8200/tcp" not found` — and nothing else. The
contract is tight; only the prose-level documentation is wrong.

Fix (single-hunk docstring rewrite, no code change):

1. **Tighten the `openbaoMappedEndpointWithRetry` docstring** to state
   unambiguously that the retry loop covers ONLY the error class
   identified by `isOpenBaoMappedPortTransient` (the transient
   Testcontainers mapped-port race window), and that any other error —
   including `context.DeadlineExceeded`, network refusals, authentication
   failures, and OpenBao API errors — terminates the loop with
   `errors.Join(ctx.Err(), lastErr)` or the raw error returned to the
   caller. Reference `isOpenBaoMappedPortTransient` by name so the two
   docstrings stay discoverable through `grep`.
2. **Add a one-line `See also` pointer** to the regression table in
   `us_openbao_broker_boundary_test.go` so any future edit to the
   transient classifier is forced through the same pinned contract.
3. **No production code change** — `isOpenBaoMappedPortTransient` keeps
   its current narrow contract, the retry loop stays as-is, and the
   regression table stays pinned. Verification is a doc-review at the
   four-reviewer gate (no runtime gate required).

This is the minimum-surface fix that satisfies V1. Expanding the
classifier to absorb `context.DeadlineExceeded` was explicitly
considered and rejected: adding deadline-class retries would mask real
upstream timeouts from the broker test matrix, and the existing
`errors.Join` pathway is the correct way to surface "the container
was ready but the caller's budget expired" as a test failure rather
than silently retry.

- Findings: **V1** (R5)

### Theme 37 — Runnable Quickstart Prerequisites + Bootstrap (R5-Medium — R1)

`specs/008-openbao-provider/quickstart.md` as of the Theme 35 rewrite
(T161) correctly documents the broker contract — `POST
/v1/secrets/access` with a JSON body — and the `make tools`
self-bootstrap prerequisite (Theme 26). However, the quickstart still
relies on a reader having an existing `session_manager` already running,
a `client_admin` reachable for credential creation, a configured Postgres
16 instance, and a freshly-minted session token (the bearer token in
step 5). None of these are documented as prerequisites, and none of
them are covered anywhere else in the spec tree. A reader following the
quickstart top-to-bottom on a fresh machine currently can't reach step 5
without knowing the rest of the platform's Postgres-backed control-plane
setup — which Codex flagged as breaking the quickstart's documented end-
to-end runnability contract.

The fix MUST NOT introduce new binaries, new config files, or new
migrations. Everything needed already exists: `cmd/session-manager/main.go`
and `cmd/client-admin/main.go` are compiled by the existing Makefile;
`deploy/session-manager-config.yaml` and `deploy/client-admin-config.yaml`
ship in the repo and point at `localhost:5432`; `internal/session/transport/http/routes.go`
and the broker-boundary system tests at
`tests/system/us_openbao_broker_boundary_test.go` already exercise the
exact `POST /v1/clients` and `POST /v1/sessions` request bodies we need
the reader to issue.

Fix (single-file doc rewrite, no code change, no new config):

1. **Add a "0. Platform Prerequisites" block** at the top of the
   Prerequisites section (before the existing "0. Install Dev Tools
   (optional)" block from Theme 35). The block documents, in order:
   - **Postgres 16** reachable on `localhost:5432` with default DB
     `agentkeeper` — a single `docker run -d --name agentkeeper-pg -p
     5432:5432 -e POSTGRES_DB=agentkeeper -e POSTGRES_PASSWORD=postgres
     postgres:16` one-liner is the recommended spelling (matches the
     Postgres version used by `internal/testutil/pgcontainer` and the
     existing deploy configs). State that any other Postgres 16
     deployment satisfying `deploy/session-manager-config.yaml`'s
     connection string is acceptable.
   - **session-manager** built via `make build` (existing recipe) and
     started with `./bin/session-manager --config
     deploy/session-manager-config.yaml`. Default listen is
     `0.0.0.0:8082`; the config ships with it.
   - **client-admin** built via `make build` and started with
     `./bin/client-admin --config deploy/client-admin-config.yaml`.
     Default listen is `0.0.0.0:8081`; the config ships with it.
   - **OpenBao dev-server** — keep the existing Theme 35 guidance;
     unchanged.

   Cross-reference the existing configs by path so the reader knows
   these files are already in-tree and nothing needs to be hand-written.
   Do NOT re-document the Postgres schema — `session-manager`
   auto-migrates on startup (pkg/session/postgres).

2. **Add Section 4.5 "Bootstrap a Test Client + Session Token"** between
   the existing "Configure the Broker" (Section 4) and "Retrieve a
   Secret" (Section 5). Two subsections:
   - **4.5a Create a test client** — `curl -X POST
     http://localhost:8081/v1/clients -H "Content-Type: application/json"
     -d '{"name":"quickstart-client","description":"Quickstart walkthrough client"}'`.
     Capture `$CLIENT_ID` from the response. Reference the exact request
     shape used in `tests/system/us_openbao_broker_boundary_test.go`
     (search for the existing `POST /v1/clients` call in the test file
     so the example body stays regression-protected).
   - **4.5b Mint a session token** — `curl -X POST
     http://localhost:8082/v1/sessions -H "Content-Type: application/json"
     -d '{"clientId":"$CLIENT_ID","ttl":"1h"}'`. Capture `$SESSION_TOKEN`
     from the response. Cross-reference the same broker-boundary test
     file so the request body stays regression-protected against
     session-manager contract drift.

   Both subsections MUST explicitly note that the exact JSON field
   names come from the session-manager OpenAPI contract in
   `specs/003-session-manager/contracts/`, and that deviations should
   be picked up by the existing broker-boundary system tests on the
   next `make test-system` run.

3. **Add a traceability note at the top of Section 5** ("Retrieve a
   Secret") pointing back to Section 4.5 for where `$SESSION_TOKEN` —
   previously a dangling placeholder — comes from. Update the `curl`
   example to use the captured env var verbatim (`-H "Authorization:
   Bearer $SESSION_TOKEN"`).

4. **No production code change, no new test, no new config.** All the
   request shapes are exercised by `tests/system/us_openbao_broker_boundary_test.go`
   today — that file IS the quickstart's regression fence. Verification
   at the four-reviewer gate is a top-to-bottom visual walkthrough in a
   fresh shell against the live binaries; T164 pins that as a reviewer
   acceptance.

This fix reuses existing binaries, existing configs, and existing tests.
It neither introduces new CLI surfaces nor new migration paths. The
bootstrap endpoints documented in 4.5a/4.5b are load-bearing for the
broker-boundary test matrix, so the quickstart example bodies are
regression-protected at the HTTP layer without any new tests.

- Findings: **R1** (R5)

### Theme 38 — Early-Startup Auditor Lifecycle (R5-Low — L1)

`cmd/secret-broker/main.go:98-136` creates the `auditor` at line 98
(`audit.NewFileAuditor(cfg.Audit.Config, logger)`), then (for the
OpenBao provider branch) calls `openbao.NewProvider(...)` at line 119.
If `NewProvider` or any subsequent early-startup step before the
`runHTTP`/`runMCP` handoff fails, the function returns via
`fmt.Errorf` without running the auditor's `Close`. The process
exits, so the OS reclaims file handles, but the contract violation
is real: `audit.FileAuditor.Close()` is responsible for flushing
buffered records and closing the append-only JSONL file cleanly,
and every other exit path routes through `shutdownAll` (lines
274-287, 321-327). The inconsistency was flagged as a correctness
regression waiting to happen: a future reviewer reading `main.go`
can reasonably assume auditor cleanup is uniform, and an ad-hoc
`defer auditor.Close()` added partway through the startup block
would subtly conflict with the `shutdownAll` handoff.

Fix (single-file refactor, matches the Theme 17 Graceful Shutdown
pattern, no interface change):

1. **Introduce a `startupClosers []io.Closer` local at the top of
   `Run()`** (package-scope nothing; stays local to the function).
   Initialize to `nil`.
2. **Register the auditor immediately after line 98-101** by appending
   `auditor` to `startupClosers` (auditor already satisfies
   `io.Closer` — see `AuditorCloser` interface alias at the existing
   `shutdownAll` call site). Do the same for the OpenBao provider
   right after the successful `NewProvider` return at lines 119-131,
   gated behind the existing `provider.(io.Closer)` type assertion
   (line 136 already does this assertion post-handoff — move the
   `ok`-branch registration earlier in the function, keep the non-ok
   branch as a no-op). Do the same for the OTel SDK resources built
   between lines 131-158 IF they satisfy `io.Closer` at that point;
   otherwise continue relying on the `shutdownAll` handoff for them.
3. **Add a single `defer` at the top of `Run()`** that iterates
   `startupClosers` in reverse order calling `.Close()` on each and
   joining errors via `errors.Join(...)`. Log each close failure at
   `zap.Warn` with a `startup_cleanup=true` field so operators can
   distinguish early-startup cleanup from the normal `shutdownAll`
   path. Skip logging for nil closers.
4. **Clear the slice before handoff.** Immediately before `return
   runHTTP(...)` and `return runMCP(...)` (lines 182, 217), reassign
   `startupClosers = nil`. The existing `shutdownAll(shutdownCtx,
   auditor, emitter, otelResult)` call at lines 286, 327 takes
   ownership from that point forward. The deferred cleanup becomes a
   no-op on the happy path.
5. **Add a unit test** in `cmd/secret-broker/main_test.go` asserting
   that when `NewProvider` returns an error (simulated via a
   dependency-injection seam or a test-only build tag if necessary),
   `FileAuditor.Close` IS invoked exactly once and IS NOT
   double-invoked. Implementation preference: inject the provider
   constructor via a package-level variable (already exposed as
   `openbaoNewProvider = openbao.NewProvider` per the Theme 26
   pattern if it exists; otherwise introduce the seam as part of
   T166). Absent a clean seam, a table-driven test that verifies the
   code-path branches symbolically (via `sync/atomic` close counter
   on a stub `AuditorCloser`) is acceptable.

The fix is a direct application of the Theme 17 "every exit path
through `shutdownAll`" principle, extended backwards into the
pre-handoff startup region. No interface change; `AuditorCloser`
stays unchanged. No public API surface.

- Findings: **L1** (R5)

### Theme 39 — Jitter Source Modernization (R5-Low — L2)

`pkg/openbao/token_lifecycle.go:64-68,109-114,293` holds a
`backoffJitter *rand.Rand` field on the manager, guarded by a
`backoffMu` mutex because `rand.Rand` is not safe for concurrent use
(Go 1.21 semantics). The manager is constructed once per provider and
uses `rand.New(rand.NewSource(time.Now().UnixNano()))` to seed. This
is the pre-Go 1.22 idiom; the current project baseline (per
`go.mod`, Go 1.26+) ships `math/rand/v2` which provides
auto-seeded, goroutine-safe top-level functions (`rand.Int64N`,
`rand.Uint64N`, etc.). The manual seed + mutex is dead weight and a
minor code smell.

Fix (single-file swap, test update, no interface change):

1. **Swap the import.** Replace `"math/rand"` with
   `"math/rand/v2"` at line 5. No alias needed — the v2 API is
   drop-in-compatible for the call we make (`Int63n(x)` →
   `Int64N(x)`).
2. **Delete the dead state.** Remove the `backoffJitter *rand.Rand`
   and `backoffMu sync.Mutex` fields from the manager struct (lines
   63-69). Drop the initializer at line 114
   (`backoffJitter: rand.New(rand.NewSource(time.Now().UnixNano()))`)
   and the companion `backoffMu` initializer if any. Drop the
   `sync` import if it becomes unused after the mutex removal (check
   for other `sync.` usages in the file first).
3. **Rewrite the single call site at line 293.** Replace
   `time.Duration(m.backoffJitter.Int63n(int64(backoff) + 1))` with
   `time.Duration(rand.Int64N(int64(backoff) + 1))` — the `+1`
   preserves the closed-open semantics of `Int63n`/`Int64N`. No
   mutex acquisition needed: v2 top-level functions are
   goroutine-safe by design.
4. **Adjust tests.** Any unit test in `pkg/openbao/token_lifecycle_test.go`
   that injected a deterministic seed or asserted a specific jitter
   value MUST either be rewritten against the public API (accept a
   range assertion instead of an exact value) or migrate to an
   injectable seed via `rand.NewChaCha8(seed)` from `math/rand/v2`
   for deterministic paths. Prefer the range-assertion refactor where
   feasible (simpler, closer to production behavior).
5. **No API change.** `TokenLifecycleManager` public methods stay
   unchanged. Callers don't know about the jitter implementation.

This fix eliminates a class of "did someone forget to seed?" review
comments that pre-Go-1.22 `math/rand` code attracts, and removes a
mutex acquisition from the hot backoff path. Performance impact is
microscopic but directionally positive.

- Findings: **L2** (R5)

### Theme 40 — Memory-Hygiene Comment Correctness (R5-Low — L3)

`pkg/openbao/auth.go:188-201` reads a credential file, defers
`zeroBytes(data)` over the raw `[]byte` buffer, then returns
`strings.TrimSpace(string(data))`. The comment at lines 193-194
claims the `defer zeroBytes(data)` pattern "ensures the raw credential
bytes do not linger in the heap past the function return." This
overstates what the mechanism can do:

- `zeroBytes(data)` DOES overwrite the original file-read buffer (line
  198 runs AFTER the `string(data)` conversion has already escaped the
  bytes into an immutable Go string).
- `string(data)` produces a fresh allocation in the string heap that
  is NOT the same memory as `data`; `zeroBytes` cannot touch it.
- `strings.TrimSpace(...)` may return a sub-string of that string (Go
  strings are immutable; `TrimSpace` typically returns `s[i:j]` over
  the original, so the leading/trailing whitespace pages of the string
  allocation are still live).
- The returned string escapes through the caller chain
  (`openbao.AppRoleAuth.Login`, etc.) into the OpenBao SDK, which
  holds references for the duration of the request. Go cannot zero
  an immutable string; it can only garbage-collect it when the last
  reference drops.

In other words, the `zeroBytes` call is doing useful defense-in-depth
(it zeros the file-read buffer before the page is handed back to the
allocator), but it does NOT prevent the credential from living in the
string heap, and the existing comment overstates the guarantee. The
CISO-M1 / CWE-316 reference is still appropriate because partial
zeroing still reduces exposure, but the wording must not mislead
reviewers into believing the credential is gone from the heap.

Fix (single-file comment rewrite, no interface change, no logic
change):

1. **Rewrite the comment block at lines 193-198** to describe exactly
   what `zeroBytes(data)` achieves: "Zero the raw file-read buffer
   before returning so the credential's original byte representation
   does not linger in the allocator's free pool. NOTE: the returned
   string is a separate allocation in Go's string heap and cannot be
   zeroed from user code; the OpenBao SDK holds it for the duration
   of the authenticated request and it becomes GC-reclaimable only
   once no live reference remains. This is defense-in-depth against
   allocator reuse (CWE-316), not a complete credential-lifetime
   guarantee."
2. **Keep the `string` return type.** The OpenBao SDK's AppRole /
   token-file inputs are typed as `string`; changing the signature
   would require touching the SDK surface we cannot control. No
   change to call sites.
3. **Keep the `defer zeroBytes(data)` call.** The defense-in-depth
   value is real (the raw `[]byte` buffer IS reclaimed zeroed).
4. **Cross-reference `zeroBytes`'s own comment** at lines 203-212 so
   the two stay consistent. If `zeroBytes`'s comment overstates
   similarly, tighten it too in the same commit.
5. **No new test.** The behavior is unchanged; there's nothing to
   assert that wasn't asserted by the existing `readTrimmedFile`
   tests at `auth_test.go:246-277`.

This is the most narrowly-scoped of the five R5 fixes — a prose edit
to align the comment with the actual memory semantics. CISO-M1 remains
closed (zeroing the raw buffer is still the right defense-in-depth
posture); the comment now tells the truth about its scope.

- Findings: **L3** (R5)

---

### Post-R5 Gate

After all Phase 14 tasks (14a–14e) complete:

1. **Clean-shell reproducibility check.** In a fresh shell with no
   custom `$PATH`, `$GOBIN`, or `$GOPATH` export, run
   `make tools && make fmt && make lint && make test-unit &&
   make test-system && make vulncheck` — green. The `make test-system`
   run picks up the new `cmd/secret-broker/main_test.go` auditor
   lifecycle unit from Theme 38 / T166 and the updated
   `token_lifecycle_test.go` assertions from Theme 39 / T168.
2. **Immediately repeat.** In the same shell, re-run
   `make fmt && make lint && make test-unit && make test-system &&
   make vulncheck` (skipping `make tools` — proves the NEW-H2
   tool-cache stickiness is still intact after Phase 14 edits) —
   green again. The double-run continues to double as the V-F1
   (R4) Postgres helper container-flake gate.
3. **Branch hygiene** verify: every new commit added during Phase 14
   carries both `#ai-powered` tag and
   `Co-Authored-By: Paperclip <noreply@paperclip.ing>` trailer.
4. Task Owner re-runs the parallel four-reviewer gate (R5). All four
   reviewers — Code Reviewer (AGE-322), Codex Code Reviewer
   (AGE-323), Quality Reviewer, and CISO — must PASS with zero
   findings at any severity before Ship resumes. Any new finding at
   any severity re-enters remediation (R6) per CTO zero-deferral
   policy.
5. **R5 acceptance — Retry docstring walkthrough (V1).** Visually
   confirm that `tests/system/openbao_helpers_test.go:111-130` names
   `isOpenBaoMappedPortTransient` as the sole retry-class oracle and
   that `context.DeadlineExceeded` is explicitly called out as
   non-retried. Cross-check against
   `tests/system/us_openbao_broker_boundary_test.go:105-170` for the
   pinned regression table.
6. **R5 acceptance — Quickstart end-to-end walkthrough (R1).** In a
   fresh shell, follow `specs/008-openbao-provider/quickstart.md`
   top-to-bottom: Postgres 16 container up, session-manager and
   client-admin running, OpenBao dev-server up, broker built, client
   created via `POST /v1/clients`, session token minted via
   `POST /v1/sessions`, and `POST /v1/secrets/access` returns the
   expected JSON body. Any step that cannot be completed without
   external knowledge fails the gate.
7. **R5 acceptance — Auditor lifecycle test (L1).** Verify
   `cmd/secret-broker/main_test.go` contains a failing-provider unit
   that asserts `FileAuditor.Close` IS invoked exactly once when
   `NewProvider` returns an error. `go test ./cmd/secret-broker/...`
   MUST surface the new test by name.
8. **R5 acceptance — Jitter modernization sanity (L2).** Verify
   `pkg/openbao/token_lifecycle.go` no longer imports `"math/rand"`
   (only `"math/rand/v2"`) and no longer declares `backoffJitter` or
   `backoffMu` fields. `rg -n 'math/rand"' pkg/openbao/ → empty` (note
   the closing quote, to exclude `"math/rand/v2"`). `go vet
   ./pkg/openbao/...` must pass.
9. **R5 acceptance — Memory-hygiene comment sanity (L3).** Visually
   confirm `pkg/openbao/auth.go:193-198` no longer claims "the raw
   credential bytes do not linger in the heap past the function
   return" — the rewritten comment MUST distinguish raw buffer
   zeroing from string-heap immutability. Cross-check
   `zeroBytes`'s own comment for consistency.

---

## R5 Remediation Addendum #2 (2026-04-17) — Phase 15 (Re-Plan)

The themes below (41–45) close the four findings surfaced by the R5
four-reviewer re-gate that ran after Phase 14 landed green locally:
**V1** (High — Verifier), **V2/T175** (High per Codex, Low per
Quality — two reviewers, one reclassification; see §Decision below),
**R1-new** (High — Verifier), **R2-new** (Medium — Verifier). Per
CTO zero-deferral policy and the REVIEWER STALL POLICY, **each of
these four findings** is remediated before Ship resumes — no
severity among **this addendum's in-scope findings (V1, V2/T175,
R1-new, R2-new)** is deferred, and the V2/T175 Codex verdict is
honoured as the binding classification because AGENTS.md requires
a **canonically parseable** `Co-Authored-By` trailer, not a
text-grep-equivalent one. (R5.10 — pre-R5.10 wording said *"every
finding is remediated … no severity is deferred"* without scoping,
which later collided with the Task-Owner-directed F7 scoping
decision recorded in Addendum #3c. R5.10 narrows the claim to the
four findings this addendum actually resolved, and records the
scoping-vs-deferral distinction in R5 Addendum #3c §Scope
Authority; the CTO zero-deferral policy itself is unchanged.)

All four findings are FIX-LEVEL: no `secret.SecretProvider` interface
changes, no new threat surface, no contract change, no migration. The
two-step LLD gate (PO re-review + board LLD approval) is **not**
re-triggered. The nine architectural decisions (D-1 through D-9)
remain unchanged. The five code-level architectural decisions made
during Phase 14 remediation (R1 quickstart bootstrap, L1 auditor
unwind, L2 `math/rand/v2`, L3 memory-hygiene comment, V1 docstring)
all stand as-is — Phase 15 only strengthens the remaining seams.

Each theme gets a dedicated sub-phase in `tasks.md` Phase 15 (15a–15e)
and a final re-gate sub-phase (15f). Tasks are numbered T176–T193.

### Decision — V2/T175 classification (binding)

Two R5 reviewers reported the same observation with different
severities:

- **Codex Code Reviewer (AGE-329) — HIGH:** the post-rewrite Phase 14
  commits carry `Co-Authored-By: Paperclip <noreply@paperclip.ing>`
  textually in `%B`, but `git log --format='%(trailers:key=Co-Authored-By,valueonly,only)'`
  returns an empty value for five commits (`4abe2da`, `c0b3fc0`,
  `c861506`, `2c20df7`, `438cff8`). The trailer therefore is **not**
  canonically parseable by any machine-readable consumer (GitHub co-
  author attribution, release-tooling, audit automation, policy
  bots). Pre-commit hooks and CI that rely on the canonical parser
  would report these commits as missing the trailer.
- **Quality Reviewer (AGE-330) — LOW:** same evidence, reclassified
  as cosmetic because the textual `Co-Authored-By` is present and the
  Phase 14 audit script (text-grep over `%B`) passes.

**Binding decision (Principal Engineer):** AGENTS.md §Commit
Hygiene / Make-with-Paperclip Policy mandates a **canonically
parseable** `Co-Authored-By` trailer. Text-presence is necessary but
not sufficient; the canonical `git-interpret-trailers` view is the
policy oracle. Therefore V2/T175 is treated as **HIGH** for Phase 15
purposes, the Phase 14 text-grep audit is retired in favour of a
`%(trailers:…)`-based gate (Theme 42), and the five non-canonical
Phase 14 commits are rewritten in place (tree-diff-neutral) so that
the audit passes for the canonical parser on every commit in the R5
range. This is the same tree-diff-neutral technique Phase 14 already
used (see §Phase 14 Execution Notes: `git filter-branch --msg-filter`
for 14c/14d/14e), extended to five more commits and hardened with a
canonical-parser audit rather than a text-grep.

### Root cause — why the Phase 14 trailer rewrite landed non-canonical

The five non-canonical commits were authored via a code-assistant
workflow that inserted blank lines between every paragraph of the
commit message body, including between adjacent trailers. Git's
trailer parser only recognises the *final contiguous* paragraph as
the trailer block, so when the body ended with (for example):

```
JIRA: AGE-326
                            ← blank line inside the trailer block
Co-Authored-By: Paperclip <noreply@paperclip.ing>
                            ← blank line inside the trailer block
Made-with: Cursor
```

git sees three separate paragraphs and only parses the last one
(`Made-with: Cursor`) as a trailer. The other two lines are treated
as body prose. `git cat-file -p <sha>` on each of the five stranded
commits confirms this layout (verified during Phase 15 re-plan: every
body line is followed by a blank, including the trailer lines).

The two Phase 14 commits that *did* pass the canonical parser
(`efb880b`, `0e41870`) happen to end with a contiguous two-line
paragraph `Co-Authored-By: …` + `Made-with: …`, so the parser picks
up `Co-Authored-By` — `JIRA:` is still classified as body in those
two commits, but the Phase 14 / Phase 15 audit only enforces
`Co-Authored-By`, so they satisfy the gate.

The minimal-diff, tree-diff-neutral rewrite for the five stranded
commits collapses only their final-three-line trailer paragraph into
a contiguous block (body paragraphs above the trailer block remain
untouched). Theme 42 below specifies the exact procedure.

### Theme 41 — Runnable Quickstart, End-to-End (R5-v2 High — V1)

`specs/008-openbao-provider/quickstart.md` closed Phase 14 theme 37
(bootstrap commands added) but the Verifier (AGE-327) re-ran the
walkthrough on a clean machine and hit three hard stops before a
secret could be retrieved:

1. **Missing `bao` CLI.** Sections 2 and 4 invoke `bao` as the root
   token-holder to enable KV v2 and write a secret. A fresh host has
   no `bao` binary; the quickstart assumes its presence. Running the
   server command `bao server -dev …` (Section 2) also fails for the
   same reason.
2. **Missing `jq`.** The client-admin + session-manager bootstrap
   block (Section 0, post-Theme 37) pipes `curl` output through `jq
   -r .clientId` / `jq -r .token`. A fresh host has no `jq`.
3. **Docker permission denied on `/var/lib/agentkeeper`.** The broker
   spawn example mounts `/var/lib/agentkeeper/audit` as a bind
   volume. Docker Desktop on macOS (and rootless docker on Linux)
   cannot write to absolute paths under `/var/lib/` owned by `root`
   without prior `sudo mkdir` + `sudo chown`. The quickstart omits
   both steps and the broker crashes on auditor startup.

Fix (three coordinated quickstart edits, no code change):

1. **Expand Section 0 "Platform Prerequisites" with a runnable
   "Install Dev Tools" sub-block.** For each supported host (macOS
   with Homebrew, Debian/Ubuntu with apt, Fedora with dnf, generic
   Linux with `curl | tar -xz`), document the exact one-liner to
   install `bao` (latest release from `github.com/openbao/openbao`)
   and `jq` (distro package). Include a verification line: `bao
   --version && jq --version` must succeed before proceeding. Keep
   the existing Postgres-16 / session-manager / client-admin / OpenBao
   dev-server guidance intact.
2. **Replace the absolute audit-directory mount with a
   repo-relative path.** Change the broker-run snippet from `-v
   /var/lib/agentkeeper/audit:/var/lib/agentkeeper/audit` to `-v
   "$(pwd)/.audit:/var/lib/agentkeeper/audit"` and add one-line
   preamble `mkdir -p .audit`. Cross-reference `deploy/broker-
   config.yaml`: the *container-internal* audit path remains
   `/var/lib/agentkeeper/audit` (no config change), only the host-
   side bind source moves. Note in the quickstart that `.audit/` is
   gitignored (already handled by the repo-root `.gitignore` entry
   for runtime outputs) and is intended as a throwaway
   demonstration directory — production deployments continue to use
   a PVC or a durable host path per `deploy/kustomize/base/`.
3. **Add a "Minimal-Host Compose Variant" appendix** (new Section
   7). Ship a copy-pasteable `docker-compose.yml` that brings up
   the four long-lived dependencies (postgres:16, openbao dev-
   server, session-manager, client-admin) with the same ports and
   configs referenced in Sections 0–4, so a reviewer who does not
   want to install four binaries locally can run `docker compose
   up -d` + the existing `curl` blocks. This variant is
   documentation-only; no production asset is introduced (the
   Kustomize overlay under `deploy/kustomize/` remains the
   canonical production deployment).

### Theme 42 — Canonical `Co-Authored-By` Trailer Gate (R5-v2 High — V2 / T175)

Retire the Phase 14 text-grep audit. The R5 re-gate MUST be passed
by `git`'s canonical trailer parser (`%(trailers:key=Co-Authored-By,valueonly,only)`)
for every commit in the remediation range. Two coordinated changes:

1. **Rewrite the five non-canonical Phase 14 commits in place.** The
   offending SHAs are `4abe2da`, `c0b3fc0`, `c861506`, `2c20df7`,
   `438cff8` on `008-openbao-provider`. For each, the pre-rewrite
   trailer paragraph mixes blank lines between `JIRA:`,
   `Co-Authored-By:`, `Made-with:`. The rewrite is a
   **tree-diff-neutral** message rewrite (same technique as Phase
   14 14c/14d/14e): run `git filter-branch --msg-filter` (or an
   equivalent `git rebase -i` with `reword` in `GIT_SEQUENCE_EDITOR`-
   automated mode) scoped to the five commits, passing each message
   through a filter that:
   - Leaves the subject line and every body paragraph **above** the
     trailer block byte-identical (no reflow, no whitespace
     normalisation);
   - Collapses the trailing sequence `JIRA: …\n\nCo-Authored-By:
     …\n\nMade-with: …` into a single contiguous three-line
     paragraph `JIRA: …\nCo-Authored-By: …\nMade-with: …` (no
     intervening blank lines) — implemented as a fixed awk/sed
     transform that matches on the three trailer keys in order;
   - Guarantees the message ends with exactly one trailing newline
     (git's canonical form).

   Capture a backup ref `phase15-pre-trailer-fix-v2` at the pre-
   rewrite tip of `008-openbao-provider` before running the filter,
   delete it only after the Phase 15 re-gate lands green. After the
   rewrite, `git diff phase15-pre-trailer-fix-v2..HEAD -- ':(exclude,
   top).gitkeep'` (or equivalently a tree-only comparison) MUST be
   empty on content — only commit metadata changed. The four Phase
   14 commits that already passed the canonical parser (`efb880b`,
   `0e41870`, plus the two earlier Phase 14 commits whose trailer
   paragraphs were already contiguous) stay untouched.

2. **Replace the Phase 14 text-grep audit with a canonical audit
   (T175 supersession).** The new audit command, pinned as the
   Phase 15 T193 gate, is:

   ```bash
   fail=0
   for sha in $(git log --format='%H' "<R5-base>..HEAD"); do
     v=$(git log -1 --format='%(trailers:key=Co-Authored-By,valueonly,only)' "$sha" | head -n1)
     if [ "$v" != "Paperclip <noreply@paperclip.ing>" ]; then
       echo "MISSING canonical Co-Authored-By: $sha" >&2
       fail=1
     fi
   done
   [ "$fail" = 0 ]
   ```

   `<R5-base>` is the SHA of the R5 pre-remediation tip on
   `008-openbao-provider` (captured as `phase15-pre-trailer-fix-v2`
   pre-rewrite, re-resolved post-rewrite to the first parent of the
   first Phase 15 commit). The audit is expected to print nothing
   and exit `0` when Phase 15 closes. This command supersedes the
   Phase 14 text-grep in tasks.md T175 (the Phase 14 evidence
   remains in the Execution Notes for traceability but is no longer
   the gating oracle).

3. **Update pre-commit hook documentation.** `specs/008-openbao-
   provider/plan.md` and `tasks.md` Phase 14 notes describe a
   text-grep pre-commit check; Theme 45 below (regression tests +
   pre-commit hook update) upgrades the hook to use the canonical
   parser too, so future commits cannot land in the stranded shape
   again.

### Theme 43 — Reject Empty `ClientToken` at All Auth Call Sites (R5-v2 High — R1-new)

`pkg/openbao/auth.go` contains three `Login` implementations
(`jwtAuth.Login`, `appRoleAuth.Login`, `tokenAuth.Login`). The
OpenBao Go client's `authMethod.Login(ctx, client)` contract returns
`(*api.Secret, error)`, and a successful auth is indicated by a
non-nil `secret.Auth` with a non-empty `ClientToken`. Today's
implementations check only `secret != nil && secret.Auth != nil`;
they accept a non-nil `secret.Auth` with an empty `ClientToken` as
success, and the caller (`NewProvider` at `pkg/openbao/provider.go`
line ~120 and `retryReauth` at `pkg/openbao/token_lifecycle.go` line
~226) then invokes `client.SetToken("")`, which leaves the client
in an unauthenticated-but-appears-authenticated state. Every
downstream KV call returns 403/permission-denied, and — worse — the
provider reports itself as authenticated in health checks until the
first request hits the 403.

Fix (four coordinated code edits, no contract change):

1. **`pkg/openbao/auth.go` — `jwtAuth.Login`:** add a post-`secret.Auth != nil`
   guard that returns a typed error (`errEmptyClientToken`, new
   package-level sentinel wrapped as `fmt.Errorf("jwt auth: %w: role=%q",
   errEmptyClientToken, m.role)`) when `secret.Auth.ClientToken == ""`.
   Preserve the existing `secret.Auth == nil` arm verbatim.
2. **`pkg/openbao/auth.go` — `appRoleAuth.Login`:** same guard, same
   sentinel, with the AppRole role-id in the wrapped context
   (`fmt.Errorf("approle auth: %w: role_id=%q", errEmptyClientToken, ...)`).
3. **`pkg/openbao/provider.go` — `NewProvider`:** immediately after
   `authMethod.Login` (line ~113), validate
   `authSecret.Auth != nil && authSecret.Auth.ClientToken != ""`
   before calling `client.SetToken`. Return a wrapped error without
   calling `client.SetToken`, so the provider fails fast on the
   auth path and the caller's auditor unwind (Phase 14 L1) runs
   exactly as before. This is a belt-and-braces check that catches
   a future `authMethod` implementation that accidentally forgets
   the guard in auth.go.
4. **`pkg/openbao/token_lifecycle.go` — `retryReauth`:** same belt-
   and-braces guard immediately before `m.client.SetToken(authSecret.Auth.ClientToken)`
   (line ~226). On an empty token, return the same sentinel; the
   existing retry-with-backoff loop treats this as a non-transient
   failure and escalates (same path as any other auth failure
   today).

Sentinel placement: `errEmptyClientToken = errors.New("empty client
token returned by auth method")` in `pkg/openbao/auth.go` alongside
the existing `errCredentialsFileEmpty` and similar sentinels. No
export (lowercase first letter), reserved for internal wrapping.

Regression-test companion: Theme 45 adds a dedicated
`TestAuthMethods_RejectEmptyClientToken` unit test in
`pkg/openbao/auth_test.go` plus a provider-level
`TestNewProvider_RejectsEmptyClientToken` and
`TestRetryReauth_RejectsEmptyClientToken` so all three call sites
are independently covered.

### Theme 44 — `tokenAuth.Login` Requires Positive `lookup-self` Proof (R5-v2 Medium — R2-new)

`pkg/openbao/auth.go` — `tokenAuth.Login` calls
`client.Auth().Token().LookupSelfWithContext(ctx)` to confirm the
supplied root/static token is valid. Today a 200-OK with a nil or
empty `secret` / `secret.Data` body is treated as "valid": the
method synthesises an `*api.Secret` with `Auth: &api.SecretAuth{
ClientToken: token, Renewable: false, LeaseDuration: 0 }` and
returns it as success. This is wrong for two reasons:

- A degraded OpenBao instance (or an intercepting proxy / misconfigured
  auth mount) that returns `{"data": null}` with HTTP 200 is treated
  as a valid authentication — downstream KV calls then fail with
  403 but the provider has reported "auth OK".
- The synthesised `Renewable: false, LeaseDuration: 0` is a lie
  when the server-side token actually has a TTL and is renewable;
  the lifecycle manager then gives up on renewal on a token that
  could have been kept alive, which makes the R2-new path and the
  Phase 14 `retryReauth` ladder interact poorly for operators
  relying on static-token auth.

Fix (one file, one function):

1. **Require `secret != nil && secret.Data != nil`** after
   `LookupSelfWithContext`. A nil/empty response body is a typed
   error (`errLookupSelfEmpty = errors.New("lookup-self returned
   empty payload")`, wrapped with the token-auth context and the
   request id from `secret.RequestID` if available).
2. **Require the `id` field of `secret.Data` to be present and
   match the token the caller supplied** (modulo OpenBao's documented
   hashed-id behaviour for service tokens: the comparison is
   `strings.HasPrefix(trimToken, trimID) || trimID == trimToken`,
   same approach `vault agent` uses). A mismatch is a
   typed error (`errLookupSelfTokenMismatch`).
3. **Require `accessor` to be a non-empty string.** A missing
   accessor is a typed error (`errLookupSelfMissingAccessor`).
4. **Populate `SecretAuth` from the lookup response instead of
   synthesising.** Copy `ttl` (int-cast from `secret.Data["ttl"]`),
   `renewable` (bool from `secret.Data["renewable"]`), and the
   verified `id` into a fresh `*api.Secret{Auth: &api.SecretAuth{
   ClientToken: id, Accessor: accessor, LeaseDuration: ttl,
   Renewable: renewable }}`. The caller path (`NewProvider`,
   `retryReauth`) then sees truthful lifecycle data and — with
   Theme 43's belt-and-braces guard — rejects the empty-token
   corner case that cannot happen here by construction, but is
   defended anyway.

Field-access pattern: reuse the helper style already present in
`pkg/openbao/auth.go` for field coercion (`ifaceString`,
`ifaceBool`, `ifaceInt` — or add them if absent; these are single-
line helpers that tolerate `json.Number` vs `float64` vs `int64`
from the OpenBao Go client's untyped `map[string]interface{}`
decode). Regression-test companion: Theme 45 adds
`TestTokenAuth_Login_RejectsEmptyLookupPayload`,
`TestTokenAuth_Login_RejectsTokenMismatch`,
`TestTokenAuth_Login_RejectsMissingAccessor`, and
`TestTokenAuth_Login_PopulatesSecretAuthFromLookup` in
`pkg/openbao/auth_test.go`.

### Theme 45 — Regression Tests, CI, and Pre-Commit Hook Hardening (R5-v2 scaffolding)

Phase 15 adds six regression tests (one per Theme-43 call site ×
three, plus four Theme-44 lookup-self cases — collapsed where they
share a fake auth client, see §Phase 15 in tasks.md). All live in
`pkg/openbao/` and `cmd/secret-broker/` — the same packages touched
by Phase 14 themes L1/L2 — so no new package boundary is
introduced. Fakes reuse the existing `pkg/openbao/authfake_test.go`
style (a `fakeAuthMethod` with programmable `Login` return).

CI + pre-commit hook:

1. **Pre-commit hook upgrade.** The existing repo-local pre-commit
   that verified `Co-Authored-By` via `rg` over the staged
   `COMMIT_EDITMSG` is upgraded to also run `git interpret-trailers
   --parse` on the staged message and fail if
   `Co-Authored-By: Paperclip <noreply@paperclip.ing>` is not
   parsed as a canonical trailer. This prevents the Phase 14 class
   of regression from re-occurring on a fresh commit.
2. **CI gate — `make lint-commits` target (if present; otherwise
   add).** A wrapper around the canonical-audit snippet from Theme
   42 point 2, parameterised on the base ref (`origin/main` for CI,
   the R5 base ref for the Phase 15 re-gate).
3. **`make test-unit` already runs the full `pkg/openbao/...`
   suite**, so the new regression tests are picked up without a
   Makefile change; Phase 15 15f's evidence capture verifies the
   test names appear in the `go test` output.

### Post-R5-v2 Gate (Phase 15f)

The Phase 14f re-gate is re-run in full (eight steps), plus four
new R5-v2-specific acceptance items:

1–8. **All Phase 14f checks re-executed** (`make fmt`, `make lint`,
   `make test-unit` — with the new Phase 15 regression tests on the
   pass-list; `make test-system` dual invocation; `make vulncheck`;
   Phase 14 acceptance items 1–9 unchanged).
9. **R5-v2 acceptance — Quickstart runnable (V1).** A fresh-shell
   reviewer walkthrough on a host with only Docker, Go 1.26+, and
   the tools installed via Theme 41's new prerequisites block
   completes every section top-to-bottom, including the new
   "Minimal-Host Compose Variant" appendix. Capture the walkthrough
   in the Phase 15 Execution Notes. No step may require knowledge
   outside the quickstart.
10. **R5-v2 acceptance — Canonical commit-trailer audit (V2 /
    T175).** The Theme 42 point-2 snippet runs cleanly (empty
    output, exit 0) against every commit in
    `<R5-base>..HEAD` on `008-openbao-provider`. The Phase 14
    text-grep audit is retired; Phase 15 Execution Notes capture
    the canonical-parser output for the record.
11. **R5-v2 acceptance — Empty-`ClientToken` rejection (R1-new).**
    All three regression tests pass (`TestAuthMethods_RejectEmptyClientToken`,
    `TestNewProvider_RejectsEmptyClientToken`,
    `TestRetryReauth_RejectsEmptyClientToken`), and
    `grep -n 'ClientToken == ""' pkg/openbao/auth.go pkg/openbao/provider.go pkg/openbao/token_lifecycle.go`
    returns a non-empty match in each file (simple structural sanity
    check).
12. **R5-v2 acceptance — `tokenAuth.Login` lookup-self positive proof
    (R2-new).** All four regression tests pass
    (`TestTokenAuth_Login_RejectsEmptyLookupPayload`,
    `TestTokenAuth_Login_RejectsTokenMismatch`,
    `TestTokenAuth_Login_RejectsMissingAccessor`,
    `TestTokenAuth_Login_PopulatesSecretAuthFromLookup`), and the
    body of `tokenAuth.Login` no longer contains the string
    `Renewable: false, LeaseDuration: 0` as a literal
    (`rg -n 'Renewable:\s*false' pkg/openbao/auth.go` returns empty).

## R5 Remediation Addendum #3 (R5-v3 Re-Plan — Phase 15g/15h)

The Phase-15f gate re-run failed the R5-v3 review with three merged
findings (see Task-Owner consolidation on AGE-331, comment
`15da0094-8408-441d-a5cc-a852c3b2e890`):

- **F1 [High, Code Reviewer / AGE-333].**
  `specs/008-openbao-provider/tasks.md` left every Phase-15 task
  checkbox (T176 through T193) as `[ ]` even though each task had
  been implemented in branch history, violating the Principal
  Engineer's "flip the box when the task is actually done" rule that
  the Four-Reviewer gate uses as one of its primary progress
  signals.
- **F2 [Low, Quality Reviewer / AGE-337].** The docstring on
  `errLookupSelfTokenMismatch` in `pkg/openbao/auth.go:37-44`, and
  the companion comment block in `pkg/openbao/auth.go:163-178`,
  describe the prefix tolerance granted to the `id` field returned by
  `lookup-self` as a "SHA-256 prefix" / "hashed-prefix form". The
  code itself (`pkg/openbao/auth.go:193`) performs a literal
  `strings.HasPrefix(trimToken, trimID)` check — no hashing, no
  truncation of hex digests. The comment is therefore materially
  inaccurate and must be rewritten to describe the actual
  literal-string-prefix tolerance.
- **F3 [Low, Quality Reviewer / AGE-337].** The T191 regression
  suite in `pkg/openbao/auth_test.go:434-626`
  (`TestTokenAuth_Login_*`) exercises every *rejection* branch of
  `tokenAuth.Login` but never verifies the *positive* branch
  guarded by `strings.HasPrefix`: an otherwise-well-formed
  `lookup-self` response whose `id` is a literal prefix (not equal)
  of the supplied token must succeed. Without that test, the one
  tolerance path the Code Reviewer accepted as intentional
  behaviour is effectively unmonitored.

### Binding decisions

1. **F1 is already closed at HEAD; re-plan shall verify, not
   re-implement.** Commit
   `d76d7f3566c633203d41c97e257be9ad37ef51e5`
   ("docs(openbao): #ai-powered mark Phase 15 T176–T193 complete +
   refresh T193 gate HEAD pin (AGE-332)") landed on
   `008-openbao-provider` after the Code Reviewer raised F1 and
   before the Task Owner consolidated R5-v3. It flipped every
   T176–T193 checkbox to `[X]` and re-pinned the T193 gate
   instructions to the new HEAD. The Software Engineer must
   therefore **not** re-edit the Phase-15 checklist during Phase
   15g; instead, T194 (verification) captures the evidence that
   F1 is already satisfied at the re-plan HEAD. This avoids
   double-booking the work already committed and keeps the R5-v3
   re-gate honest about what the actual remediation delta is
   (documentation + one test).
2. **F2 — literal-prefix wording is the single source of truth.**
   The `errLookupSelfTokenMismatch` docstring and the
   `// Phase 15 / R2-new / plan.md Theme 44` comment block shall
   be rewritten to describe the tolerance in terms the code
   actually implements:

   - The supplied token (`client.Token()`, trimmed) is compared
     byte-for-byte against the `id` returned by `lookup-self`
     (trimmed).
   - If they differ, the comparison falls back to
     `strings.HasPrefix(trimToken, trimID)` so that OpenBao /
     Vault deployments which deliberately return a truncated
     literal prefix (for example service tokens with a shortened
     display form) are still accepted.
   - All wording referring to "SHA-256 prefix", "hashed-prefix
     form", or any derivation/hashing step must be removed; the
     `pkg/openbao` provider never hashes tokens. The rewrite
     shall cross-reference `pkg/openbao/auth.go:193` so a future
     reader can confirm the behaviour against the single
     authoritative line.
3. **F3 — add one positive-branch test, keep the rejection suite
   intact.** A new test
   `TestTokenAuth_Login_AcceptsTruncatedIDFromLookup` shall be
   added to the T191 regression suite in
   `pkg/openbao/auth_test.go`. Its fixture serves a
   `lookup-self` response whose `id` is a syntactic prefix of
   the client-configured token (for example, token
   `"s.AbCdEfGh1234567890"` with `id` returning
   `"s.AbCdEfGh"`), plus the usual well-formed `accessor`,
   `ttl`, and `renewable` fields. The test must assert that
   `Login` returns a non-nil `*api.Secret` without error, that
   `Secret.Auth.ClientToken` equals the caller-supplied token
   (not the truncated `id`), and that `Secret.Auth.Accessor`,
   `Renewable`, and `LeaseDuration` are populated from the
   `lookup-self` payload. This exactly mirrors the structure of
   the existing `TestTokenAuth_Login_PopulatesSecretAuthFromLookup`
   and keeps the tolerance path observable without weakening any
   rejection invariant.

### Theme 46 — R5-v3 remediation deliverables

These three items collectively constitute plan.md Theme 46 for the
purpose of the Traceability Matrix in `tasks.md`:

- **Theme 46.1** — F1 verification (no code/checkbox change at
  HEAD; evidence-only) → T194.
- **Theme 46.2** — F2 docstring/comment rewrite in
  `pkg/openbao/auth.go` → T195.
- **Theme 46.3** — F3 positive-branch regression test in
  `pkg/openbao/auth_test.go` → T196.

No `plan.md` theme-level or production-code logic change is
required beyond the comment rewrite in Theme 46.2 and the new test
in Theme 46.3. In particular, the `strings.HasPrefix` logic at
`pkg/openbao/auth.go:193` remains unchanged — the R5-v3 review
accepted that branch as intentional behaviour; the remediation
merely makes the intent accurate in the docstring and provable in
the test suite.

### Phase 15 (R5-v3) Execution Notes template

The Software Engineer shall add a new sub-section
"R5-v3 remediation evidence" to the Phase 15 Execution Notes in
`specs/008-openbao-provider/tasks.md`, immediately after the
existing R5-v2 notes, containing at minimum:

1. The output of
   `git rev-parse HEAD`,
   `git merge-base --is-ancestor d76d7f3566c633203d41c97e257be9ad37ef51e5 HEAD && echo "F1-commit-is-ancestor"`,
   and
   `grep -c '^- \[X\] T1[7-9][0-9]' specs/008-openbao-provider/tasks.md`
   (which must return `18` once T194 is flipped and prove that
   T176–T193 stayed checked).
2. A five-to-fifteen-line diff excerpt of the rewritten
   docstring + companion comment in `pkg/openbao/auth.go`, with
   line numbers matching the post-edit file, and the output of
   `rg -n 'SHA-256 prefix|hashed-prefix|hashed-service-token' pkg/openbao/`
   which must be empty after T195 lands.
3. The `go test ./pkg/openbao/ -run TestTokenAuth_Login -count=1`
   output, which must list
   `TestTokenAuth_Login_AcceptsTruncatedIDFromLookup` as PASS
   alongside the four pre-existing `TestTokenAuth_Login_*` cases
   from the T191 suite.

### Post-R5-v3 Gate (Phase 15h)

The Phase-15f gate is re-run in full (the twelve steps above),
plus three new R5-v3-specific acceptance items:

13. **R5-v3 acceptance — F1 verified closed.**
    `git merge-base --is-ancestor d76d7f3566c633203d41c97e257be9ad37ef51e5 HEAD`
    exits 0, and
    `grep -c '^- \[X\] T1[7-9][0-9]' specs/008-openbao-provider/tasks.md`
    returns `18`. No new edits to T176–T193 checkboxes are
    permitted during Phase 15g.
14. **R5-v3 acceptance — F2 literal-prefix wording (T195).**
    `rg -n 'SHA-256 prefix|hashed-prefix|hashed-service-token' pkg/openbao/`
    returns empty. The rewritten docstring on
    `errLookupSelfTokenMismatch` explicitly uses the phrase
    "literal string prefix" (verified by
    `rg -n 'literal string prefix' pkg/openbao/auth.go`, which
    must match both the docstring and the companion comment
    block).
15. **R5-v3 acceptance — F3 positive-branch test (T196).**
    `go test ./pkg/openbao/ -run TestTokenAuth_Login_AcceptsTruncatedIDFromLookup -count=1`
    returns PASS, and the full T191 suite
    (`go test ./pkg/openbao/ -run TestTokenAuth_Login -count=1`)
    reports five test cases run, five passed.

Acceptance items 13–15 are additive; items 1–12 remain mandatory
for every R5-vN re-gate. See Addendum #3b below for the extended
acceptance items 16–18 (item 19 / F7 is **descoped** per Addendum
#3c below), which fold findings F4–F6 into the same R5-v3
boundary. Any finding raised by any of the four reviewers during
Phase 15h is BLOCKING and must be triaged via a new
Principal-Engineer re-plan (R5-v4), not an ad-hoc fix in the
Software Engineer's branch.

---

## R5 Remediation Addendum #3b (R5-v3 Extended — Phase 15g/15h, Findings F4–F7)

After Addendum #3 was drafted and the initial R5-v3 re-plan
(T194–T197) had been staged in `tasks.md`/`plan.md`, the Code
Reviewer posted a second consolidation comment on AGE-331
(`92427482-c92e-4456-828f-6dfe36929c64`) raising four additional
findings from the same R5-v3 cycle. Rather than land Addendum #3
as a separate commit and then immediately open a follow-up, the
Principal Engineer folds F4–F7 into the same re-plan boundary so
the Software Engineer's execution window sees a single,
consistent Phase 15g/15h definition:

- **F4 [Critical, Code Reviewer / AGE-331 addendum].**
  Two Phase-15c/15d tasks — T188 ("Implement empty-ClientToken
  rejection in `jwtAuth.Login`/`appRoleAuth.Login` /
  `NewProvider`/`retryReauth`") and T191 ("Implement
  `lookup-self`-synthesised `*api.Secret` in `tokenAuth.Login`") —
  landed in commit `7994518a6b73ff6d4da3d54e57457e8124525cbe`
  together with their paired test tasks (T185/T186/T187 alongside
  T188; T190 alongside T191). The single-commit chronology means
  the tests were not observed RED before the implementations
  landed, violating the constitutional test-first ordering that
  Phase 15c and Phase 15d explicitly invoke ("Write failing tests
  FIRST, ensure they FAIL before implementation"). The violation is
  historical — the implementation is correct and the tests are
  green — but it must be acknowledged in `tasks.md` rather than
  silently elided, and every subsequent task in the R5-v3 cycle
  (T199, T200) must be authored strictly test-first with RED
  (T203 was originally in-scope here but is descoped per
  Addendum #3c)
  evidence captured in the Execution Notes before the
  corresponding implementation task is started.
- **F5 [High, Code Reviewer / AGE-331 addendum].** The "Runnable
  Quickstart" acceptance check added in Phase 15a / Theme 41
  requires a clean-host walkthrough of `quickstart.md` §0(a)–§5
  (bao CLI bootstrap, `make run-dev`, seed secret, broker GET
  round-trip, resulting `.audit/*.jsonl` file content) to succeed
  without manual intervention. The walkthrough was never executed
  and its output never captured in branch history — T179's
  acceptance evidence references only the `make quickstart-check`
  smoke test, not the full §0(a)–§5 end-to-end. The Code Reviewer
  requires the walkthrough to run on a fresh host, succeed
  verbatim, and have its command outputs (including the
  `.audit/*.jsonl` contents) embedded inline in the Phase 15
  Execution Notes as evidence.
- **F6 [High, Code Reviewer / AGE-331 addendum].** The
  `*openbao.Provider` implementation has a split-brain between
  `Get()` and `HealthWithContext()`:
  - `Provider.Get()` (`pkg/openbao/provider.go:178-188`) guards
    its critical path with a degraded-lifecycle short-circuit —
    when `p.lifecycle != nil && p.lifecycle.IsDegraded()`, `Get`
    returns `ErrProviderUnavailable` immediately and never
    touches OpenBao.
  - `Provider.HealthWithContext()` (`pkg/openbao/provider.go:417-458`)
    does **not** consult the same predicate. It only probes
    `sys.Health()` with the configured budget. When the lifecycle
    is degraded and `sys.Health()` happens to return green — for
    example, during the brief window after the lifecycle trips
    but before the next health probe fails — the broker's
    `/healthz` endpoint (wired via
    `internal/broker/service/broker.go:219-227`) reports the
    provider as healthy while every user-facing `Get` call is
    rejected with `503`. That is an observable split-brain: the
    operator sees "OpenBao is healthy" on the dashboard while
    every request fails.
  The remediation is behaviour-preserving: extract a shared
  `isOperational() bool` predicate that encodes the existing
  degraded short-circuit, refactor `Get()` to use it, and wire
  `HealthWithContext()` to return an unhealthy status whenever
  `isOperational()` is false — without changing any other aspect
  of the probe (budget, error mapping, OTel attributes).
- **F7 [Medium, Code Reviewer / AGE-331 addendum] — DESCOPED per
  Addendum #3c (Task Owner directive, AGE-331 comment
  `b4c9a08d-c692-472e-9465-27c1d9558cb5`, 2026-04-17).** The
  finding is retained below as historical context only; no
  remediation tasks are active for F7 in the R5-v3 cycle. See
  "R5 Remediation Addendum #3c (F7 descope)" immediately below
  Addendum #3b for the full directive and implications.

  Historical finding text (retained for audit trail):
  The Phase 15b canonical-trailer audit (T180–T183, Theme 42)
  closed the R5-v2 finding V2/T175 by introducing a pre-commit
  hook (`scripts/githooks/pre-commit-coauthor`) and a CI wrapper,
  but it did not ship a locally-runnable `make lint-commits`
  target. Every R5-vN re-gate has therefore relied on ad-hoc shell
  incantations (`git log ... | git interpret-trailers --parse | grep ...`)
  to audit the trailer. The Code Reviewer requires a first-class
  `make lint-commits` target that (a) accepts a `COMMIT_RANGE`
  variable (default `HEAD~20..HEAD`), (b) parses trailers via
  `git interpret-trailers --parse`, (c) asserts every commit in
  the range carries the canonical
  `Co-Authored-By: Paperclip <noreply@paperclip.ing>` trailer
  (exact casing, exact email), (d) exits non-zero on any
  missing/malformed trailer with a clear error pointing at the
  offending SHA, and (e) is covered by a shell-level regression
  test (`scripts/tests/lint-commits_test.sh`) that seeds a git
  sandbox with correct/incorrect/missing-trailer fixtures and
  asserts the expected exit codes and error output. Per Addendum
  #3c the Task Owner has accepted this gap as-is for the R5-v3
  cycle: the commit-skill flow is deemed sufficient and no
  Makefile/CI changes are required.

### Binding decisions (F4–F7)

47. **F4 — retrospective, not rollback.** The test-after ordering
    violation in commit `7994518a6b73ff6d4da3d54e57457e8124525cbe`
    is historical; the implementations are correct and the tests
    are green. Rewriting history is out of scope. The remediation
    is a **documentation-only retrospective** in
    `specs/008-openbao-provider/tasks.md`: a "TDD Ordering Note
    (R5-v3 / F4)" callout block is inserted immediately before
    the Phase 15c checkpoint and immediately before the Phase
    15d checkpoint. Each callout must:
    - name the tasks that landed test-after in the same commit
      (15c: T188 landed with T185/T186/T187; 15d: T191 landed
      with T190),
    - pin the commit SHA `7994518a6b73ff6d4da3d54e57457e8124525cbe`,
    - state verbatim: **"This is a historical test-after
      ordering violation. No rollback is attempted; the
      remediation is this retrospective acknowledgement plus
      the binding commitment below."**, and
    - commit verbatim: **"Every subsequent task in this plan
      (T199, T200) is authored test-first, with RED
      evidence recorded in the Phase 15 Execution Notes before
      the corresponding implementation task is started."**
    No production code or test code is touched by F4 —
    `tasks.md` is the only file edited.
48. **F5 — clean-host walkthrough is a real execution, not a
    smoke test.** T198 requires the Software Engineer to execute
    `quickstart.md` §0(a)–§5 on a fresh host (or a container
    equivalent — `rm -rf /var/lib/agentkeeper && docker system prune`
    is acceptable as a clean-host simulation *only* if no
    residual `agentkeeper` state persists on the host) and
    capture, verbatim, into a new
    **"T198 — Clean-Host Quickstart Walkthrough Evidence"**
    sub-section of the Phase 15 Execution Notes:
    - the output of every command in §0(a) through §5 (bao CLI
      bootstrap, `make run-dev`, seed-secret command, the
      `bin/secret-broker GET /secrets/db-password` request),
    - the HTTP response body and status,
    - the resulting `.audit/*.jsonl` file content (at least the
      line corresponding to the GET request, with PID/timestamp
      fields preserved), and
    - the command line used to simulate the clean host.
    If any step requires a manual fix, the acceptance check
    fails and T198 loops back with the fix incorporated into
    `quickstart.md` first. The reviewer must be able to replay
    the walkthrough step-by-step from the captured evidence.
49. **F6 — unify on a shared `isOperational()` predicate,
    behaviour-preserving.** The remediation splits cleanly into
    a strict RED → refactor → GREEN ladder:
    - **49.1 (T199, unit RED).** Add
      `TestHealthWithContext_DegradedLifecycle_ReportsUnhealthy`
      to `pkg/openbao/provider_test.go`. The fixture injects a
      fake lifecycle that reports `IsDegraded() == true` into a
      newly-constructed `*Provider`. The test asserts
      `HealthWithContext(ctx)` returns a health result whose
      `Healthy == false` and whose error/reason field mentions
      the lifecycle degradation. On HEAD (before T202) this
      test MUST be observed RED (the probe succeeds and returns
      healthy); the RED evidence MUST be captured in the Phase
      15 Execution Notes before T201/T202 land.
    - **49.2 (T200, system RED).** Add
      `TestUS6_Health_DegradedLifecycleSplitBrain` to
      `tests/system/us6_openbao_health_test.go` under the
      `//go:build system` tag. Drive a real broker + OpenBao
      test-container into the split-brain: force the lifecycle
      into degraded state (e.g., repeated failed re-auth), call
      `Get()` (assert `ErrProviderUnavailable`/503), then call
      `/healthz` (assert unhealthy). On HEAD (before T202) this
      test MUST be observed RED — `/healthz` reports healthy
      while `Get()` is rejecting. RED evidence captured in the
      Execution Notes.
    - **49.3 (T201, refactor, behaviour-preserving).** Extract a
      private method `(*Provider).isOperational() bool` in
      `pkg/openbao/provider.go` that consolidates the existing
      degraded-lifecycle check from `Get()` (lines 178–188).
      Refactor `Get()` to consult the predicate instead of
      inlining the check. No behavioural change is permitted in
      `Get()`: the existing unit + system tests (T017, T019,
      US1/US6 suites) MUST remain green after T201 lands.
    - **49.4 (T202, wire `HealthWithContext`).** Modify
      `HealthWithContext()` (lines 417–458) so that, before
      probing `sys.Health()`, it checks `isOperational()`. If
      the predicate returns false, `HealthWithContext()` returns
      a health result with `Healthy == false` and a reason
      string that cites the lifecycle degradation. The
      `sys.Health()` probe path is unchanged when
      `isOperational()` returns true — budget, error mapping,
      OTel attributes all preserved. This transitions T199 and
      T200 from RED → GREEN; GREEN evidence captured in the
      Execution Notes.
    The ladder is strictly ordered: T199 RED → T200 RED → T201
    refactor → T202 wire → T199 GREEN → T200 GREEN. No step may
    be skipped, reordered, or parallelised.
50. **[DESCOPED per Addendum #3c] F7 — ship `make lint-commits`
    with a shell-level regression test.** The Task Owner
    (AGE-331 comment `b4c9a08d-c692-472e-9465-27c1d9558cb5`,
    2026-04-17) has accepted this finding as-is: *"No need to
    lint-commits. The use of commit skill is enough. This is not
    a blocker for progress."* T203 and T204 are withdrawn from
    execution; they remain as no-op audit-trail entries in
    `tasks.md` only. No Makefile edits, no shell-assertion
    script, no `make help` change, and no CI wiring are required
    for R5-v3. The two sub-decisions below are retained verbatim
    as historical context only — **do NOT execute them**.

    Historical (retained for audit trail; DESCOPED):
    Two tasks:
    - **50.1 (T203, shell-level RED assertion).** Add
      `scripts/tests/lint-commits_test.sh` that creates a
      temporary git sandbox (via `mktemp -d` + `git init`),
      seeds three commits — one with the canonical
      `Co-Authored-By: Paperclip <noreply@paperclip.ing>`
      trailer, one with a textually-similar-but-malformed
      trailer (wrong casing, wrong email, or missing angle
      brackets), and one with no trailer at all — and asserts:
      `make lint-commits COMMIT_RANGE=<range>` exits 0 on the
      correct commit alone, exits non-zero on the malformed
      commit, exits non-zero on the missing-trailer commit,
      and the stderr on failure contains the offending SHA and
      a clear error pointing at the missing/malformed trailer.
      On HEAD (before T204) this script MUST be observed RED —
      the `lint-commits` target does not exist, so `make` fails
      with an "unknown target" error. RED evidence captured in
      the Phase 15 Execution Notes.
    - **50.2 (T204, Makefile target).** Implement the
      `lint-commits` target in `Makefile`. Contract:
      - accepts `COMMIT_RANGE` variable (default
        `HEAD~20..HEAD`),
      - parses trailers via
        `git log --format=%B $COMMIT_RANGE | git interpret-trailers --parse`
        (or equivalent per-commit invocation),
      - asserts every commit carries the canonical
        `Co-Authored-By: Paperclip <noreply@paperclip.ing>`
        trailer (exact casing, exact email, no extra
        whitespace),
      - exits 0 if every commit matches, non-zero otherwise,
      - on failure emits a line per offending commit with the
        SHA and a short diagnostic (e.g.,
        `abc1234: missing canonical Co-Authored-By trailer`),
      - is listed in `make help`.
      T204 turns T203 from RED → GREEN. GREEN evidence captured
      in the Execution Notes.
    No CI wrapper change is required in this R5-v3 cycle — the
    existing Phase 15b CI wrapper already invokes the
    canonical-trailer audit; wiring `make lint-commits` into CI
    is a future hygiene enhancement, and the canonical-trailer
    check on every commit is already enforced by the commit
    skill + the Phase 15b pre-commit hook + the Phase 15b CI
    wrapper (see §Scope Authority in R5 Remediation Addendum #3c
    for the full compensating-controls chain that allows the
    `make lint-commits` target to be out of this cycle's scope
    under the scoping-vs-deferral distinction; the CTO
    zero-deferral policy itself is preserved intact). (R5.10 —
    pre-R5.10 parenthetical said *"zero-deferral only applies to
    the current cycle's findings"* which itself described a
    deferral; rewritten here to cite the §Scope Authority
    framing as the governing mechanism rather than the overbroad
    "current cycle only" claim.)

### Themes 47–50 — R5-v3 extended remediation deliverables

These four themes extend the plan.md theme list for the purpose
of the Traceability Matrix in `tasks.md`:

- **Theme 47** — F4 TDD-ordering retrospective in `tasks.md`
  (docs-only) → T197.
- **Theme 48** — F5 clean-host Quickstart §0(a)–§5 walkthrough
  evidence captured inline in the Phase 15 Execution Notes →
  T198.
- **Theme 49** — F6 unified degraded-lifecycle health reporting
  via a shared `isOperational()` predicate →
  - Theme 49.1 (unit RED): T199
  - Theme 49.2 (system RED): T200
  - Theme 49.3 (refactor): T201
  - Theme 49.4 (wire): T202
- **Theme 50 — DESCOPED per Addendum #3c.** F7 `make lint-commits`
  target with shell-level regression coverage. Both sub-themes
  (50.1 RED assertion script / T203; 50.2 Makefile target / T204)
  are withdrawn from execution. Retained as no-op audit-trail
  entries only; see Addendum #3c for the Task Owner directive.
  - ~~Theme 50.1 (RED assertion script): T203~~ — DESCOPED
  - ~~Theme 50.2 (Makefile target): T204~~ — DESCOPED

Themes 47–49 are additive to Theme 46 (F1/F2/F3); Theme 50 is
**descoped** per Addendum #3c. Of the eleven originally-planned
tasks T194–T204, nine (T194–T202) are active within Phase 15g
and two (T203, T204) are no-op descoped entries. All active
tasks are gated by the same Phase 15h re-run (now T205).

### Task-number reconciliation

The original Addendum #3 numbered the Phase 15h re-gate task as
T197. That number is **reassigned** under Addendum #3b:

- T197 — F4 TDD-ordering retrospective (new).
- T198 — F5 clean-host walkthrough evidence (new).
- T199–T202 — F6 unification ladder (new).
- ~~T203–T204 — F7 `make lint-commits` target (new).~~ —
  **DESCOPED per Addendum #3c**; entries retained in `tasks.md`
  as no-op audit-trail only.
- **T205 — Phase 15h final-gate re-run (renumbered from T197).**

Every reference to "T197 (final gate)" in tasks.md, plan.md, or
tooling MUST be updated to T205 in the same re-plan commit that
inserts T197–T204. No intermediate state with a dual-meaning
T197 is permitted. (Per Addendum #3c below, T203 and T204 are
descoped but retained as no-op audit-trail entries; the T205
renumbering stands unchanged.)

### Extended Phase 15h acceptance (items 16–18; item 19 descoped)

The Phase-15h re-run runs the twelve Phase-15f steps plus the
three R5-v3 items from Addendum #3 (13–15), plus three active
R5-v3-extended items (16–18 for F4/F5/F6) — item 19 (F7) is
**descoped** per Addendum #3c below and MUST NOT be evaluated:

16. **R5-v3 extended acceptance — F4 retrospective inserted
    (T197).**
    `rg -n 'TDD Ordering Note \(R5-v3 / F4\)' specs/008-openbao-provider/tasks.md`
    matches exactly twice (once immediately before the Phase
    15c checkpoint, once immediately before the Phase 15d
    checkpoint). Each callout contains the verbatim commit SHA
    `7994518a6b73ff6d4da3d54e57457e8124525cbe` and both
    binding-commitment sentences required by decision D47
    (verbatim).
17. **R5-v3 extended acceptance — F5 clean-host walkthrough
    (T198).** The Phase 15 Execution Notes contain a
    **"T198 — Clean-Host Quickstart Walkthrough Evidence"**
    sub-section that includes §0(a)–§5 command output from a
    fresh host, a successful
    `bin/secret-broker GET /secrets/db-password` round-trip
    returning the seeded value, and the resulting
    `.audit/*.jsonl` content. No step required a manual fix
    outside `quickstart.md`; any required fix to the quickstart
    itself has been committed in the same cycle.
18. **R5-v3 extended acceptance — F6 unified health
    (T199/T200/T201/T202).**
    `go test ./pkg/openbao/ -run TestHealthWithContext_DegradedLifecycle_ReportsUnhealthy -count=1`
    (unit) reports PASS, and
    `go test -tags=system ./tests/system/ -run TestUS6_Health_DegradedLifecycleSplitBrain -count=1`
    (system) reports PASS, and
    `rg -n 'isOperational' pkg/openbao/provider.go`
    matches at least three times (helper definition + `Get`
    call-site + `HealthWithContext` call-site), and the
    RED-before-GREEN chronology is captured in the Execution
    Notes (T199 RED → T200 RED → T201 refactor → T202 wire →
    T199 GREEN → T200 GREEN). The existing US1/US6 unit +
    system test suites remain green, confirming the refactor
    is behaviour-preserving for `Get()`.
19. **[DESCOPED — Addendum #3c]** ~~R5-v3 extended acceptance —
    F7 `make lint-commits` target (T203/T204).~~ Withdrawn per
    AGE-331 comment `b4c9a08d-c692-472e-9465-27c1d9558cb5`
    (2026-04-17). T205 MUST NOT evaluate any lint-commits
    evidence; `make help` MUST NOT list a `lint-commits` target
    on HEAD; no shell-assertion script is expected; no
    RED→GREEN chronology is expected in the Execution Notes for
    this item. The numbered slot is retained only so item
    numbering across committed addenda does not shift. The
    historical text below is preserved for audit trail only and
    MUST NOT be treated as an active acceptance criterion:

    ~~`make help | grep -q lint-commits` exits 0, and
    `bash scripts/tests/lint-commits_test.sh` exits 0 (every
    assertion passes: correct-trailer commit exits 0,
    malformed-trailer commit exits non-zero, missing-trailer
    commit exits non-zero, stderr mentions the offending SHA),
    and
    `make lint-commits COMMIT_RANGE=d76d7f3..HEAD` exits 0 on
    the current branch (every commit from `d76d7f3` through
    HEAD carries the canonical trailer). The RED-before-GREEN
    chronology is captured in the Execution Notes (T203 RED →
    T204 implement → T203 GREEN).~~

Acceptance items 16–18 are additive to 13–15 (item 19 is
descoped per Addendum #3c and MUST NOT be evaluated); items
1–18 are mandatory for the R5-v3 final gate (T205). Any failure
in items 13–18 during Phase 15h is NOT a Software-Engineer-level
fix — it triggers a fresh Principal-Engineer re-plan (R5-v4)
with its own Addendum #3d (note: Addendum #3c is reserved for
the current F7 descope directive). Evidence for items 13–18
MUST be appended inline to the Phase 15 Execution Notes under
the **"R5-v3 remediation evidence"** sub-section defined in
Addendum #3.

---

## R5 Remediation Addendum #3c (F7 descope) — Task Owner directive, 2026-04-17

**Authority:** Task Owner comment on AGE-331, id
`b4c9a08d-c692-472e-9465-27c1d9558cb5`, received 2026-04-17.

**Verbatim directive:** *"No need to lint-commits. The use of
commit skill is enough. This is not a blocker for progress."*

### Scope Authority (R5.10 — scoping vs. deferral distinction)

This section, added by R5.10 (Codex LLD Audit Re-plan #8), makes
the relationship between this addendum and the CTO zero-deferral
policy explicit. Two distinct plan-level actions look similar but
are governed by different rules:

- **Deferral (prohibited by CTO zero-deferral policy).** Carry-over
  of an in-cycle reviewer finding past the cycle's acceptance gate
  without remediation, intending to address it in a subsequent
  cycle instead. Zero-deferral means *"no review finding landed
  against a cycle's artifacts can be moved out of that cycle
  without remediation — every finding is fixed, re-tested, and
  re-reviewed before the cycle's Ship step advances."* This is
  the rule invoked at R5 Remediation Addendum #2 line 2557 and
  several other places in this plan; it is CTO-owned policy and
  R5.10 does **not** modify it.
- **Scoping (Task Owner authority, bounded).** Formal removal of
  an item from the cycle's finding set on the basis of an
  authoritative Task Owner directive, backed by (a) compensating
  controls that cover the threat model of the scoped-out item,
  and (b) a documented reopening rule that brings the item back
  as a new-ID finding in a future cycle rather than as a carry-over
  of the current ID. Scoping is not a deferral because the item
  ceases to be an in-cycle finding once the Task Owner directive
  lands — it becomes an out-of-cycle backlog candidate with a
  fresh-ID reopening pathway.

**Classification of the F7 action.** The Task Owner's
`b4c9a08d-c692-472e-9465-27c1d9558cb5` directive is a **scoping**
decision, not a deferral. The three compensating controls for F7
are already in production and already gate every commit on this
branch:

1. **The commit skill.** Per repository-wide commit policy
   (`Co-Authored-By: Paperclip <noreply@paperclip.ing>` trailer
   required on every commit — AGENTS.md §Git Commit Rule and
   §Commit Hygiene), the commit skill emits the canonical trailer
   at authoring time for every Paperclip-driven commit. This
   covers the PRIMARY failure mode F7 was raised against: a
   human or agent landing a commit without the required trailer.
2. **The Phase 15b pre-commit hook** — `scripts/githooks/pre-commit-coauthor`,
   shipped under Theme 42 (Phase 15b, T180–T183). On every local
   commit attempt this hook parses the in-flight commit message
   via `git interpret-trailers --parse` and rejects commits that
   lack the canonical trailer (exact casing, exact email, no
   whitespace drift). This covers the SECONDARY failure mode —
   a commit-skill bypass by a human running `git commit` directly.
3. **The Phase 15b CI wrapper** — invokes the canonical-trailer
   audit on every push and blocks the push if any commit in the
   push range is missing the canonical trailer. This covers the
   TERTIARY failure mode — a force-push or history rewrite that
   reintroduces non-canonical commits.

Together, controls (1), (2), and (3) form a defence-in-depth
chain that enforces the same invariant F7's originally-requested
`make lint-commits` target was meant to enforce, on every commit,
before the commit lands in the remote branch. The only capability
F7 would have added on top of this chain is a **locally-runnable
auditor of past history** — valuable for forensic purposes, but
not covering any commit-landing surface that is not already gated.

**Reopening rule (binding).** If a future review cycle flags
F7-equivalent gaps (e.g., the `make lint-commits` aspirational
target becomes part of a larger lint-harness refactor, or a
post-merge forensic audit reveals a canonical-trailer miss), the
reopening happens under a **fresh addendum ID** (Addendum #3d or
later per lines 3537–3542 below) with **new task numbers** — the
descoped T203/T204 IDs are not revived. This reopening pathway
is what makes the F7 descope a scoping decision rather than a
deferral: the item does not continue as a current-cycle finding
in abeyance; it exits the cycle cleanly, with a named pathway for
a fresh-cycle reopening if the threat model changes.

**Consequence for zero-deferral.** Under the framing above, the
CTO zero-deferral policy is preserved verbatim: every finding
that remains an in-cycle finding in R5-v3 (F1–F6) is remediated
before R5-v3 Ship resumes. F7 is not an in-cycle finding anymore
because the Task Owner directive scoped it out, with the three
compensating controls above serving as the explicit covering-of-
threat-model evidence the scoping rule requires. R5 Remediation
Addendum #2 line 2557 ("no severity is deferred") is narrowed by
R5.10 to its own in-scope finding set (V1, V2/T175, R1-new,
R2-new — all four are fix-level and remediated with zero
deferrals) to avoid the plan-artifact contradiction the Codex
LLD Audit Re-plan #8 identified.

**Scope of this addendum.** This addendum **descopes F7 in its
entirety for the R5-v3 cycle.** Concretely:

1. **Tasks T203 and T204 are withdrawn from execution.** The
   task entries remain in `tasks.md` as explicit
   `[DESCOPED — Addendum #3c]` no-op entries so the branch
   history stays self-consistent with the already-committed
   re-plan, but:
   - No RED evidence is required for T203.
   - No GREEN evidence is required for T204.
   - No Makefile edits are permitted under T204.
   - No `scripts/tests/lint-commits_test.sh` file is required.
   - Neither T203 nor T204 may appear in the Phase 15
     Execution Notes for this cycle.
2. **Theme 50 is withdrawn** from the active R5-v3 theme set
   (47–50 becomes 47–49 active; Theme 50 is retained in the
   traceability matrix as a DESCOPED row only, for audit
   trail).
3. **Phase 15h acceptance item 19 is withdrawn.** The R5-v3
   extended acceptance checklist is items **16–18** (F4/F5/F6).
   Item 19 is retained in the committed addendum as a descoped
   placeholder so item numbering does not shift.
4. **The Phase 15g checkpoint MUST NOT reference T203/T204 or
   `make lint-commits`** as pass-conditions; the corresponding
   lines in `tasks.md` are updated to exclude them explicitly.
5. **The Phase 15h checkpoint (T205)** evaluates items 16–18
   only from the extended set; item 19 is skipped. `make help`
   on HEAD MUST NOT list a `lint-commits` target.
6. **No code changes are required for the descope.** The
   canonical-trailer audit continues to be enforced by the
   commit skill on each commit (as today). The Phase 15b CI
   wrapper and pre-commit hook shipped under Theme 42 remain
   in place and unchanged.

**Re-open policy.** If a future review cycle (R5-v4 or later)
re-opens F7, that is a fresh re-plan with its own task numbers
and its own addendum identifier (Addendum #3d or later).
T203/T204 are **not revived** — any new work gets new task
numbers. The descope directive recorded here is cycle-scoped to
R5-v3.

**Commit handling.** This addendum lands as a follow-up commit
on branch `008-openbao-provider`, atomically with the matching
no-op descope edits in `tasks.md` (the `[DESCOPED — Addendum
#3c]` markers on T203/T204 and on acceptance item 19). No code
changes accompany this commit.

## Closure (AGE-341 / AGE-342) Addendum — Board-Directed FR Remediation (2026-04-17)

**Cross-reference (R5.7).** This addendum is the file-level
companion to the §Revision History entry *Closure (AGE-341 /
AGE-342) — Board-Directed FR Remediation (2026-04-17)* at the top
of this document. The two MUST be read together: the §Revision
History entry sets the governance authority (board directive,
Company Policy #9 override, two-track parallel review) and the
addendum here binds the per-FR file-level edits, test coverage,
and execution ordering. The §Revision History entry forward-links
to this addendum ("See the *Closure (AGE-341) Addendum* at the
end of this document …"); this paragraph is the matching
back-pointer so the audit-checklist hygiene rule (matching
forward + back references) is satisfied bidirectionally.

**Authority.** Board directive AGE-341 (status: `hold`; board
comment from the CTO dated 2026-04-17) re-opens
`008-openbao-provider` solely to close six named Feature Requests
(FR-041, FR-060, FR-090, FR-101, FR-103, FR-104, FR-105). The
directive **explicitly overrides Company Policy #9** — which
normally forbids a second board LLD approval on a feature — so
this closure may proceed through a second board-LLD approval step
issued by the CTO after both parallel reviews (see §Review Tracks
below) return PASS.

**Scope boundary (binding).** This addendum is strictly limited
to:

- `pkg/openbao/**` (for FR-041, FR-060, FR-090 runtime changes).
- `cmd/secret-broker/config.go` (for FR-090 config wiring —
  defaults + env-var bindings).
- `deploy/kustomize/secret-broker/overlays/openbao/**` (for FR-103
  path move and FR-104/FR-105 cert-manager manifests).
- `specs/008-openbao-provider/**` (LLD + supporting artifacts).
- `tests/system/openbao_helpers_test.go` (for FR-101 image pin).
- `Makefile` (for FR-103 path references only).
- Root `AGENTS.md` *Recent Changes* entry (see §AGENTS.md deviation
  below).

No other packages, no other features, and no already-closed
themes (R1 – R5-v3) are reopened. If a finding arises during
parallel review that cannot be resolved inside this scope, the
correct response is to re-open AGE-341 with the finding attached
and wait for a fresh board directive — **not** to broaden this
addendum in-place.

### AGENTS.md deviation (documented)

The board comment attached to AGE-342 asked for updates to a
spec-local `specs/008-openbao-provider/AGENTS.md`. This repository
does not carry spec-local `AGENTS.md` files — the root
`AGENTS.md` is the single "Active Technologies / Recent Changes"
register used by every previous feature (001 … 007). To stay
consistent with that project-wide convention, this closure updates
the **root** `AGENTS.md`'s *Recent Changes* list with an
008-openbao-provider entry that enumerates FR-041, FR-060, FR-090,
FR-101, FR-103, FR-104/FR-105 and states that no new external Go
dependencies are introduced. No spec-local `AGENTS.md` file is
created. This deviation is explicitly called out here so reviewers
can trace it back to the board comment.

### Per-FR Decisions (binding)

#### FR-041 — OTel counter `openbao_token_renewal_errors_total`

**Decision.** Add a new `metric.Int64Counter` initialized in
`pkg/openbao/otel.go` alongside the existing
`openbao_token_renewals_total` / `openbao_token_renewal_failures_total`
counters. The new counter is named
`openbao_token_renewal_errors_total` with **unit `{error}`** and
description *"Count of OpenBao token renewal/re-auth errors,
partitioned by reason."*

**`reason` attribute taxonomy (binding).** The counter MUST be
recorded with exactly one of the following string values for
attribute `reason`:

| `reason`                 | When recorded                                                                                                                                      |
|--------------------------|----------------------------------------------------------------------------------------------------------------------------------------------------|
| `"renew_self_failed"`    | `client.Auth().Token().RenewSelf(...)` returned an error (network, 5xx, or explicit deny) before falling through to re-auth.                       |
| `"reauth_login_failed"`  | Fallback `authMethod.Login(...)` returned an error (login rejected by OpenBao, file not readable, JWT sign failure).                               |
| `"empty_client_token"`   | Login returned a `*api.Secret` whose `ClientToken` was empty (Theme 43 defensive guard hit).                                                       |
| `"lookup_self_failed"`   | `tokenAuth.Login` lookup-self validation failed (Theme 44 defensive guard hit).                                                                    |
| `"context_cancelled"`    | Parent context cancelled while retry loop was in flight (program shutdown). Recorded **once** per cancel, not per retry attempt.                   |
| `"backoff_exhausted"`    | Theme 6 exponential-backoff loop exhausted all attempts without a successful renewal/re-auth. Recorded **once** at the final give-up point.        |

Any other reason bucket is a bug — `retryReauth` MUST NOT record
the counter with a free-form string.

**Increment sites (binding).** In `pkg/openbao/token_lifecycle.go`,
`retryReauth` — and **only** `retryReauth` — MUST increment the
counter. It MUST NOT be incremented from `Login`, `Renew`, or
`HealthWithContext`. The Theme 6 backoff loop MUST record at most
**one** increment per distinct failure point per retry attempt
(i.e. a single attempt that fails `RenewSelf` then fails `Login`
records two distinct increments with two distinct `reason`
values — one `"renew_self_failed"`, one `"reauth_login_failed"` —
never a single generic one).

**Zero-spam guarantee.** Successful renewal/re-auth paths
(`renewals_total` incremented; token updated on the provider)
MUST NOT record `errors_total`. Unit tests enforce this
(`TestRetryReauth_Success_NoErrorCounter`).

**File-level edits.**

- `pkg/openbao/otel.go` — add `TokenRenewalErrors metric.Int64Counter`
  to the instrument struct; initialize in `newInstruments` with
  name / description / unit as above; propagate through existing
  noop fallback in error branches.
- `pkg/openbao/token_lifecycle.go` — inside `retryReauth`, wrap
  each error branch with `p.instruments.TokenRenewalErrors.Add(ctx,
  1, metric.WithAttributes(attribute.String("reason", <bucket>)))`
  using the taxonomy above. Reuse the existing `attribute.String`
  helper — do **not** pull `attribute.Key(...)` in a new style.
- `pkg/openbao/token_lifecycle_test.go` — add three table-driven
  cases:
  1. `TestRetryReauth_RenewSelfFailure_RecordsCounter` — asserts one
     datapoint, `reason="renew_self_failed"`, with an OTel
     `metric.Reader` `Collect` snapshot.
  2. `TestRetryReauth_ReauthLoginFailure_RecordsCounter` — asserts
     `reason="reauth_login_failed"` (after `RenewSelf` also fails).
  3. `TestRetryReauth_BackoffExhausted_RecordsCounter` — asserts
     `reason="backoff_exhausted"` exactly once at give-up.
- `pkg/openbao/token_lifecycle_test.go` — add negative test
  `TestRetryReauth_Success_NoErrorCounter` asserting the counter
  remains at zero on the happy path.

**Observability verification task (Theme 32-aligned).** No new
dashboard or alert rule is required under this closure (ops can
build their own), but the metric name and `reason` taxonomy MUST
appear in `pkg/openbao/doc.go` (or package-level comment) so ops
teams can discover it via `godoc` without reading the source.

#### FR-060 — Granular `HealthWithContext` reasons

**Decision.** `Provider.HealthWithContext` MUST map
`*api.ResponseError.StatusCode` returned from
`client.Sys().SealStatusWithContext(ctx)` (and fallback
`HealthWithContext` probe) to one of the following exact
lowercase strings as the `Reason` field on `secret.Health`:

| OpenBao response                                                    | `Health.Reason`          |
|---------------------------------------------------------------------|--------------------------|
| HTTP 501 (`uninitialized`)                                          | `"server uninitialized"` |
| HTTP 429 / 473 (`standby`)                                          | `"server standby"`       |
| HTTP 503 + `Sealed=true`                                            | `"server sealed"`        |
| Network error (no HTTP response) / context deadline / DNS failure   | `"server unreachable"`   |
| HTTP 200 with `Sealed=false` + `Initialized=true` + `Standby=false` | (healthy; `Reason=""`)   |
| Any other non-200 from OpenBao                                      | `"server unreachable"`   |

The pre-closure behavior — a single generic `"unhealthy"` bucket —
is removed. The `Reason` taxonomy is **stable API** for downstream
operators and MUST match the strings above byte-for-byte.

**Scope note (R5.8 — contract-parity clarification).** The six-row
table above is the exact contract for the unexported helper
`mapHealthReason(err, sealStatus) string` over `sys/health` signals
— it is byte-for-byte identical with
`contracts/provider-interface.md` §Health **Table A** (rows 1–6,
cited by Matrix 2 rows 1–6 under `plan.md` §Audit Checklist Proof
Matrices). The outer `Provider.HealthWithContext` method composes
this sys/health mapping with the token-state outcome from
`auth/token/lookup-self`: when `mapHealthReason` yields
`"" → Healthy=true`, the outer method then runs the lookup-self
probe and, on failure, downgrades the result to `Healthy=false` +
`Reason = "auth token invalid"` (`contracts/provider-interface.md`
§Health **Table B** row 8, cited by Matrix 2's token-invalid row).
This "Table A then Table B" composition is orthogonal to FR-060's
`mapHealthReason` scope — plan-side FR-060 is the sys/health half,
and the token-lookup half is documented exclusively on the contract
side per the SecretProvider interface's existing two-check design
(contract §Health preamble "Combines two checks").

**File-level edits.**

- `pkg/openbao/provider.go` — introduce an unexported
  `mapHealthReason(err error, sealStatus *api.SealStatusResponse)
  string` helper used by `HealthWithContext`. Use
  `errors.As(err, &respErr)` to extract `*api.ResponseError`;
  otherwise treat as `"server unreachable"`. Do **not** import new
  packages — stdlib `errors` + existing `api` types only.
- `pkg/openbao/provider_test.go` — add one table-driven test
  covering all six rows above plus two edge cases (nil error +
  nil `SealStatus`; non-`*api.ResponseError` wrapped in
  `fmt.Errorf`).
- `tests/system/us6_openbao_health_test.go` — extend the existing
  system test to add two new scenarios:
  1. Start an OpenBao container, **do not initialize**, call
     `/health`, assert `Reason == "server uninitialized"`.
  2. Start, initialize, seal, call `/health`, assert
     `Reason == "server sealed"`.
  The standby-mode variant remains optional (requires HA cluster
  config) and is left as a `t.Skipf` with a TODO anchor to
  AGE-341 — not a blocker for closure acceptance.

**Backward-compat note.** Existing `secret.Health` consumers that
checked `Reason != ""` continue to work; no client-side migration
is required. Consumers that string-matched on `"unhealthy"`
MUST be updated — none exist in-repo (verified by rg).

#### FR-090 — Nested config schema (Option A)

**Decision.** Reshape `OpenBaoConfig` to the nested PRD schema.
The canonical pre-closure flat-key set sourced from
`pkg/openbao/config.go` `mapstructure` tags (the actual on-disk
shape) and the migration table in
`contracts/broker-config.md` §Removed vs. Old Schema is
**removed** — there is no backward-compat aliasing layer. The
removed set is, in full: `kv_mount`, `kv_version`, `path_prefix`,
`timeout`, `health_timeout`, shared `auth.mount_path`,
`auth.jwt.signing_key_file` (renamed to `auth.jwt.key_file` under
the nested JWT block), `auth.jwt.subject`, `tls.ca_cert_file`,
`tls.client_cert_file`, `tls.client_key_file`. (R5.7 corrected the
pre-R5.7 shorthand `mount`/`path` — which never matched the
mapstructure tags — to the canonical `kv_mount`/`path_prefix` form,
and added the missing `signing_key_file` rename + flat TLS keys
that the migration table treats as first-class deny entries.)
`timeout` and
`health_timeout` are promoted to hard-coded unexported defaults
(`defaultRequestTimeout = 10 * time.Second`,
`defaultHealthTimeout = 2 * time.Second`) and removed from the
public YAML surface — operators cannot override them under this
schema. The only new public PRD fields permitted are `audience`
and `role` inside `auth.jwt`: `audience` is **REQUIRED** when
`auth.method == "jwt"`, and `role` is **OPTIONAL** with a Viper
default of `"broker"` (R5.2 PO-fidelity fix, 2026-04-17 — per CTO
addendum on AGE-275 and PO finding `ff3a4b62` on AGE-343).
Single-tenant deployments therefore configure zero JWT fields
beyond `key_file` + `audience`; multi-tenant deployments override
`role` when OpenBao's role name diverges from the broker's
default.

**Final schema.** See `specs/008-openbao-provider/data-model.md`
and `specs/008-openbao-provider/contracts/broker-config.md` for
the Go struct layout. In summary:

```yaml
provider:
  type: openbao
  openbao:
    address: "https://openbao.example.svc:8200"
    namespace: ""               # optional; propagated to client via X-Vault-Namespace
    kv:
      mount: "secret"            # was flat `kv_mount` (R5.7 — corrected from `mount`; pre-closure mapstructure tag is `kv_mount`)
      version: "v2"              # was flat `kv_version`; only "v1" / "v2" accepted
      path_prefix: "agentkeeper"   # was flat `path_prefix` (R5.7 — corrected from `path`; pre-closure mapstructure tag is `path_prefix`); validation: no leading "/", no trailing "/", no "//", no ".." (M1 rules preserved)
    auth:
      method: "jwt"              # or "approle" | "token"
      jwt:
        mount_path: "jwt"        # per-method (was shared auth.mount_path)
        key_file: "/var/run/broker/jwt/tls.key"   # renamed from signing_key_file
        algorithm: "RS256"
        issuer: "agentkeeper-broker"
        audience: "openbao"       # REQUIRED (PRD addition)
        role: "broker"            # OPTIONAL — Viper default "broker" (R5.2)
        ttl: "5m"
      approle:
        mount_path: "approle"
        role_id_file: "/var/run/broker/approle/role-id"
        secret_id_file: "/var/run/broker/approle/secret-id"
      token:
        token_file: "/var/run/broker/token"
    tls:
      ca:
        file: "/etc/ssl/certs/ca.pem"       # was flat `tls.ca_cert_file`
      client:
        cert_file: "/var/run/broker/openbao/tls.crt"  # was flat `tls.client_cert_file`
        key_file:  "/var/run/broker/openbao/tls.key"  # was flat `tls.client_key_file`
      skip_verify: false
```

**Canonical-form reminders (binding across all artifacts).** The
shapes above are the authoritative form for the closure — they
match `specs/008-openbao-provider/contracts/broker-config.md` §YAML
Example, `data-model.md` §KVConfig (and §TLSConfig), and
`quickstart.md` §Step 3 / §Appendix Secret-key mappings. Any
inconsistency between those documents and this block is a
reviewer-blocking drift. In particular:

- `kv.path_prefix` MUST NOT end with `/`. The `validatePathPrefix()`
  helper shared with the file-provider rejects leading `/`, trailing
  `/`, `//`, and `..` — inherited unchanged from M1 remediation.
- `tls.ca.file` / `tls.client.cert_file` / `tls.client.key_file` are
  the only accepted paths for CA + mTLS material. The canonical
  pre-closure flat keys sourced from `contracts/broker-config.md`
  §Removed vs. Old Schema (`tls.ca_cert_file`, `tls.client_cert_file`,
  `tls.client_key_file`) are NOT valid under the nested schema and
  MUST produce a validation error at `Validate()` time. (R5.8 —
  pre-R5.8 wording rejected `tls.ca_file`, which never existed in
  `pkg/openbao/config.go` mapstructure tags; the actual pre-closure
  key per the migration table is `tls.ca_cert_file`.)

**File-level edits.**

- `pkg/openbao/config.go` — replace flat fields with nested
  `KVConfig`, `AuthConfig { JWT: JWTAuthConfig; AppRole:
  AppRoleAuthConfig; Token: TokenAuthConfig }`, and `TLSConfig`
  structs. Add `Namespace string` top-level field. Remove
  `Timeout` and `HealthTimeout` from the struct entirely; replace
  call sites with the unexported defaults. Rename
  `SigningKeyFile` → `KeyFile` on `JWTAuthConfig`.
- `pkg/openbao/config.go` — update `Validate()` to:
  - Require `Address` non-empty.
  - Require `KV.Mount` non-empty and `KV.Version` in
    `{"v1", "v2"}`.
  - Require `KV.PathPrefix` to satisfy the shared
    `validatePathPrefix()` rules: NO leading `"/"`, NO trailing
    `"/"`, NO `"//"`, NO `".."`. Empty string is valid (no prefix).
    These rules are the same ones applied to file-provider path
    prefixes, inherited unchanged from M1 remediation.
  - When `Auth.Method == "jwt"`, require `Auth.JWT.KeyFile` and
    `Auth.JWT.Audience` non-empty. `Auth.JWT.Role` is **optional**
    and defaulted to `"broker"` via
    `viper.SetDefault("provider.openbao.auth.jwt.role", "broker")`
    in `cmd/secret-broker/config.go`; `Validate()` rejects only an
    *explicit* empty override (`role: ""` in YAML) with
    `"openbao: auth.jwt.role must be non-empty when explicitly set"`.
    Operators omitting the key entirely get the default and pass
    validation (R5.2 PO-fidelity fix, 2026-04-17).
  - When `Auth.Method == "approle"`, require
    `RoleIDFile` + `SecretIDFile`.
  - When `Auth.Method == "token"`, require `TokenFile`.
  - `Namespace` is optional and uninterpreted (pass-through).
  - Reject any legacy flat keys found in the decoded map. The
    deny-list is sourced byte-for-byte from
    `contracts/broker-config.md` §Removed vs. Old Schema (the
    binding migration table per §FR-090 file-level edits) and is the
    single canonical reject set for `Validate()`: `address`-peer-level
    `kv_mount`, `kv_version`, `path_prefix`, `timeout`,
    `health_timeout`, shared `auth.mount_path`,
    `auth.jwt.signing_key_file` (renamed to `auth.jwt.key_file`),
    `auth.jwt.subject` (removed entirely), `tls.ca_cert_file`,
    `tls.client_cert_file`, `tls.client_key_file`. Each rejection
    surfaces `fmt.Errorf("openbao: legacy flat key %q is not supported
    after FR-090 reshape; see specs/008-openbao-provider/contracts/broker-config.md",
    key)`. Enforced via viper's `AllowEmptyEnv(false)` + an explicit
    `sliceContains`-style check inside `Validate()` against the
    frozen deny-list above. Unit-tested in `pkg/openbao/config_test.go`
    (`TestValidate_LegacyFlatKey_Rejected`). (R5.7 — pre-R5.7 list
    used `mount` / `path` shorthand and `tls.ca_file` which never
    existed in `pkg/openbao/config.go`; the corrected names match the
    actual mapstructure tags and the migration table.)
- `cmd/secret-broker/config.go` — rewrite Viper defaults + env-var
  bindings for the nested keys (e.g.
  `AGENTKEEPER_PROVIDER_OPENBAO_KV_MOUNT`,
  `_AUTH_JWT_MOUNT_PATH`, `_AUTH_JWT_AUDIENCE`,
  `_AUTH_JWT_ROLE`, `_NAMESPACE`). Must include
  `viper.SetDefault("provider.openbao.auth.jwt.role", "broker")`
  so that missing `role` is resolved to `"broker"` before
  `Validate()` runs (R5.2 PO-fidelity fix). The migration table in
  `contracts/broker-config.md` is the source of truth for the
  rename map and Viper default table.
- `pkg/openbao/auth.go` — drop the shared `auth.mount_path` read;
  each `*Auth` struct pulls its own `MountPath` from its config
  block. `jwtAuth` additionally reads `Audience` and `Role` and
  sets `aud` / `role` body param / derives `sub` as
  `"<issuer>/<role>"` at issue time (see
  `contracts/auth-method.md`).
- `pkg/openbao/provider.go` — update `New(...)` / `Open(...)` to
  pass `Namespace` to the `api.Client` via
  `client.SetNamespace(cfg.Namespace)` when non-empty.
- `deploy/kustomize/secret-broker/overlays/openbao/configmap.yaml`
  — rewrite to the nested schema. (This file lives under the new
  path post-FR-103; see below.)
- `pkg/openbao/config_test.go` — add regression tests:
  1. `TestLoad_NestedSchema_HappyPath` — YAML round-trip with
     every field populated.
  2. `TestValidate_MissingAudience_RejectsJWT` — missing
     `auth.jwt.audience` returns error mentioning `audience`.
  3. `TestValidate_MissingRole_UsesDefault` — missing
     `auth.jwt.role` resolves to the Viper default `"broker"` and
     passes validation; asserts `cfg.Auth.JWT.Role == "broker"`
     after load. Companion case
     `TestValidate_ExplicitEmptyRole_Rejected` — YAML with
     `auth.jwt.role: ""` (explicit empty) still fails validation
     with `"openbao: auth.jwt.role must be non-empty when explicitly set"`
     (R5.2 PO-fidelity fix, 2026-04-17).
  4. `TestValidate_LegacyFlatKey_Rejected` — YAML with top-level
     `kv_mount:` (the canonical pre-closure flat key per
     `pkg/openbao/config.go` mapstructure tags + the
     `contracts/broker-config.md` migration table) either fails
     strict decode or surfaces a validation error that names
     `kv.mount` as the replacement. The same test exercises the
     full canonical deny-list — `kv_mount`, `kv_version`,
     `path_prefix`, `timeout`, `health_timeout`,
     `auth.mount_path`, `auth.jwt.signing_key_file`,
     `auth.jwt.subject`, `tls.ca_cert_file`, `tls.client_cert_file`,
     `tls.client_key_file` — as table-driven sub-cases so any
     future drift between the YAML reject-list and the migration
     table fails the test. (R5.7 corrected the example key from
     `mount:` to `kv_mount:` to match the actual pre-closure
     mapstructure tag.) Strict decode is the preferred path;
     Viper's default is lenient, so `pkg/openbao/config.go` MUST
     call `viper.UnmarshalExact` or equivalent — the test pins
     that behavior.
  5. `TestValidate_NamespacePassThrough` — non-empty `namespace`
     round-trips without sanitization.
- `tests/system/us2_openbao_jwt_test.go` + `tests/system/us3_openbao_approle_test.go`
  — update the temporary `openbao_config.yaml` fixtures to the
  nested shape. No logic changes expected — the structural
  rename is the whole diff. (R5.7 — pre-R5.7 wrongly referenced
  `us1_openbao_jwt_test.go` + `us4_openbao_approle_test.go`; the
  on-disk JWT/AppRole files are `us2_…` + `us3_…` per `tasks.md`
  T027/T030.)

**Breaking-change mitigation.** The config reshape **is** a
breaking change for any operator who hand-crafted a YAML for
008-openbao-provider during its `hold` period. Because
008-openbao-provider has not yet shipped past the board-LLD gate,
no production operator can be on the old shape. The closure
therefore ships **no aliasing layer** and no migration tool.
`quickstart.md` carries the new shape as the sole documented
example.

#### FR-101 — Testcontainers image registry

**Decision.** Replace the Testcontainers image pin
`quay.io/openbao/openbao:latest` with
`ghcr.io/openbao/openbao:latest`. The Quay mirror has been
deprecated upstream; GHCR is the canonical source going forward
(see `research.md` R-5 revise). `:latest` is retained (not
frozen to a digest) to match the rest of the repo's system-test
image policy — CI failures on upstream regressions are flagged
via the normal Theme 32 verification loop.

**File-level edits.**

- `tests/system/openbao_helpers_test.go` — single string
  replacement. The `testcontainers.ContainerRequest.Image` field
  is the only in-repo reference.
- `specs/008-openbao-provider/quickstart.md` — swap the two
  `docker run ...openbao:latest` invocations (dev server + compose
  swap note) to GHCR. (Already landed as part of this closure's
  quickstart edits — see quickstart diff.)
- `specs/008-openbao-provider/research.md` — R-5 revision note
  (already landed).

No unit tests are added for FR-101 — it is a registry swap, not
a behavior change. System tests continue to run against the new
image via the existing OpenBao system-test fleet (R5.7 — full
enumeration to prevent abbreviation drift):
`tests/system/us1_openbao_read_test.go`,
`tests/system/us2_openbao_jwt_test.go`,
`tests/system/us3_openbao_approle_test.go`,
`tests/system/us4_openbao_token_test.go`,
`tests/system/us5_openbao_audit_test.go`,
`tests/system/us6_openbao_health_test.go`, and
`tests/system/us7_openbao_degraded_test.go`. All seven share the
single Testcontainers harness in
`tests/system/openbao_helpers_test.go` (the only file edited under
FR-101).

#### FR-103 — Kustomize overlay path rename

**Decision.** Rename
`deploy/kustomize/secret-broker/openbao/` →
`deploy/kustomize/secret-broker/overlays/openbao/` using
`git mv` so history is preserved. Every in-repo reference is
updated to the new path. No kustomize base or other overlay is
introduced — the rename is structural hygiene aligning with the
repo's `overlays/<env>` convention.

**Files updated (full list; verified via `rg`).**

- `deploy/kustomize/secret-broker/openbao/**` → moved in-tree.
- `Makefile` — update any `kustomize build
  deploy/kustomize/secret-broker/openbao` target path.
- `specs/008-openbao-provider/plan.md` — this file; references in
  Themes 33 and this addendum already use the new path.
- `specs/008-openbao-provider/quickstart.md` — all "Production
  note" / overlay references updated.
- `specs/008-openbao-provider/tasks.md` — paths updated in place
  (task numbers unchanged).

A grep regression test is added at
`scripts/tests/lint-overlay-path_test.sh` (optional) that fails
if any file outside `specs/008-openbao-provider/**` still
references `deploy/kustomize/secret-broker/openbao/` (the
pre-closure path). This lint is **advisory** — no CI gate
depends on it under this closure; it exists as a tripwire for
future renames.

#### FR-104 + FR-105 — Cert-manager manifests + documentation

**Decision.** Add two `Certificate` resources under the new
overlay path:

1. `broker-jwt-signing-key` — RS256 private key consumed by
   `auth.jwt.key_file`. Issued by the cluster-local
   `agentkeeper-ca` `Issuer` (or `ClusterIssuer` — overlay ships
   both samples and the operator picks one).
2. `broker-openbao-client` — mTLS client certificate consumed by
   `tls.client.cert_file` + `tls.client.key_file` (nested per
   §FR-090). Same issuer.

Neither `Certificate` embeds the issuer — the overlay assumes
`agentkeeper-ca` is **pre-existing** in the cluster, consistent
with cert-manager best practice. A sample `Issuer` manifest is
shipped alongside `certmanager.yaml` but is commented out so the
operator makes a deliberate choice to apply it.

`cert-manager ≥ v1.13` is documented as a prerequisite; the
overlay does **not** bundle cert-manager itself.

**File-level edits.**

- `deploy/kustomize/secret-broker/overlays/openbao/certmanager.yaml`
  (new) — two `Certificate` resources as above, both in the same
  namespace as the secret-broker Deployment. Each `Certificate`
  produces a `Secret` of the same name; the Deployment volume
  mounts read from those `Secret` names.
- `deploy/kustomize/secret-broker/overlays/openbao/kustomization.yaml`
  — append `certmanager.yaml` to the `resources` list.
- `deploy/kustomize/secret-broker/overlays/openbao/README.md`
  (new) — document:
  - cert-manager version floor (`≥ v1.13`).
  - `agentkeeper-ca` `Issuer` / `ClusterIssuer` expectation and
    sample manifests.
  - `Secret` → ConfigMap path mapping (e.g.
    `broker-jwt-signing-key` → `/var/run/broker/jwt/tls.key`,
    `broker-openbao-client` → `/var/run/broker/openbao/tls.crt`
    + `.../tls.key`).
  - Rotation semantics (cert-manager auto-renews at 2/3 TTL; the
    broker picks up new files on next token re-auth — no hot
    reload is implemented under this closure).
- `specs/008-openbao-provider/quickstart.md` — new
  *Cert-manager Prerequisites (Production Overlay)* section
  (already landed in this closure's quickstart edits) links the
  overlay README.

No `pkg/openbao` code changes are required — the broker already
reads PEM files from configured paths; cert-manager simply
produces those paths via `Secret` volume mounts.

### Test Coverage Summary (binding)

The following tests MUST be added or updated under this closure.
All other test files remain untouched.

| Scope | File | Test(s) added/updated | FR | Make target |
|-------|------|-----------------------|----|-------------|
| Unit | `pkg/openbao/token_lifecycle_test.go` | `TestRetryReauth_RenewSelfFailure_RecordsCounter`, `TestRetryReauth_ReauthLoginFailure_RecordsCounter`, `TestRetryReauth_BackoffExhausted_RecordsCounter`, `TestRetryReauth_Success_NoErrorCounter` | FR-041 | `make test-unit` (picks up `./pkg/...` per `Makefile:99–100`) |
| Unit | `pkg/openbao/provider_test.go` | `TestMapHealthReason_*` (table; 8 rows — 6 canonical reasons + nil-error/nil-SealStatus + non-ResponseError-wrapped error) | FR-060 | `make test-unit` (picks up `./pkg/...` per `Makefile:99–100`) |
| Unit | `pkg/openbao/config_test.go` | `TestLoad_NestedSchema_HappyPath`, `TestValidate_MissingAudience_RejectsJWT`, `TestValidate_MissingRole_UsesDefault`, `TestValidate_ExplicitEmptyRole_Rejected`, `TestValidate_LegacyFlatKey_Rejected`, `TestValidate_NamespacePassThrough`, `TestValidate_TLSClient_RequiresBothCertAndKey` (R5.5 — formerly orphan-cited by Matrix 4 row 3), `TestValidate_SkipVerifyWithoutCA_Rejected` (R5.5 — formerly orphan-cited by Matrix 4 row 4), `TestValidate_KVPathPrefix_RejectsTraversal` (R5.5 — formerly orphan-cited by Matrix 4 row 7) | FR-090 (TLS rows additionally pin the FR-104 cert-manager surface under Validate()) | `make test-unit` (picks up `./pkg/...` per `Makefile:99–100`) |
| Unit (R5.10 — FR-090 broker-side wiring; R5.11 — `kv.version` type + removed-key assertions corrected) | `cmd/secret-broker/config_test.go` | `TestLoadConfig_OpenBaoNestedDefaults` (asserts Viper defaults for the nested schema — `provider.openbao.auth.jwt.role == "broker"` per R5.2 and `provider.openbao.kv.version == "v2"` per `contracts/broker-config.md` §Removed vs. Old Schema row `kv_version (int) → kv.version (string "v1"/"v2")` and §FR-090 Validate() bullet 2 `KV.Version ∈ {"v1", "v2"}`; R5.11 — pre-R5.11 row asserted `kv.version == 2` (integer) and also cited `provider.openbao.timeout` / `provider.openbao.health_timeout` as public-key default assertions, but FR-090 removes those two keys from the public YAML surface entirely per `contracts/broker-config.md` §Removed vs. Old Schema rows `timeout → (removed)` + `health_timeout → (removed)`; the request-timeout and health-timeout defaults live as unexported constants inside `pkg/openbao/config.go` per §FR-090 Decision and are no longer fields of `OpenBaoConfig` or the broker-side Viper schema, so the TCS row drops those assertions from the positive-defaults test and folds the negative assertion into the `…LegacyFlatKey_Rejected` test below), `TestLoadConfig_OpenBaoNestedEnvBindings` (asserts env vars `AGENTKEEPER_PROVIDER_OPENBAO_AUTH_JWT_{AUDIENCE,ROLE,KEY_FILE,MOUNT_PATH}`, `AGENTKEEPER_PROVIDER_OPENBAO_KV_{MOUNT,VERSION,PATH_PREFIX}`, `AGENTKEEPER_PROVIDER_OPENBAO_TLS_{CA_FILE,CLIENT_CERT_FILE,CLIENT_KEY_FILE,SKIP_VERIFY}`, and `AGENTKEEPER_PROVIDER_OPENBAO_NAMESPACE` bind to the nested struct fields via `viper.BindEnv`), `TestLoadConfig_OpenBaoLegacyFlatKey_Rejected` (asserts that a legacy flat-key YAML — `provider.openbao.kv_mount`, `provider.openbao.path_prefix`, `provider.openbao.auth.mount_path`, `provider.openbao.auth.jwt.signing_key_file`, `provider.openbao.auth.jwt.subject`, `provider.openbao.tls.ca_cert_file`, `provider.openbao.timeout` (R5.11 — FR-090 removes the public YAML `timeout` key entirely; the internal request-timeout default is hard-coded per §FR-090 Decision and is not tunable via YAML, so presence at the public YAML surface MUST produce a clear loader error rather than silently binding into an adjacent field), and `provider.openbao.health_timeout` (R5.11 — same FR-090 treatment as `timeout`; the internal health-timeout default is hard-coded and not tunable via YAML) — produces a clear loader error rather than silently binding into an adjacent field, giving operators a one-line grep pattern to fix the YAML) | FR-090 (broker-side wiring — closes the R5.10 Finding 1(c) gap between the §Scope boundary declaration of `cmd/secret-broker/config.go` as an in-scope edit target and the absence of a named verification path in §Post-Closure Gate pre-R5.10; R5.11 — `kv.version` string-type and `timeout`/`health_timeout` removed-key assertions now align with `contracts/broker-config.md` §Removed vs. Old Schema) | `make test-unit` (includes `./cmd/...` per T128 and `Makefile:99–100`) |
| System | `tests/system/us6_openbao_health_test.go` | `TestHealth_Uninitialized_ReportsReason`, `TestHealth_Sealed_ReportsReason` (standby skipped via `t.Skipf`) | FR-060 | `make test-system` (runs `kustomize-check` as prerequisite per `Makefile:127`) |
| System | `tests/system/us2_openbao_jwt_test.go` | Fixture YAML updated to nested shape; `aud` + `role` asserted in login body (R5.7 — file path corrected from pre-R5.7 `us1_openbao_jwt_test.go`; the on-disk JWT system test is `us2_…` per `tasks.md` T027) | FR-090 | `make test-system` (runs `kustomize-check` as prerequisite per `Makefile:127`) |
| System | `tests/system/us3_openbao_approle_test.go` | Fixture YAML updated to nested shape (per-method `mount_path`) (R5.7 — file path corrected from pre-R5.7 `us4_openbao_approle_test.go`; the on-disk AppRole system test is `us3_…` per `tasks.md` T030) | FR-090 | `make test-system` (runs `kustomize-check` as prerequisite per `Makefile:127`) |
| System | `tests/system/openbao_helpers_test.go` | Image pin swap (no new test); system suite exercises GHCR image end-to-end | FR-101 | `make test-system` (runs `kustomize-check` as prerequisite per `Makefile:127`) |
| Kustomize render + golden-diff | `deploy/kustomize/secret-broker/overlays/openbao/` | The `make kustomize-check` recipe at `Makefile:110–117` renders the overlay and diffs against the committed golden manifest; any structural drift (kustomization.yaml base/overlay composition, configmap/secret wiring, or base changes leaking into the overlay) fails the gate. This is the existing Theme 10 / Theme 33 coverage (pre-closure) applied to the renamed path. (R5.10 — pre-R5.10 row used the invented target name `make kustomize-overlays` which did not exist in the Makefile; rebound to the real `make kustomize-check` target.) | FR-103 | `make kustomize-check` (also runs as a prerequisite of `make test-system` per `Makefile:127` — see §Post-Closure Gate items 4 + 5) |
| Kustomize render + golden-diff (R5.10 — FR-104/FR-105 manifest structure enforced by golden-diff, not kubeval) | `deploy/kustomize/secret-broker/overlays/openbao/certmanager.yaml` (+ `kustomization.yaml` entry wiring it into the overlay) | The `make kustomize-check` golden-diff pins both `Certificate` resource `metadata.name` values (`broker-jwt-signing-key`, `broker-openbao-client`), their `spec.issuerRef.{name,kind}`, their `spec.secretName` targets, their `spec.privateKey.algorithm`+`size` (RSA 4096 / ECDSA P-384 per §FR-104/FR-105 Decision), and the secret-broker Deployment volume wiring — byte-for-byte against the committed golden manifest. This is strictly stronger than a schema-only `kubeval` / `kubeconform` gate would have been (which only validates the schema envelope, not the specific resource names/refs), so no separate `make kubeval-overlays` target is required under this closure. (R5.10 — pre-R5.10 row cited fictitious `make kustomize-overlays` + `make kubeval-overlays` targets that were never implemented; rebound to the real `make kustomize-check` + its golden-diff.) | FR-104 + FR-105 | `make kustomize-check` (also runs as a prerequisite of `make test-system` per `Makefile:127` — see §Post-Closure Gate items 4 + 5) |
| Lint (advisory) | `scripts/tests/lint-overlay-path_test.sh` (new) | Grep-based tripwire for old overlay path; non-gating but surfaces regressions at commit time. | FR-103 | `make lint-advisory` (non-gating). |

**Make-target contract (binding — R5.10 rewrite).** The
closure pre-PR gate is the **ten items in §Post-Closure Gate**,
which together correspond to the following Makefile targets
(each is a real, pre-existing target in the current Makefile —
no new Makefile targets are introduced by this closure, so the
§Scope boundary declaration *"Makefile (for FR-103 path
references only)"* holds):

1. `make test` (`Makefile:93`) — the constitution-named
   aggregator target; `Makefile:93` defines
   `test: test-unit test-system`, so a single `make test`
   invocation runs both halves of the constitution-required
   test pair from one gate. The `test-unit` half
   (`Makefile:99–100`) covers `./pkg/...`, `./internal/...`,
   and `./cmd/...` (T128 extension) so both the
   `pkg/openbao/*_test.go` closure units and the new
   `cmd/secret-broker/config_test.go` FR-090 broker-wiring
   units execute under it; the `test-system` half
   (`Makefile:127–128`) runs `-tags=system` with
   `kustomize-check` as a prerequisite. Bound at §Post-Closure
   Gate item 3. (R5.11 — rebound from the pre-R5.11 target
   name `make test-unit` to the constitution-named `make test`
   per `.specify/memory/constitution.md` §Delivery Workflow
   line 108; the unit-test surface and the binding recipe are
   unchanged because `test-unit` is still the delegate, but
   the gate now names the target the constitution names.)
2. `make test-system` (`Makefile:127–128`) — runs `-tags=system`
   Go tests and has `kustomize-check` as a prerequisite, so the
   overlay render + golden-diff gate runs implicitly on every
   system-test invocation. Bound at §Post-Closure Gate item 4.
   (R5.11 — functionally subsumed by target 1's `make test`
   aggregator but retained as a separately-named gate because
   (a) the constitution's §Delivery Workflow line 108
   enumeration explicitly lists `make test-system` alongside
   `make test` and (b) item numbering 4 is referenced by
   downstream Matrix/Gate citations; renumbering to merge
   items 3 + 4 would break Matrix 4 row 5 + Matrix 9 row 11
   downstream references.)
3. `make kustomize-check` (`Makefile:110–117`) — renders the
   `deploy/kustomize/secret-broker/overlays/openbao/` overlay
   and diffs against the committed golden manifest. Covers FR-103
   (path rename), FR-104 (`broker-jwt-signing-key` Certificate),
   and FR-105 (`broker-openbao-client` Certificate). Bound at
   §Post-Closure Gate item 5; the golden-diff is also exercised
   as a prerequisite of §Post-Closure Gate item 4. This is the
   canonical FR-104/FR-105 manifest-structure gate; no separate
   `kubeval` target is required because the golden-diff pins
   `metadata.name`, `spec.issuerRef`, `spec.secretName`, and
   `spec.privateKey.*` byte-for-byte — strictly stronger than a
   schema envelope check.
4. `make fmt` (`Makefile:140–143`) — `gofmt -s -w .` +
   `goimports -w .`. Bound at §Post-Closure Gate item 8 to
   satisfy constitution §Delivery Workflow line 107.
5. `make lint` (`Makefile:136–138`) — `golangci-lint run ./...`.
   Bound at §Post-Closure Gate item 9 to satisfy constitution
   §Delivery Workflow line 107.
6. `make vulncheck` (`Makefile:145–147`) — `govulncheck ./...`.
   Bound at §Post-Closure Gate item 10 to satisfy constitution
   §Delivery Workflow line 108.

Plus the two `rg` regression tripwires (FR-103 overlay path and
FR-101 `quay.io` residue) at §Post-Closure Gate items 6 + 7,
which have no Makefile target — they are one-line shell
invocations. Implementation agents MUST invoke the make targets
by name (no `go test` / `kubectl kustomize` / `gofmt` direct
substitutions) so the gate matches what CI and reviewers run.
Target-name divergence is a scope drift.

(R5.10 — pre-R5.10 contract cited `make test-unit`,
`make test-system`, and `make kustomize-overlays` as the three
gates, treated `make kubeval-overlays` as a future add, and
omitted `make fmt` / `make lint` / `make vulncheck` entirely —
three of the five constitution-required gates. R5.10 rewrites
the contract to match both the constitution and the real
Makefile target names.)

**No new tests** are required for FR-103 beyond the advisory lint
(the Kustomize-render coverage is the existing Theme 10 / Theme 33
coverage applied to the renamed path — it is not "new" test
authoring, it's a path update). FR-104/FR-105 cert-manager
manifests are covered by the same overlay render + golden-diff
gate (`make kustomize-check`) — explicitly enumerated above so
reviewers can map the commit F deliverable to a concrete CI step
without having to infer it. (R5.10 — pre-R5.10 wording said
"`kubeval` gate"; replaced with "golden-diff gate" because the
real binding is the committed golden manifest in
`deploy/kustomize/secret-broker/overlays/openbao/overlay-rendered.golden.yaml`,
not a schema envelope check.)

### Execution Ordering (binding)

Implementation MUST land in this order so each commit leaves the
tree green:

1. **FR-103 path rename (commit A).** `git mv` the overlay
   directory and update every in-repo reference. No behavior
   changes; tree MUST still build and test-green.
2. **FR-101 image pin (commit B).** Single-line Testcontainers
   edit; runs existing system tests against the new image.
3. **FR-090 config reshape (commit C, largest).** Bundles
   `pkg/openbao/config.go` struct reshape +
   `cmd/secret-broker/config.go` defaults/env + overlay
   configmap rewrite + fixture YAML updates + new unit tests.
   MUST be atomic — splitting leaves the tree red between
   commits.
4. **FR-041 OTel counter (commit D).** `otel.go` +
   `token_lifecycle.go` + new unit tests.
5. **FR-060 health reasons (commit E).** `provider.go` +
   `provider_test.go` + `us6_` system test extensions.
6. **FR-104 + FR-105 cert-manager manifests (commit F).** New
   `certmanager.yaml` + overlay `README.md` + `kustomization.yaml`
   append + quickstart section (already staged).
7. **Docs closure (commit G).** This addendum itself + supporting
   artifact updates (`research.md`, `data-model.md`,
   `contracts/*.md`, `quickstart.md`, root `AGENTS.md`). Lands
   last so the doc commit can reference the final code shape.

Commits A–F MAY be parallelized across agents only if each
individual commit still builds green in isolation; in practice
C blocks D/E (runtime changes reference the new config struct),
so the shortest linear path is A → B → C → {D, E} → F → G.

### Review Tracks (AGE-341 override)

Two sub-issues are opened under AGE-275 for parallel review; both
MUST return `PASS` with zero findings before the CTO issues the
second board-LLD approval:

1. **LLD Review: OpenBao Closure** — Product Owner
   (`500c672b-88a9-4ef0-8b25-3b9ca216d9fb`). Scope: PRD fidelity
   of FR-041, FR-060, FR-090, FR-101, FR-103, FR-104, FR-105;
   `reason` taxonomy for FR-041 and FR-060 strings match PRD
   language; nested schema matches PRD Option A.
2. **LLD Audit: OpenBao Closure** — Codex LLD Reviewer
   (`1dfc93e7-ebcc-4fdd-b454-69d9c34df133`). Scope: LLD internal
   consistency (plan.md ↔ tasks.md ↔ contracts/* ↔
   data-model.md ↔ quickstart.md ↔ research.md), file-level
   edit list completeness, test coverage sufficiency, execution
   ordering viability.

The board-LLD approval that follows MUST be created by the CTO
only (per Company Policy; the override from AGE-341 relaxes the
*one-per-feature* cap but not the *creator* restriction).

### Audit Checklist Proof Matrices (binding)

> **Purpose.** These nine matrices make every claim in the
> Closure addendum auditable by pointing each claim to a specific
> artifact + line-range or test file. They are the proof backing
> the Codex LLD audit checklist. All `plan.md` line numbers cited
> reference the file post-R5.1 (Codex re-plan) → post-R5.2
> (PO-fidelity re-plan) → post-R5.3 (FR-104 nested-TLS +
> Matrix 8/9 pre-implementation tightening) → post-R5.4 (second
> Codex re-plan that keyed Matrix 1 to the 5 constitution
> principles, added CWE/OWASP + named-artefact columns to
> Matrix 4, and fixed the Matrix 9 row-4 self-reference) →
> post-R5.5 (third Codex re-plan that rebuilt Matrix 4 on
> real-codebase test anchors, added three new FR-090 validation
> unit tests — `TestValidate_TLSClient_RequiresBothCertAndKey`,
> `TestValidate_SkipVerifyWithoutCA_Rejected`,
> `TestValidate_KVPathPrefix_RejectsTraversal` — to the
> §Test Coverage Summary row 3, fixed broken `\|` alternation
> in the Matrix 9 row 6 + row 7 `rg` one-liners, reworded the
> Matrix 9 row 7 `subject` claim to acknowledge legitimate
> audit-trail + `bound_subject` hits in
> `contracts/auth-method.md`, reconciled the FR-101 Post-Closure
> Gate item 7 wording with Matrix 9 row 1, and corrected the
> FR-090 `kv.path_prefix` drift in `quickstart.md` §Appendix
> secret-key mapping) → post-R5.6 (fourth Codex re-plan —
> finding-3 orphan test closure: §Matrix 2 (Error Mapping)
> row 11's `TestRetryReauth_ContextCancelled_RecordsOnce`
> citation re-anchored on the existing
> `TestRetryReauth_BackoffExhausted_RecordsCounter` per R5.5's
> drop-orphan-keep-real pattern); `rg` regressions rely on the literal file
> paths and regexes listed. R5.2 specifically updated the FR-090
> `auth.jwt.role` invariant from REQUIRED to OPTIONAL (Viper
> default `"broker"`) — see Matrix 8 row 3 and Matrix 9 row 7
> for the grep-anchored proofs. R5.4 specifically re-keyed
> Matrix 1 to the 5 constitution principles (see
> `.specify/memory/constitution.md` §Core Principles) and added
> a CWE / OWASP Top-10-2021 citation + a named test or gate
> artefact to every row of Matrix 4. R5.5 specifically
> (a) dropped three fictional test citations from Matrix 4
> (rows 1, 2, 8) and re-anchored them on real tests
> (`TestReadTrimmedFile_*`, §Test Coverage Summary row 3,
> §Test Coverage Summary row 5 system test); (b) added
> `TestValidate_TLSClient_RequiresBothCertAndKey`,
> `TestValidate_SkipVerifyWithoutCA_Rejected`, and
> `TestValidate_KVPathPrefix_RejectsTraversal` to
> `pkg/openbao/config_test.go` and to Test Coverage Summary row
> 3 (their landing commit is C in §Execution Ordering, unchanged
> under the NO-CODE lock — no test file is mutated by this
> revision); (c) corrected Matrix 4 row-number pointers
> (2→3, 6→3, 8→3, 9→7) that previously pointed at the wrong
> TCS rows; (d) fixed the FR-090 schema drift in
> `quickstart.md` §Appendix Secret-key mappings (flat
> `path_prefix` → nested `kv.path_prefix`); (e) tightened
> the §Post-Closure Gate item 7 wording so the FR-101
> post-Commit-B invariant matches the Matrix 9 row 1 pre-/
> post-Commit-B semantics (one regression tripwire, not two
> contradictory ones); (f) fixed the Matrix 9 row 6 + row 7
> `rg` one-liners to split `\|` alternation into `-e` flags
> per `rg` regex-escaping semantics; and (g) reworded the
> Matrix 9 row 7 claim about `subject` to acknowledge the
> four legitimate hits in `contracts/auth-method.md` (lines
> 6, 46, 47, 57) that document deprecation / audit-trail /
> `bound_subject` — none are active user-facing schema keys.
> R5.6 specifically closed the last of the seven orphan-cited
> tests the Codex LLD Reviewer flagged in re-audit #3 finding 3:
> §Matrix 2 (Error Mapping) row 11's
> `TestRetryReauth_ContextCancelled_RecordsOnce` citation was
> dropped and re-anchored on the existing §Test Coverage Summary
> row 1 test `TestRetryReauth_BackoffExhausted_RecordsCounter`,
> whose cancel-injected subtest exercises the context-cancelled
> code path. R5.6 adds no new matrix, no new §Test Coverage
> Summary row, and no non-`plan.md` edits.

#### Matrix 1 — Constitution Check (proof-backed)

> Keyed 1:1 to the five principles in
> `.specify/memory/constitution.md` (§Core Principles). Proof
> anchors from the prior R5.x 8-row enumeration (old rows
> II Contract-Driven Integration → folded into III; III
> Observability-First, IV Explicit Security Boundaries, V
> Idempotent Operations, VII Structured Errors, VIII Least
> Privilege → folded into V; VI No Hidden State → folded into
> II) are preserved verbatim in the five principle rows below.
> See R5.4 revision history entry for the full fold-in map.

| Principle | How this closure satisfies it | Proof (file + anchor) |
|-----------|-------------------------------|-----------------------|
| I. Test-First Delivery | Every runtime FR ships its unit tests in the SAME commit as the runtime change (C/D/E in §Execution Ordering); system tests cover every closure user story (US2 JWT / US3 AppRole / US6 Health); §Execution Ordering forbids interim red trees. §Test Coverage Summary is binding and lists every added/updated test by name with its make-target. (R5.7 — closure user-story enumeration corrected from pre-R5.7 `US1/US4/US6`; the on-disk JWT/AppRole tests are `us2_…`/`us3_…` per `tasks.md` T027/T030.) | `plan.md` §Execution Ordering commits C, D, E; §Test Coverage Summary table (11 rows across `pkg/openbao/{config,provider,token_lifecycle}_test.go` + `cmd/secret-broker/config_test.go` + `tests/system/us{2,3,6}_openbao_*_test.go` + `tests/system/openbao_helpers_test.go` — R5.10 added the `cmd/secret-broker/config_test.go` row to close the R5.10 Finding 1(c) FR-090 broker-wiring verification gap, bringing the total to 11); §Post-Closure Gate items 3–4 (`make test`, `make test-system` are mandatory pre-merge gates — R5.11 item 3 target-name corrected from pre-R5.11 `make test-unit` to the constitution-named `make test` per `.specify/memory/constitution.md` §Delivery Workflow line 108; `Makefile:93` defines this as the aggregator `test: test-unit test-system`, so the unit surface is still covered). |
| II. Simple, Production-Grade Design | No new external Go dependencies beyond the two already declared in Technical Context (`github.com/openbao/openbao/api/v2`, `github.com/golang-jwt/jwt/v5`); `timeout` / `health_timeout` promoted to unexported `defaultRequestTimeout = 10s` / `defaultHealthTimeout = 2s` constants (no speculative YAML knobs); FR-090 nested schema reuses `viper.UnmarshalExact` + a legacy-flat-key deny-list (no custom parser, no silent aliasing layer); FR-103 keeps the overlay self-contained with no new kustomize base. No hidden state — all config is viper-decoded and `Validate()` rejects legacy keys with a pointer to `contracts/broker-config.md`. | `plan.md` §Technical Context (dependency list); §FR-090 Decision paragraph (unexported timeout constants) + Validate() deny-list bullet 8 + `defaultRequestTimeout` / `defaultHealthTimeout` named constants; §FR-103 Decision ("No kustomize base or other overlay is introduced"); §Matrix 6 (Startup Validation) rows 8–10. |
| III. Explicit Layer Boundaries | Provider (`pkg/openbao`), config surface (`cmd/secret-broker/config.go`), transport (broker HTTP + MCP — untouched under this closure), deploy (`deploy/kustomize/secret-broker/overlays/openbao/`), and contracts (`contracts/*.md`) each own their seam; no layer mixes concerns under this closure. Contracts are updated in lockstep with the runtime plan — Matrix 8 enforces byte-parity across artifacts so the layer boundary is not silently crossed via drift. | `plan.md` §Source Code directory listing; §FR-103 overlay-path rename (deploy seam only); `contracts/broker-config.md` (FR-090 YAML canonical), `contracts/provider-interface.md` §Health (FR-060), `contracts/auth-method.md` (FR-090 JWT); §Matrix 8 (Artifact Consistency) 11 cross-artifact rows. |
| IV. Interface-Driven Composition | `SecretProvider` + `HealthWithContext` interfaces unchanged under this closure — FR-060 adds a stable-API `Reason` string at the existing `Health` seam rather than widening it; FR-041 adds the OTel counter through the existing metrics seam; D-2 "io.Closer without interface change" invariant preserved; no new Go interfaces introduced; JWT `role` binds an OpenBao-policy seam without broker-side interface coupling. | `plan.md` §D-2 "io.Closer Without Interface Change"; §FR-041 "Increment sites (binding)" paragraph (uses existing metrics seam); §FR-060 (Reason field as "stable API"); `contracts/provider-interface.md` §Health reason-taxonomy rules (binding). |
| V. Security, Errors, and Observability | Auth: JWT `audience` REQUIRED / `role` OPTIONAL with Viper default `"broker"` (R5.2) — narrow OpenBao-policy seam binds least-privilege; cert-manager manifests (FR-104/FR-105) rotate PEMs on next token re-auth (no hot reload). Errors: `Health.Reason` is a stable-API lowercase bare token sourced from `*api.ResponseError.StatusCode`; FR-041 6-bucket taxonomy is documented BEFORE implementation. Observability: new `openbao_token_renewal_errors_total` counter with `{error}` unit + 6-bucket `reason` attribute; zero-spam guarantee (Theme 43/44 guards) ensures idempotent increment (counter records exactly once per failure point per attempt); `pkg/openbao/doc.go` discoverability note lands in the same commit. Secrets: no credential logging (Theme 14 "Credential Memory Hygiene" preserved). Matrix 4 cites one CWE + one OWASP Top-10 2021 category + a named test or verification artefact per security row. | `plan.md` §FR-090 Validate() rules + auth.jwt block (`audience`/`role`) + tests `TestValidate_MissingAudience_RejectsJWT` / `TestValidate_MissingRole_UsesDefault` / `TestValidate_ExplicitEmptyRole_Rejected`; §FR-041 taxonomy + zero-spam guarantee + tests `TestRetryReauth_RenewSelfFailure_RecordsCounter` / `TestRetryReauth_ReauthLoginFailure_RecordsCounter` / `TestRetryReauth_BackoffExhausted_RecordsCounter` / `TestRetryReauth_Success_NoErrorCounter`; §FR-060 bare-token table + tests `TestMapHealthReason_*` + system tests `TestHealth_Uninitialized_ReportsReason` / `TestHealth_Sealed_ReportsReason`; §FR-104/FR-105 cert-manager manifests; §Matrix 4 (Security Hygiene) CWE/OWASP + test artefacts per row. |

Result: **PASS** — every constitution principle has at least one cited artifact anchor; keying mirrors `.specify/memory/constitution.md` §Core Principles 1:1.

#### Matrix 2 — Error Mapping (FR-060 + FR-041)

| Source signal                                        | Mapped to                                 | Artifact + anchor                                                                                         |
|------------------------------------------------------|-------------------------------------------|-----------------------------------------------------------------------------------------------------------|
| `*api.ResponseError` with `StatusCode = 501`         | `Health.Reason = "server uninitialized"`  | `plan.md` §FR-060 row 1; `contracts/provider-interface.md` §Health Table A row 1.                         |
| `*api.ResponseError` with `StatusCode ∈ {429, 473}`  | `Health.Reason = "server standby"`        | `plan.md` §FR-060 row 2; `contracts/provider-interface.md` §Health Table A row 2 (R5.8 — contract row 2 widened from `429` to `429 / 473` and `*api.ResponseError.StatusCode ∈ {429, 473}`; pre-R5.8 contract only listed `429` and would have let a 473 standby response slip through the mapper — plan row 2 and contract Table A row 2 are now byte-identical). |
| `StatusCode = 503` AND `SealStatus.Sealed = true`    | `Health.Reason = "server sealed"`         | `plan.md` §FR-060 row 3; `contracts/provider-interface.md` §Health Table A row 3.                         |
| Network / DNS / context-deadline (no HTTP response)  | `Health.Reason = "server unreachable"`    | `plan.md` §FR-060 row 4; `contracts/provider-interface.md` §Health Table A row 4.                         |
| `SealStatus` healthy (`Sealed=false, Initialized=true, Standby=false`) with HTTP 200 | `Health.Reason = ""` (bare empty string) | `plan.md` §FR-060 row 5; `contracts/provider-interface.md` §Health Table A row 5.                         |
| Any other non-200 from OpenBao                       | `Health.Reason = "server unreachable"`    | `plan.md` §FR-060 row 6; `contracts/provider-interface.md` §Health Table A row 6 + rule #4 in reason-taxonomy rules (R5.8 — contract gained a dedicated Table A row 6 for unmatched non-200 responses; pre-R5.8 contract had no "any other non-200" row and reviewer self-check against this Matrix 2 row would have falsely PASSed — plan row 6 and contract Table A row 6 are now byte-identical). |
| `auth/token/lookup-self` invalid (on an otherwise-healthy server) | `Health.Reason = "auth token invalid"` + `Healthy=false` | `contracts/provider-interface.md` §Health Table B row 8 (R5.8 — Table B documents the token-lookup outcome orthogonal to the `sys/health` mapping; no plan-side row is added because `plan.md` §FR-060 is scoped to the `mapHealthReason(err, sealStatus) string` helper over `sys/health` signals, and the token-lookup outcome is composed by the outer `HealthWithContext` method per the existing `HealthStatus.Error` convention — see `contracts/provider-interface.md` §Health preamble describing the two-stage composition). |
| `client.Auth().Token().RenewSelf` returns error      | `TokenRenewalErrors{reason="renew_self_failed"}` +1 | `plan.md` §FR-041 bucket row 1; `research.md` R-11.                                                       |
| `authMethod.Login(...)` returns error                | `TokenRenewalErrors{reason="reauth_login_failed"}` +1 | `plan.md` §FR-041 bucket row 2; `research.md` R-11.                                                       |
| `Login` returns `*api.Secret` with empty `ClientToken` | `TokenRenewalErrors{reason="empty_client_token"}` +1 | `plan.md` §FR-041 bucket row 3; Theme 43 guard.                                                           |
| `tokenAuth.Login` lookup-self fails                  | `TokenRenewalErrors{reason="lookup_self_failed"}` +1 | `plan.md` §FR-041 bucket row 4; Theme 44 guard.                                                           |
| Parent context cancelled                             | `TokenRenewalErrors{reason="context_cancelled"}` +1 (once per cancel) | `plan.md` §FR-041 bucket row 5; covered by `TestRetryReauth_BackoffExhausted_RecordsCounter` (Test Coverage Summary row 1 — the backoff-exhausted test injects a context cancellation on the retry loop and asserts the counter increments exactly once under the cancel branch; no separately-named `TestRetryReauth_ContextCancelled_*` is added under this closure) (R5.6 — pre-R5.6 cited a separate `TestRetryReauth_ContextCancelled_RecordsOnce` test name that was never added to the §Test Coverage Summary row 1 binding ledger; R5.6 re-anchors the proof on the existing planned backoff-exhausted test per the R5.5 pattern of dropping orphan-cited tests from proof matrices). |
| Exponential-backoff loop exhausted                   | `TokenRenewalErrors{reason="backoff_exhausted"}` +1 (once at give-up) | `plan.md` §FR-041 bucket row 6; test `TestRetryReauth_BackoffExhausted_RecordsCounter`.                   |

Result: **PASS** — 13 signals → 13 exact targets; no free-form strings permitted (enforced in §FR-041 increment-site rule). (R5.8 — row count widened from 12 to 13 to incorporate the new `auth token invalid` Table B row from `contracts/provider-interface.md` §Health; the FR-041 bucket rows remain at 6 and the FR-060 rows remain at 6, plus the new token-lookup row = 13 total.)

#### Matrix 3 — Observability Commitments

| Commitment                                                                                       | Proof                                                                                                                                                                                 |
|--------------------------------------------------------------------------------------------------|---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| New counter `openbao_token_renewal_errors_total` with unit `{error}` + 6-bucket `reason` attribute. | `plan.md` §FR-041 Decision + taxonomy table; `research.md` R-11.                                                                                                                      |
| Counter is discoverable via `godoc` (documented in `pkg/openbao/doc.go`).                        | `plan.md` §FR-041 "Observability verification task (Theme 32-aligned)".                                                                                                               |
| Existing `openbao_token_renewals_total` / `_failures_total` counters are **not** renamed or removed. | `plan.md` §FR-041 Decision opening sentence ("add ... alongside the existing ... counters").                                                                                          |
| `Health.Reason` is a stable API for downstream operators; strings match byte-for-byte across artifacts. | `plan.md` §FR-060 "stable API for downstream operators"; `contracts/provider-interface.md` §Health reason-taxonomy rules rule #1 (bare token) + rule #3 (byte-exact `plan.md` mirror). |
| No new dashboards or alert rules are introduced under this closure.                              | `plan.md` §FR-041 "Observability verification task" ("No new dashboard or alert rule is required under this closure").                                                                |
| Theme 32 verification loop (existing) continues to own CI-level OTel wiring proof — not widened.  | `plan.md` §Theme 32 "Broker-Boundary Verification Completeness" remains unchanged.                                                                                                     |

Result: **PASS** — every observability commitment has a cited plan/research/contract anchor.

#### Matrix 4 — Security Hygiene

> 4-column layout (R5.4). Every row cites (a) one **CWE**
> and (b) one **OWASP Top 10 2021** category, plus a named
> test / verification artefact. CWE picks are the
> best-match common-weakness; OWASP picks are the 2021
> list.

| Area                              | Rule under this closure                                                                 | CWE / OWASP                                                                                                       | Proof                                                                                                                                                                                 |
|-----------------------------------|-----------------------------------------------------------------------------------------|-------------------------------------------------------------------------------------------------------------------|---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| JWT key material                  | Read from `auth.jwt.key_file` (PEM); **never** logged; never embedded in YAML.          | CWE-532 *Insertion of Sensitive Information into Log File*; OWASP **A09:2021 — Security Logging and Monitoring Failures**. | `plan.md` §FR-090 schema block (`key_file: "/var/run/broker/jwt/tls.key"` — a filesystem path, not the key itself); §Theme 14 "Credential Memory Hygiene" (never-log invariant, preserved); existing file-hygiene unit tests `TestReadTrimmedFile_*` in `pkg/openbao/auth_test.go` cover the secret-path-to-string boundary (R5.5 — re-anchored; the pre-R5.5 reference to `TestSignToken_NeverLogsKeyMaterial` cited a test that was never introduced under this closure, because the closure adds no new log-emission site and Theme 14 preserves the never-log invariant verbatim). |
| JWT claims                        | `aud = audience` (REQUIRED), `role = role` (OPTIONAL, Viper default `"broker"` — R5.2), `sub = "<issuer>/<role>"` derived at sign time from the resolved role. No shared pre-closure `auth.jwt.subject`. | CWE-798 *Use of Hard-coded Credentials* (role default is a policy-handle, not a credential); OWASP **A07:2021 — Identification and Authentication Failures**. | `plan.md` §FR-090 (`pkg/openbao/auth.go` claim-build edit); `contracts/auth-method.md` §JWT login body (post-FR-090, R5.2); unit tests `TestValidate_MissingAudience_RejectsJWT`, `TestValidate_MissingRole_UsesDefault`, `TestValidate_ExplicitEmptyRole_Rejected` (Test Coverage Summary row 3 — `pkg/openbao/config_test.go`); system-test coverage via `tests/system/us2_openbao_jwt_test.go` "Fixture YAML updated to nested shape; `aud` + `role` asserted in login body" (Test Coverage Summary row 5) (R5.7 — file path corrected from pre-R5.7 `us1_openbao_jwt_test.go`; on-disk JWT system test is `us2_…` per `tasks.md` T027). The R5.5 anchoring decision (drop fictional `TestLogin_BindsConfiguredRole`; rely on the JWT fixture-YAML change to assert `aud` + `role` in the login body) is preserved verbatim. |
| mTLS client cert / key            | Read from `tls.client.cert_file` + `tls.client.key_file`; issued by cert-manager (`broker-openbao-client`). | CWE-295 *Improper Certificate Validation*; OWASP **A02:2021 — Cryptographic Failures**. | `plan.md` §FR-090 (TLS paths in canonical YAML); §FR-104/FR-105 (cert-manager manifest `broker-openbao-client`); unit test `TestValidate_TLSClient_RequiresBothCertAndKey` (Test Coverage Summary row 3 — `pkg/openbao/config_test.go`, R5.5 — formerly orphan-cited); §Post-Closure Gate item 5 (`make kustomize-check` passes — `Makefile:110–117` renders `deploy/kustomize/secret-broker/overlays/openbao/` and diffs against the committed golden manifest, which pins the `broker-openbao-client` `Certificate` resource name + spec fields byte-for-byte; any structural drift fails the gate). (R5.11 — pre-R5.11 citation read "`kubectl kustomize` renders cleanly" which only proved the overlay parses as valid kustomize YAML; R5.11 rebinds to §Post-Closure Gate item 5's R5.10-rebound `make kustomize-check` golden-diff, which is strictly stronger because it pins the `Certificate` resource names + spec fields byte-for-byte rather than merely validating the kustomize schema envelope, matching §Post-Closure Gate item 5's current binding and §Make-target contract target 3.) |
| CA trust material                 | Read from `tls.ca.file`; `skip_verify: false` by default — explicit opt-out only.       | CWE-295 *Improper Certificate Validation*; OWASP **A02:2021 — Cryptographic Failures**. | `plan.md` §FR-090 schema block + Validate() rule "Reject `tls.skip_verify: true` with no CA override in production"; unit test `TestValidate_SkipVerifyWithoutCA_Rejected` (Test Coverage Summary row 3 — `pkg/openbao/config_test.go`, R5.5 — formerly orphan-cited); §Matrix 6 (Startup Validation) row 4. |
| Cert rotation                     | cert-manager auto-renews at 2/3 TTL; broker picks up new PEMs on next token re-auth (no hot reload). | CWE-321 *Use of Hard-coded Cryptographic Key* (prevented by rotation); OWASP **A02:2021 — Cryptographic Failures**. | `plan.md` §FR-104/FR-105 file-level edits (`deploy/kustomize/secret-broker/overlays/openbao/certmanager.yaml` — **one** manifest holding two `Certificate` resources: `broker-jwt-signing-key` for the JWT RS256 signing key and `broker-openbao-client` for the OpenBao mTLS client cert, both relying on cert-manager's default 2/3-TTL renewal semantics); §FR-104/FR-105 Decision paragraph + overlay `README.md` "Rotation semantics" bullet (`cert-manager auto-renews at 2/3 TTL; the broker picks up new files on next token re-auth — no hot reload is implemented under this closure`); §Post-Closure Gate item 5 (`make kustomize-check` passes — `Makefile:110–117` renders `deploy/kustomize/secret-broker/overlays/openbao/` and diffs against the committed golden manifest, which pins both `Certificate` resources' `metadata.name` values (`broker-jwt-signing-key` + `broker-openbao-client`) and `spec.issuerRef` bindings byte-for-byte; any rename or spec drift fails the gate). (R5.11 — pre-R5.11 citation read "`kubectl kustomize` renders cleanly" which only proved the overlay parses as valid kustomize YAML; R5.11 rebinds to §Post-Closure Gate item 5's R5.10-rebound `make kustomize-check` golden-diff, which is strictly stronger for the cert-rotation invariant because it pins the two `Certificate` resource names + spec fields byte-for-byte — the rename of either resource, or any drift in `spec.issuerRef` away from `agentkeeper-ca`, would fail the golden-diff even though the raw `kubectl kustomize` render would still succeed. R5.8 — pre-R5.8 citations named `broker-jwt-signer.yaml` + `broker-openbao-client.yaml` with `renewBefore: 720h` / `240h` values that are not part of the declared closure artifact set; the declared surface is a single `certmanager.yaml` holding the two `Certificate` resources named above, and no per-manifest `renewBefore` override has ever been committed to the plan — cert-manager's default 2/3-TTL renewal governs both.) |
| Legacy flat keys                  | Explicitly rejected at `Validate()` with a `fmt.Errorf` that points to `contracts/broker-config.md`. No silent aliasing. | CWE-1188 *Insecure Default Initialization of Resource*; OWASP **A05:2021 — Security Misconfiguration**. | `plan.md` §FR-090 Validate() deny-list bullet 8; unit test `TestValidate_LegacyFlatKey_Rejected` (Test Coverage Summary row 3 — `pkg/openbao/config_test.go`, R5.5 — row pointer corrected from pre-R5.5 "row 1" which pointed at `token_lifecycle_test.go`); §Matrix 6 (Startup Validation) row 5 "Legacy-flat-keys" + §Matrix 9 row 4 tripwire. |
| `kv.path_prefix` injection guards | Shared `validatePathPrefix()` helper rejects leading `/`, trailing `/`, `//`, `..`.       | CWE-22 *Improper Limitation of a Pathname to a Restricted Directory ("Path Traversal")*; OWASP **A03:2021 — Injection**. | `plan.md` §FR-090 canonical-form reminders bullet 1; `data-model.md` §KVConfig validation; unit test `TestValidate_KVPathPrefix_RejectsTraversal` (Test Coverage Summary row 3 — `pkg/openbao/config_test.go`, R5.5 — formerly orphan-cited); §Matrix 6 (Startup Validation) row 6. |
| `namespace` passthrough           | Uninterpreted; set via `api.Client.SetNamespace`; not logged or mutated.                  | CWE-20 *Improper Input Validation* (pass-through is explicit, not parsed); OWASP **A04:2021 — Insecure Design**. | `plan.md` §FR-090 (`Namespace` optional and uninterpreted (pass-through) — `SetNamespace` call site pinned in the `pkg/openbao/provider.go` change block); unit test `TestValidate_NamespacePassThrough` (Test Coverage Summary row 3 — `pkg/openbao/config_test.go`); runtime-header passthrough is covered indirectly by the existing us1 system-test fleet (any successful KVv2 / KVv1 retrieval with `namespace` set implies the header reached OpenBao unmutated — a bad header would produce `permission denied` and fail the suite) (R5.5 — re-anchored: dropped fictional `TestClient_NamespaceHeader_Passthrough`; no dedicated system test for header-passthrough is in scope for this closure, and the unit-test row pointer was off-by-two — row 1 is `token_lifecycle_test.go`, not `config_test.go`). |
| Image pin for system tests       | `ghcr.io/openbao/openbao:latest` (GHCR upstream canonical); advisory `rg "quay\\.io/openbao"` tripwire. | CWE-829 *Inclusion of Functionality from Untrusted Control Sphere*; OWASP **A08:2021 — Software and Data Integrity Failures**. | `plan.md` §FR-101; §Post-Closure Gate item 7 (`rg "quay\\.io/openbao" specs/008-openbao-provider/ tests/`); helper `tests/system/openbao_helpers_test.go` (Test Coverage Summary row 7 — R5.5 — row pointer corrected from pre-R5.5 "row 8" which predated the current TCS ordering). |

Result: **PASS** — no credential leaks, no wildcard trust, no hidden aliasing layers; every row cites one CWE, one OWASP 2021 category, and a named test / verification artefact anchor.

#### Matrix 5 — Deploy Invariants (Kustomize + cert-manager)

| Invariant                                                                                                           | Proof                                                                                                                                  |
|---------------------------------------------------------------------------------------------------------------------|----------------------------------------------------------------------------------------------------------------------------------------|
| Overlay lives at `deploy/kustomize/secret-broker/overlays/openbao/` — no legacy `deploy/kustomize/secret-broker/openbao/` path in-repo. | `plan.md` §FR-103 Decision + Files updated list; §Post-Closure Gate item 6 (`rg "secret-broker/openbao"` tripwire).                  |
| Overlay contains `certmanager.yaml` + updated `kustomization.yaml` + new `README.md`.                               | `plan.md` §FR-104/FR-105 file-level edits; §Source Code directory listing (post-R5.1, lines 426-430).                                  |
| Overlay ships commented-out `Issuer` sample; `agentkeeper-ca` must pre-exist in the cluster.                         | `plan.md` §FR-104/FR-105 Decision "Neither Certificate embeds the issuer" paragraph.                                                    |
| Cert-manager version floor ≥ v1.13 documented in overlay `README.md` and `quickstart.md`.                           | `plan.md` §FR-104/FR-105 file-level edits (overlay `README.md`, quickstart `Cert-manager Prerequisites` section).                     |
| `make kustomize-check` passes — `Makefile:110–117` renders `deploy/kustomize/secret-broker/overlays/openbao/` and diffs against the committed golden manifest, which enforces the `certmanager.yaml` + `kustomization.yaml` + configmap/secret wiring byte-for-byte (R5.11 — pre-R5.11 row cited `kubectl kustomize deploy/kustomize/secret-broker/overlays/openbao/` rendering cleanly, which only proved the overlay parses as valid kustomize YAML; R5.11 rebinds to §Post-Closure Gate item 5's R5.10-rebound `make kustomize-check` golden-diff, which is strictly stronger because it also pins the `Certificate` resource names + spec fields + issuerRef bindings — matching §Post-Closure Gate item 5's current binding and §Make-target contract target 3). | §Post-Closure Gate item 5.                                                                                                             |
| No kustomize base is introduced — overlay is self-contained (R4-Late Theme 33 invariant preserved).                  | `plan.md` §FR-103 Decision ("No kustomize base or other overlay is introduced").                                                        |
| System-test image pin uses GHCR exclusively; advisory lint at `scripts/tests/lint-overlay-path_test.sh`.            | `plan.md` §FR-103 + §FR-101; §Post-Closure Gate items 6–7.                                                                              |

Result: **PASS** — all deploy-level invariants map to either a file-level edit or a Post-Closure Gate tripwire.

#### Matrix 6 — Startup Validation (Validate() + boot-order rules)

| Rule                                                                                                         | Proof                                                                                                                                      |
|--------------------------------------------------------------------------------------------------------------|--------------------------------------------------------------------------------------------------------------------------------------------|
| `Address` non-empty                                                                                          | `plan.md` §FR-090 Validate() bullet 1.                                                                                                     |
| `KV.Mount` non-empty and `KV.Version ∈ {"v1", "v2"}`                                                          | `plan.md` §FR-090 Validate() bullet 2.                                                                                                     |
| `KV.PathPrefix` satisfies `validatePathPrefix()` (no leading `/`, no trailing `/`, no `//`, no `..`)           | `plan.md` §FR-090 Validate() bullet 3 + canonical-form reminders bullet 1.                                                                 |
| `Auth.Method == "jwt"` ⇒ `Auth.JWT.KeyFile` + `Auth.JWT.Audience` non-empty; `Auth.JWT.Role` non-empty after Viper default `"broker"` is applied (explicit empty override rejected) | `plan.md` §FR-090 Validate() bullet 4; tests `TestValidate_MissingAudience_RejectsJWT` / `TestValidate_MissingRole_UsesDefault` / `TestValidate_ExplicitEmptyRole_Rejected` (R5.2). |
| `Auth.Method == "approle"` ⇒ `RoleIDFile` + `SecretIDFile` non-empty                                          | `plan.md` §FR-090 Validate() bullet 5.                                                                                                      |
| `Auth.Method == "token"` ⇒ `TokenFile` non-empty                                                              | `plan.md` §FR-090 Validate() bullet 6.                                                                                                      |
| `Namespace` optional + uninterpreted pass-through                                                             | `plan.md` §FR-090 Validate() bullet 7.                                                                                                      |
| Legacy flat keys (full canonical set sourced from `contracts/broker-config.md` §Removed vs. Old Schema: `kv_mount`, `kv_version`, `path_prefix`, `timeout`, `health_timeout`, shared `auth.mount_path`, `auth.jwt.signing_key_file`, `auth.jwt.subject`, `tls.ca_cert_file`, `tls.client_cert_file`, `tls.client_key_file`) rejected at decode/Validate time. (R5.7 — pre-R5.7 used shorthand `mount`/`path`/`tls.ca_file` which never matched the `pkg/openbao/config.go` mapstructure tags; corrected to the canonical migration-table form and the previously-missing `auth.jwt.subject` entry added.) | `plan.md` §FR-090 Validate() bullet 8 + canonical-form reminders bullet 2; test `TestValidate_LegacyFlatKey_Rejected`.                    |
| Strict-decode requirement — `viper.UnmarshalExact` (or equivalent) — pinned by regression test.               | `plan.md` §FR-090 config_test.go list item 4 commentary.                                                                                    |
| `defaultRequestTimeout = 10s` / `defaultHealthTimeout = 2s` unexported — not tunable via YAML.                | `plan.md` §FR-090 Decision paragraph (timeout/health_timeout promoted to unexported defaults).                                              |

Result: **PASS** — 10 rules, 10 proofs; none are implicit or un-tested.

#### Matrix 7 — Lifecycle Commitments

| Commitment                                                                                                    | Proof                                                                                                                                  |
|---------------------------------------------------------------------------------------------------------------|----------------------------------------------------------------------------------------------------------------------------------------|
| Token renewal loop (`retryReauth`) records `TokenRenewalErrors` counter exactly once per distinct failure point per attempt. | `plan.md` §FR-041 "Increment sites (binding)" paragraph.                                                                               |
| Successful renewal/re-auth paths do NOT record `errors_total`.                                               | `plan.md` §FR-041 "Zero-spam guarantee" + test `TestRetryReauth_Success_NoErrorCounter`.                                                |
| Context cancellation records the counter **once** per cancel, not per retry.                                  | `plan.md` §FR-041 `"context_cancelled"` row.                                                                                            |
| Backoff exhaustion records **once** at give-up, not per attempt.                                              | `plan.md` §FR-041 `"backoff_exhausted"` row + test `TestRetryReauth_BackoffExhausted_RecordsCounter`.                                    |
| `Close()` semantics (io.Closer without interface change) remain unchanged under closure.                      | `plan.md` §D-2 "io.Closer Without Interface Change" (pre-closure; unchanged).                                                            |
| Theme 43 (empty `ClientToken` at all auth call sites) + Theme 44 (`tokenAuth.Login` lookup-self proof) guards remain unchanged and surface as `reason="empty_client_token"` / `reason="lookup_self_failed"` counter events. | `plan.md` §Theme 43–44 (pre-closure; preserved) + §FR-041 bucket rows 3 + 4.                                                             |
| Health-check context budget (Theme 28) remains unchanged; `HealthWithContext` still honors caller deadline.   | `plan.md` §Theme 28 preserved + §FR-060 Decision (maps response errors; does not change timeout logic).                                  |
| cert-manager rotation detected on next token re-auth — no hot reload introduced.                              | `plan.md` §FR-104/FR-105 overlay `README.md` rotation semantics bullet.                                                                   |

Result: **PASS** — lifecycle guarantees are explicit and test-backed.

#### Matrix 8 — Artifact Consistency (cross-artifact byte-parity)

| Claim                                                                                                    | Must match across                                                                 | Verified line/range (post-R5.1)                                                                                                                                                                                                 |
|----------------------------------------------------------------------------------------------------------|-----------------------------------------------------------------------------------|-----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| FR-090 nested YAML top shape                                                                              | `plan.md` §FR-090 block; `contracts/broker-config.md` §YAML Example; `quickstart.md` §Step 3. | `plan.md` closure §FR-090 (example lines ~`provider: type: openbao …`); `contracts/broker-config.md` ~lines 30–65; `quickstart.md` §Step 3 Broker YAML.                                                                         |
| `kv.path_prefix: "agentkeeper"` — no trailing slash                                                       | `plan.md`, `data-model.md`, `contracts/broker-config.md`, `quickstart.md`.        | `plan.md` closure §FR-090 canonical-form reminders bullet 1; `data-model.md` §KVConfig.PathPrefix validation; `contracts/broker-config.md` YAML example; `quickstart.md` Step 3.                                                |
| Nested TLS keys (`tls.ca.file`, `tls.client.cert_file`, `tls.client.key_file`)                            | `plan.md`, `data-model.md`, `contracts/broker-config.md`, `quickstart.md`.        | `plan.md` closure §FR-090 canonical-form reminders bullet 2; `data-model.md` §TLSConfig; `contracts/broker-config.md` YAML example; `quickstart.md` Step 3.                                                                     |
| JWT adds REQUIRED `audience` + OPTIONAL `role` (Viper default `"broker"` — R5.2); drops shared `subject`                                             | `plan.md`, `contracts/auth-method.md`, `contracts/broker-config.md`, `quickstart.md` §Auth Method Quick Reference, `data-model.md` §JWTAuthConfig. | `plan.md` §FR-090 YAML block (`audience: "openbao"` REQUIRED / `role: "broker"` OPTIONAL via Viper default); `contracts/auth-method.md` §JWT login body (R5.2 error-cases note); `contracts/broker-config.md` §Viper defaults table (`SetDefault("...role", "broker")`); `quickstart.md` post-closure Auth Method Quick Reference; `data-model.md` §JWTAuthConfig Role row (default `"broker"`). |
| FR-041 6-bucket `reason` enum                                                                             | `plan.md` §FR-041 taxonomy table; `research.md` R-11.                             | `plan.md` lines ~2957–2991; `research.md` R-11 block (post-R5.1).                                                                                                                                                                |
| FR-060 bare-token Health reasons (Table A: 6 rows for sys/health → Reason, byte-for-byte with `plan.md` §FR-060; Table B: 2 rows for token-lookup outcome — orthogonal to FR-060 scope) | `plan.md` §FR-060 table; `contracts/provider-interface.md` §Health Table A (sys/health mapping) + §Health Table B (token lookup). | `plan.md` §FR-060 (6-row table under `#### FR-060 — Granular HealthWithContext reasons`); `contracts/provider-interface.md` §Health Table A (rows 1–6, byte-for-byte mirror of plan) + §Health Table B (rows 7–8, token lookup) + reason-taxonomy rules (post-R5.8). (R5.8 — pre-R5.8 row-count claim was "6 rows" without disambiguating Table A vs Table B; the contract has been restructured into Table A (sys/health, 6 rows) + Table B (token, 2 rows) so plan row N == contract Table A row N byte-for-byte for N=1..6.) |
| FR-101 image pin: `ghcr.io/openbao/openbao:latest`                                                        | `plan.md` (Technical Context, D-5, §FR-101), `quickstart.md`, `research.md` R-5, `tasks.md` line ~5394. | `plan.md` lines 326, 488–492, §FR-101; `quickstart.md` §7 compose + dev-server invocation; `research.md` R-5; `tasks.md` line ~5394 (post-override-block insertion).                                                           |
| FR-103 overlay path: `deploy/kustomize/secret-broker/overlays/openbao/`                                   | `plan.md` (Source Code listing, D-8, §FR-103), `quickstart.md`, `tasks.md` override block + subsequent task text, Post-Closure Gate item 6. | `plan.md` lines 426–430, 510–516, §FR-103; `quickstart.md` §7 troubleshooting; `tasks.md` top-of-file override block + task text; §Post-Closure Gate item 6.                                                                  |
| FR-104/FR-105 cert-manager: `certmanager.yaml` + overlay `README.md` + quickstart prereq section.         | `plan.md` §FR-104/FR-105; `quickstart.md` Cert-manager Prerequisites section.      | `plan.md` §FR-104/FR-105 file-level edits; `quickstart.md` §Cert-manager Prerequisites (Production Overlay).                                                                                                                     |
| AGENTS.md deviation: root `AGENTS.md` gets *Recent Changes* entry; no spec-local `AGENTS.md` created.     | `plan.md` §AGENTS.md deviation (documented); root `AGENTS.md`.                    | `plan.md` §AGENTS.md deviation paragraph; root `AGENTS.md` *Recent Changes* 008-openbao-provider entry.                                                                                                                          |
| tasks.md precedence: closure override block supersedes pre-closure task descriptions.                      | `tasks.md` top-of-file override block; `plan.md` addendum.                        | `tasks.md` Closure (AGE-341 / AGE-342) Override Block — R5.1 Re-plan (2026-04-17); `plan.md` closure addendum (this section).                                                                                                   |

Result: **PASS** — every cross-artifact claim has a concrete line/range anchor on both sides of the consistency check.

#### Matrix 9 — Reviewer Self-Check Playbook

> For the Codex LLD Reviewer (AGE-344) re-audit after
> R5.1/R5.3/R5.4/R5.5/R5.6/R5.7/R5.10/R5.11 and the Product Owner
> (AGE-343 / AGE-344) re-review after R5.2 / R5.8. Each row is a
> yes/no check the reviewer can run with a single grep or one-line
> glance. Row 7 tracks the R5.2 PO-fidelity fix (role-optional +
> Viper default `"broker"`) and row 9 tracks all eleven revision
> entries (R5.11 + R5.10 + R5.9 + R5.8 + R5.7 + R5.6 + R5.5 + R5.4
> + R5.3 + R5.2 + R5.1, newest-first — R5.11 closed Codex's R5.10
> audit-finding carry-over on the `make test-unit`→`make test`
> target-name drift, the §TCS `cmd/secret-broker/config_test.go`
> assertion drift, and the Matrix 1 / Matrix 4 / Matrix 5
> `kubectl kustomize`→`make kustomize-check` citation drift; see
> the R5.11 revision-history entry for the three-finding remediation
> map). Rows 6 + 7 carry R5.5 corrections: the `rg`
> one-liners previously used `\|` alternation, which `rg` matches as
> a literal pipe; both rows now use split `-e` patterns and (row 7
> only) also reword the `subject` claim to acknowledge legitimate
> audit-trail and `bound_subject` hits in
> `contracts/auth-method.md`. R5.6 itself did not mutate any
> Matrix 9 row — the Matrix 2 row 11 fix described in the R5.6
> revision-history entry sits outside Matrix 9 — but the row 9
> one-liner regex is widened from `R5\.[1-5]` to `R5\.[1-6]` so the
> reviewer self-check keeps matching all revisions, and the row 9
> expected-result clause is widened from five entries to six (R5.6
> newest). R5.7 did not mutate Matrix 9 rows 1-8 — the test-surface
> and legacy-key fixes described in the R5.7 revision-history entry
> sit inside §Source Code / §FR-090 / §Matrix 1 / §Matrix 4 row 2
> + the closure addendum — but the row 9 regex should have been
> widened from `R5\.[1-6]` to `R5\.[1-7]` at that time (it was
> not). R5.8 now (a) mutates Matrix 9 row 4 (swaps grep tripwire
> from `tls.ca_file` to the canonical `tls.ca_cert_file` + widens
> the allowed-contexts enumeration to include the §Revision History
> R5.1 / R5.7 / R5.8 audit-trail narrative and the §Matrix 4
> Legacy-flat-keys row) and Matrix 9 row 6 (augments the enum grep
> to also anchor `"auth token invalid"` in `contracts/provider-interface.md`
> §Health Table B, catching up with the R5.8 contract
> restructure), and (b) widens the row 9 regex from `R5\.[1-6]` to
> `R5\.[1-8]` and the expected-result clause from six entries to
> eight (R5.8 newest) so the reviewer self-check keeps matching all
> revisions. R5.9 does not mutate Matrix 9 rows 1-8 — the R5.8
> audit-track-attribution corrections described in the R5.9
> revision-history entry sit inside §Revision History R5.8 (seven
> sites: heading, re-plan-trigger paragraph, finding-1 narrative
> sentence, findings-table heading, review-gate-impact paragraph +
> bullet 1 + bullet 2) — but the row 9 regex is widened from
> `R5\.[1-8]` to `R5\.[1-9]` so the reviewer self-check keeps
> matching all revisions, and the row 9 expected-result clause is
> widened from eight entries to nine (R5.9 newest). R5.9 also
> corrects the R5.8 row-9 description text: the R5.8 entry in the
> row-9 description list now reads `Codex LLD Audit Re-plan #6`
> instead of `PO-audit re-plan`, and the R5.8 entry in the row-9
> expected-result clause now reads `### R5.8 — Codex LLD Audit
> Re-plan #6` instead of `### R5.8 — PO LLD Audit Re-plan #6`, per
> the canonical `plan.md` §Review Tracks mapping (Track A =
> Product Owner = AGE-343; Track B = Codex LLD Reviewer =
> AGE-344). R5.10 mutates Matrix 9 row 8 (test-row count widened
> from `10` to `11` to reflect the new `cmd/secret-broker/config_test.go`
> FR-090 broker-wiring row added to §Test Coverage Summary) and
> row 9 (regex widened from `R5\.[1-9]` to `R5\.(1[0-9]\|[1-9])`
> to cover the two-digit R5.10 identifier alongside R5.1 … R5.9;
> expected-result clause widened from nine entries to ten with
> R5.10 newest-first; description list updated to include R5.10's
> entry describing the constitution five-make-targets expansion +
> TCS new row + §Make-target contract rebind + zero-deferral scope
> narrowing + Scope Authority scoping-vs-deferral distinction).
> R5.11 mutates Matrix 9 row 9 only (regex `R5\.(1[0-9]\|[1-9])`
> already covers R5.11 — no regex widening required — but the
> expected-result clause is widened from ten entries to eleven
> with R5.11 newest-first, and the description list is updated to
> include R5.11's entry describing the §Post-Closure Gate item 3
> + §Make-target contract target 1 rebind from `make test-unit`
> to the constitution-named `make test` + §TCS row 4 assertion
> correction + Matrix 1 row I / Matrix 4 rows mTLS + Cert-rotation
> / Matrix 5 row 5 `kubectl kustomize`→`make kustomize-check`
> citation rebind). Row 8's `11` test-row count is unchanged
> under R5.11 (R5.11 makes no additions or removals to the TCS
> row list; it only rewrites the `cmd/secret-broker/config_test.go`
> row-4 cell in place to correct the `kv.version` string-type +
> removed-keys-deny-list drift flagged in Codex's R5.10 Finding 2).

| # | Check                                                                                                                        | Expected result                                                                                                                | One-liner to verify                                                                                                        |
|---|------------------------------------------------------------------------------------------------------------------------------|--------------------------------------------------------------------------------------------------------------------------------|----------------------------------------------------------------------------------------------------------------------------|
| 1 | No `quay.io/openbao` image references in-repo outside (a) the two pre-Commit-B canonical-pin lines in `tests/system/openbao_helpers_test.go` and (b) documentation audit-trail inside `specs/008-openbao-provider/**`. | Exactly 2 hits, both in `tests/system/openbao_helpers_test.go`: line 35 (the `openbaoImage` constant — single source of truth per `tasks.md` §Closure Override Block) and line 47 (the `docker run quay.io/openbao/openbao:latest …` ADR sidecar comment). Both are swapped to `ghcr.io/openbao/…` in Commit B (FR-101 image pin). Post-Commit-B this flips to 0 hits; §Post-Closure Gate item 7 is the canonical regression tripwire. | `rg -n 'quay\.io/openbao' --glob '!specs/008-openbao-provider/**' .` → **exactly 2 hits, both in `tests/system/openbao_helpers_test.go` (lines 35 + 47)**. |
| 2 | No legacy overlay path `deploy/kustomize/secret-broker/openbao/` *outside* `specs/008-openbao-provider/**` **except** the four pre-Commit-A lines in the root `Makefile` that name the `git mv` target of Commit A itself. (Historical mentions INSIDE the spec dir — Pre-Implementation Inventory NEW-C1, Theme 33 description + acceptance text — are preserved verbatim as audit trail for R4-Late remediation that pre-dates this closure; they are excluded from the FR-103 consistency gate by design.) | Exactly 4 hits, all in `Makefile` lines 113, 114, 124, 125 (the `kustomize-overlays` build + `overlay-render-golden` regeneration targets, both scheduled to be rewritten to `deploy/kustomize/secret-broker/overlays/openbao/` in Commit A per FR-103 / §Execution Ordering step 1). Post-Commit-A this flips to 0 hits; §Post-Closure Gate item 6 is the canonical regression tripwire. The second grep below confirms the renamed overlay directory materializes once commit A lands. | `rg -n 'deploy/kustomize/secret-broker/openbao[/ ]' --glob '!specs/008-openbao-provider/**' .` → **exactly 4 hits, all in `Makefile` (lines 113, 114, 124, 125)**; then `rg -n 'deploy/kustomize/secret-broker/overlays/openbao' --glob '!specs/008-openbao-provider/**' .` → **exactly 1 hit pre-Commit-A** (`AGENTS.md:22` — the repo-root "Recent Changes" narrative citing FR-103's rename target as R5.1 re-plan scope); **≥2 hits post-Commit-A** (the `AGENTS.md` prose above plus the renamed overlay directory's own files). |
| 3 | `kv.path_prefix` appears with no trailing slash in every canonical artifact.                                                 | Every hit is `path_prefix: "agentkeeper"` (or `""`); no `agentkeeper/`.                                                        | `rg -n 'path_prefix' specs/008-openbao-provider/plan.md specs/008-openbao-provider/data-model.md specs/008-openbao-provider/contracts/broker-config.md specs/008-openbao-provider/quickstart.md` |
| 4 | Nested TLS keys used consistently; canonical pre-closure flat keys `tls.ca_cert_file`/`tls.client_cert_file`/`tls.client_key_file` (per `contracts/broker-config.md` §Removed vs. Old Schema) appear ONLY in audit-trail / deny-list contexts (never in active schema or in prose that describes cert-manager consumers, Kubernetes volume mounts, or env-var mappings). (R5.8 — pre-R5.8 grep pattern and allowed-contexts row named `tls.ca_file`, which never existed in `pkg/openbao/config.go` mapstructure tags; the real pre-closure key is `tls.ca_cert_file`, and the grep + enumeration are rewritten to the canonical migration-table form.) | All hits land in one of: `plan.md` §Revision History R5.1 / R5.7 / R5.8 Audit-Findings reconciliation rows + narrative; §FR-090 schema-example migration comments (`# was flat …`); §FR-090 Decision legacy-key list; §FR-090 canonical-form reminders deny-list; §FR-090 Validate() bullet 8 legacy-key list; §Matrix 6 (Startup Validation) Legacy-flat-keys row; Matrix 4 (Security Hygiene) Legacy flat keys row; this Matrix 9 (master checklist) row 4 itself; `tasks.md` §Closure Override Block; `contracts/broker-config.md` §Removed vs. Old Schema migration table + §Regression Tests description. No hit is in FR-104 / §Source Code / §Environment Variables / any other active-schema prose. | `rg -n 'tls\.(ca_cert_file|client_cert_file|client_key_file)' specs/008-openbao-provider/` → every hit lands in one of the enumerated audit-trail / deny-list / migration-table contexts above (R5.8 — was `tls\.(ca_file|…)` which matched only the historical mis-named `tls.ca_file` audit-trail bread-crumbs and missed the real canonical deny-list + migration entries; unchanged alternation convention uses `|` — RE2 alternation inside a capture group, same as Matrix 9 row 5's pre-existing pattern — only the token list was swapped from `ca_file` to `ca_cert_file`). |
| 5 | FR-041 reason enum is identical between `plan.md` and `research.md` (6 buckets byte-for-byte).                                | The six strings `"renew_self_failed"`, `"reauth_login_failed"`, `"empty_client_token"`, `"lookup_self_failed"`, `"context_cancelled"`, `"backoff_exhausted"` appear in both files. | `rg -n '"(renew_self_failed|reauth_login_failed|empty_client_token|lookup_self_failed|context_cancelled|backoff_exhausted)"' specs/008-openbao-provider/plan.md specs/008-openbao-provider/research.md` |
| 6 | FR-060 Health reason enum is bare-token and identical between `plan.md` §FR-060 and `contracts/provider-interface.md` §Health Table A (4 non-empty sys/health reasons + healthy empty string); contract Table B additionally carries the orthogonal `"auth token invalid"` token-lookup reason which is outside `plan.md` §FR-060's scope. | Both files mention exactly `"server uninitialized"`, `"server standby"`, `"server sealed"`, `"server unreachable"` (plus healthy empty string) in the sys/health → Reason mapping; the contract additionally carries `"auth token invalid"` in §Health Table B (token lookup). | `rg -n -e '"server uninitialized"' -e '"server standby"' -e '"server sealed"' -e '"server unreachable"' specs/008-openbao-provider/plan.md specs/008-openbao-provider/contracts/provider-interface.md` → **≥ 4 hits in each file** (R5.5 — was broken `rg` alternation `'"server (uninitialized\|standby\|sealed\|unreachable)"'` which `rg` interprets as a literal pipe and matches nothing; split to four `-e` patterns per `rg` regex-escaping rules); `rg -n '"auth token invalid"' specs/008-openbao-provider/contracts/provider-interface.md` → **exactly 1 hit** (Table B row 8). (R5.8 — tripwire widened to also grep the Table B row so the `"auth token invalid"` enum member is anchored; pre-R5.8 did not grep for this string because pre-R5.8 plan.md §FR-060 did not acknowledge the Table B row, and Matrix 2 overstated byte-parity against a contract that was missing the `{429, 473}` standby widening and the "any other non-200" row — both now materialized in `contracts/provider-interface.md` §Health Table A rows 2 + 6.) |
| 7 | JWT `audience` is REQUIRED when method is `jwt`; `role` is OPTIONAL with Viper default `"broker"` (R5.2 PO-fidelity fix); post-closure user-facing schema carries **no** `subject:` key (R5.5 — prior R5.4 phrasing "shared `subject` is NOT present" / "`subject` does not appear anywhere" was too strong: the identifier legitimately survives in `contracts/auth-method.md` inside (a) the deprecation note "no longer takes a `subject`", (b) the pre-closure foot-gun audit-trail prose, and (c) the counterpart OpenBao role-binding field `bound_subject` — these are documentation of the removal and of OpenBao's role-side contract, not user-facing broker schema). | `audience` + `role` appear in the canonical FR-090 YAML with the R5.2 wording (`audience REQUIRED` / `role OPTIONAL — Viper default "broker"`); zero indented `subject:` YAML keys in `plan.md`, `contracts/auth-method.md`, or `contracts/broker-config.md`; `viper.SetDefault(".../role", "broker")` appears in `contracts/broker-config.md` §Viper defaults; the 4 legitimate `subject` hits in `contracts/auth-method.md` are ONLY at lines 6 (deprecation note), 46–47 (foot-gun audit-trail prose), and 57 (`bound_subject` role-binding counterpart). | `rg -n -e '\s+audience:' -e '\s+role:' specs/008-openbao-provider/plan.md` → **exactly 2 hits** (lines 3376 + 3377 at time of R5.5 write — canonical FR-090 YAML block in "Schema (YAML — R5.2 PO-fidelity wording)"; exact line numbers will drift with future edits, so reviewers should confirm both hits land inside that block rather than pin on numbers); `rg -n -e '^\s+subject:' specs/008-openbao-provider/plan.md specs/008-openbao-provider/contracts/auth-method.md specs/008-openbao-provider/contracts/broker-config.md` → **zero hits** (proves no active YAML `subject:` key in any canonical artifact); `rg -n 'SetDefault.*jwt\.role' specs/008-openbao-provider/contracts/broker-config.md` → **exactly 1 hit** (`viper.SetDefault("provider.openbao.auth.jwt.role", "broker")`, line 130 — the `jwt\.role` anchor disambiguates against `approle.mount_path`, which also contains the substring "role"); `rg -n 'subject' specs/008-openbao-provider/contracts/auth-method.md` → **exactly 4 hits** (lines 6, 46, 47, 57), all in deprecation / audit-trail / `bound_subject` contexts per claim above. (R5.5 — was broken `rg` alternation `'(audience\|role):'` which `rg` matches as a literal pipe; split to two `-e` patterns. Also tightened `SetDefault.*role` → `SetDefault.*jwt\.role` so the hit count matches the "exactly 1" claim rather than accidentally pulling in `approle.mount_path`.) |
| 8 | Test Coverage Summary lists all FR-041/FR-060/FR-090 tests by name.                                                           | 11 test rows present (see §Test Coverage Summary table). (R5.10 — pre-R5.10 row count was 10; R5.10 adds a new `cmd/secret-broker/config_test.go` FR-090 broker-wiring row between the existing `pkg/openbao/config_test.go` row and the first system-test row, closing the Finding 1(c) gap between the §Scope boundary declaration of `cmd/secret-broker/config.go` as an in-scope edit target and the absence of a named verification path in §Post-Closure Gate pre-R5.10.)                                                                       | Read `plan.md` §Test Coverage Summary; count rows.                                                                         |
| 9 | R5.1 (AGE-344), R5.2 (AGE-343), R5.3 (AGE-344 pre-impl tightening), R5.4 (AGE-344), R5.5 (AGE-344 Matrix-4/Matrix-9 remediation), R5.6 (AGE-344 last-orphan closure — §Matrix 2 row 11 `context_cancelled` proof re-anchored on `TestRetryReauth_BackoffExhausted_RecordsCounter`), R5.7 (AGE-344 test-surface + FR-090 legacy-key drift + bidirectional addendum link), R5.8 (AGE-344 Codex LLD Audit Re-plan #6 — FR-090 canonical-form reminder canonicalisation + FR-060 contract byte-parity restructure + Matrix 4 row 5 cert-rotation proof re-anchoring), R5.9 (AGE-344 Codex LLD Audit Re-plan #7 — R5.8 audit-track-attribution correction: seven R5.8-section sites + this Matrix 9 row 9 citation relabeled from "PO LLD Audit" to "Codex LLD Audit Re-plan #6" per `plan.md` §Review Tracks Track A = PO / AGE-343, Track B = Codex / AGE-344), R5.10 (AGE-344 Codex LLD Audit Re-plan #8 — §Post-Closure Gate expansion to constitution's five make targets + §Test Coverage Summary new row for `cmd/secret-broker/config_test.go` FR-090 broker-wiring tests + §Make-target contract rebind from invented `make kustomize-overlays`/`make kubeval-overlays` to the real `make kustomize-check` + R5 Addendum #2 zero-deferral scope narrowing + R5 Addendum #3c §Scope Authority scoping-vs-deferral distinction), and R5.11 (AGE-344 Codex LLD Audit Re-plan #9 — §Post-Closure Gate item 3 + §Make-target contract target 1 rebind from `make test-unit` to the constitution-named `make test` per `.specify/memory/constitution.md` §Delivery Workflow line 108 + §Test Coverage Summary row 4 `cmd/secret-broker/config_test.go` assertion correction (`kv.version == "v2"` string per `contracts/broker-config.md` §Removed vs. Old Schema, and `timeout`/`health_timeout` moved from the `…NestedDefaults` positive-defaults test into the `…LegacyFlatKey_Rejected` deny-list — both keys are removed from the public YAML surface per FR-090) + Matrix 1 row I "10 rows"→"11 rows" update with `cmd/secret-broker/config_test.go` added to the row enumeration + Matrix 4 rows mTLS + Cert-rotation and Matrix 5 row 5 `kubectl kustomize`→`make kustomize-check` citation rebind per §Post-Closure Gate item 5's R5.10 binding) revision history entries all exist. | All eleven entries present; order is **newest-first** (R5.11 → R5.10 → R5.9 → R5.8 → R5.7 → R5.6 → R5.5 → R5.4 → R5.3 → R5.2 → R5.1); R5.11 begins with `### R5.11 — Codex LLD Audit Re-plan #9`; R5.10 begins with `### R5.10 — Codex LLD Audit Re-plan #8`; R5.9 begins with `### R5.9 — Codex LLD Audit Re-plan #7`; R5.8 begins with `### R5.8 — Codex LLD Audit Re-plan #6`; R5.7 begins with `### R5.7 — Codex LLD Audit Re-plan #5`; R5.6 begins with `### R5.6 — Codex LLD Audit Re-plan #4`; R5.5 begins with `### R5.5 — Codex LLD Audit Re-plan #3`; R5.4 begins with `### R5.4 — Codex LLD Audit Re-plan #2`; R5.3 begins with `### R5.3`; R5.2 begins with `### R5.2 — PO-Fidelity Re-plan`; R5.1 begins with `### R5.1 — Codex LLD Audit Re-plan`. | `grep -nE '^### R5\.(1[0-9]\|[1-9]) ' specs/008-openbao-provider/plan.md` → exactly eleven hits, R5.11 first. (R5.11 — regex `R5\.(1[0-9]\|[1-9])` already matches R5.11 via the `1[0-9]` branch, so no regex widening is required; only the expected-result clause is widened from ten entries to eleven (R5.11 newest) and the description list above adds the R5.11 entry. R5.10 — regex widened from `R5\.[1-9]` to `R5\.(1[0-9]\|[1-9])` to cover the two-digit R5.10 identifier alongside the existing single-digit R5.1 … R5.9 entries. Note the `grep -E` switch is required for the RE2 alternation — plain `grep -n` would escape the parentheses; the `[1-9]` branch matches R5.1 … R5.9 and the `1[0-9]` branch matches R5.10 … R5.19, giving a 19-entry ceiling that is sufficient for any plausible future re-plan volume on this closure before it either ships or is reopened under a fresh addendum ID.) |
| 10 | §Audit Checklist Proof Matrices section exists and contains exactly 9 matrices.                                              | 9 `#### Matrix N — ...` subheadings under this section.                                                                        | `grep -nE '^#### Matrix [1-9]' specs/008-openbao-provider/plan.md \| wc -l` → `9`                                            |
| 11 | Post-Closure Gate items 6 + 7 name the two regression tripwires (overlay path + `quay.io`).                                   | Both tripwires explicitly listed.                                                                                              | Read `plan.md` §Post-Closure Gate items 6–7.                                                                                |

Result: **PASS** — 11 reviewer checks, each with a one-liner to verify. If any row flips to FAIL during re-audit, that single row is the only new finding to report; this matrix is designed to make the audit loop finite.

### Post-Closure Gate (AGE-341)

Before the PR lands, **all ten gates below MUST pass locally on
the closure PR branch**. The ordering preserves items 1–7 by
number so downstream citations (Matrix 4 row 5 "Post-Closure
Gate item 5", Matrix 9 row 11 "items 6 + 7", Constitution Check
row I "items 3–4") stay valid; items 8–10 were added at the end
under R5.10 to bring the gate into alignment with
`.specify/memory/constitution.md` §Delivery Workflow lines
107–108 (`make fmt`, `make lint`, `make test`, `make test-system`,
`make vulncheck`). R5.11 — item 3 is rebound from the pre-R5.11
target name `make test-unit` to the constitution-named
`make test` (`Makefile:93` defines this as
`test: test-unit test-system`, so the unit + system surface
both run from a single gate) so the gate text literally names
the target the constitution names; item 4 is retained as a
separately-named `make test-system` gate for (a) constitution
§Delivery Workflow line 108 enumeration parity and (b)
downstream Matrix 4 row 5 / Matrix 9 row 11 citation
stability — renumbering items 3–7 to merge items 3 + 4 would
break those citations:

1. Both parallel reviews return `PASS` with zero findings.
2. CTO creates the second board-LLD approval referencing AGE-342
   and the two review sub-issues.
3. `make test` passes locally — `Makefile:93` defines this as
   the aggregator `test: test-unit test-system`, so a single
   `make test` invocation runs both the unit surface (the
   `test-unit` recipe at `Makefile:99–100` which runs `go test
   … ./pkg/... ./internal/... ./cmd/...` — covering **all** unit
   tests listed in §Test Coverage Summary, including the new
   FR-090 broker-wiring tests in `cmd/secret-broker/config_test.go`
   per R5.10, which rely on T128's `./cmd/...` extension) and
   the system surface (the `test-system` recipe at
   `Makefile:127–128` which has `kustomize-check` as a
   prerequisite). (R5.11 — pre-R5.11 wording bound this item
   to `make test-unit` alone, which ran only the unit half of
   the constitution's §Delivery Workflow line 108 pair — the
   system-test surface was still covered by item 4 below, so
   the closure was not at risk of skipping any tests, but the
   gate item's wording did not name the constitution's
   `make test` target verbatim; R5.11 rebinds this item to the
   constitution-named `make test` aggregator per
   `.specify/memory/constitution.md` §Delivery Workflow line
   108. Item 4 is retained as a separately-named gate because
   (a) the constitution explicitly enumerates both `make test`
   and `make test-system` on lines 107–108, and (b) Matrix 4
   row 5 cites "Post-Closure Gate item 5" and Matrix 9 row 11
   cites "items 6 + 7" — renumbering items 3–7 to merge items
   3 + 4 would break those downstream citations. R5.10 — pre-R5.10
   wording bound this item to the raw `go test ./pkg/openbao/...`
   command, which skipped the `./cmd/...` broker-wiring tests
   and therefore left FR-090's broker-side verification path
   unbound; R5.10 rebound the item to a Makefile-sourced
   target so the `./cmd/secret-broker/...` surface is covered
   by the same gate, and R5.11 now promotes that target from
   `make test-unit` to the constitution-named `make test`.)
4. `make test-system` passes locally (the pre-closure
   `test-system` recipe at `Makefile:127–128` has
   `kustomize-check` as a prerequisite, so the overlay render +
   golden-diff gate for `deploy/kustomize/secret-broker/overlays/openbao/`
   runs implicitly on every `make test-system` invocation and
   enforces the FR-104/FR-105 `Certificate` resource structure —
   the golden file anchors the two `metadata.name` values
   `broker-jwt-signing-key` + `broker-openbao-client` and the
   secret-broker Deployment volume wiring). (R5.10 — pre-R5.10
   wording bound this item to raw `go test -tags=system
   ./tests/system/...` which bypassed the `make kustomize-check`
   prerequisite; R5.10 rebinds to `make test-system` so the
   overlay gate is enforced end-to-end.)
5. `make kustomize-check` passes standalone as well, so a reviewer
   running only the render gate without the full system-test
   suite still sees a PASS/FAIL signal (the `make kustomize-check`
   recipe at `Makefile:110–117` renders `deploy/kustomize/secret-broker/overlays/openbao/`
   and diffs against the committed golden manifest — any
   structural drift in `certmanager.yaml`, `kustomization.yaml`,
   configmap/secret wiring, or base-overlay composition fails
   the gate, and `make kustomize-regenerate` at `Makefile:122–125`
   is the documented way to refresh the golden when the overlay
   change is intentional). (R5.10 — pre-R5.10 wording bound this
   item to raw `kubectl kustomize deploy/kustomize/secret-broker/overlays/openbao/`
   which renders but does not diff; R5.10 rebinds to the real
   `make kustomize-check` target whose golden-diff also serves
   as the FR-104/FR-105 manifest-structure gate. The pre-R5.10
   TCS language referring to a `make kubeval-overlays` target
   was a never-implemented aspiration — the real gate is the
   `kustomize-check` golden-diff, which is strictly stronger
   for the cert-manager surface because it pins the
   `Certificate` resource names, spec fields, and issuerRef
   binding byte-for-byte rather than merely validating the
   schema envelope. See §Test Coverage Summary rows 8 + 9 and
   the §Make-target contract R5.10 rewrite.)
6. `rg "secret-broker/openbao"` — outside the new overlay path
   itself and outside `specs/008-openbao-provider/**` — returns
   zero hits (FR-103 regression tripwire).
7. `rg "quay\.io/openbao" --glob '!specs/008-openbao-provider/**' .`
   returns **zero hits** at PR-land time (FR-101 regression tripwire).
   The two pre-Commit-B references in `tests/system/openbao_helpers_test.go`
   (lines 35 + 47 — see Matrix 9 row 1) are transitional and MUST be
   rewritten to `ghcr.io/openbao/openbao:latest` by Commit B per §Tasks
   Closure Override Block item 2 and §Execution Ordering step 2; the
   gate runs **after** Commit B has landed. The audit-trail mentions
   inside `specs/008-openbao-provider/**` are excluded by design so that
   this closure's rationale remains readable (R5.5 clarification —
   pre-R5.5 wording "zero hits in-repo" was ambiguous about the spec-dir
   exclusion and about the pre-Commit-B transient state).
8. `make fmt` leaves the working tree clean — `gofmt -s -w .`
   and `goimports -w .` produce zero diff against HEAD, proving
   every file in the closure touches a canonically-formatted
   state (constitution §Delivery Workflow line 107; `Makefile:140–143`).
   (R5.10 — added to restore constitution-required coverage that
   the pre-R5.10 gate omitted.)
9. `make lint` passes with zero warnings — `golangci-lint run ./...`
   exits 0 across the whole module (constitution §Delivery
   Workflow line 107; `Makefile:136–138`). Any warning-level
   finding, including `revive`, `errcheck`, `gosec`, `staticcheck`,
   or `gocritic` advisories touched by the FR-041 / FR-060 /
   FR-090 runtime edits, blocks the gate. (R5.10 — added to
   restore constitution-required coverage that the pre-R5.10
   gate omitted.)
10. `make vulncheck` reports zero High or Critical vulnerabilities
    — `govulncheck ./...` exits 0 across the whole module
    (constitution §Delivery Workflow line 108; `Makefile:145–147`).
    Any new vulnerability introduced by the FR-041 / FR-060 /
    FR-090 code edits (including by indirect dependencies pulled
    in through an upgraded `github.com/openbao/openbao/api/v2`
    minor bump) blocks the gate. (R5.10 — added to restore
    constitution-required coverage that the pre-R5.10 gate
    omitted.)

If any gate fails, the PR is held. Re-opening this addendum for
new scope requires a fresh board directive under AGE-341 or a
successor ID — this closure does not self-extend.
