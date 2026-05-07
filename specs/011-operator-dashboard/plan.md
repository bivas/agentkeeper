# Implementation Plan: Operator Dashboard for Agentkeeper

**Branch**: `011-operator-dashboard` | **Date**: 2026-05-06 | **Spec**: `specs/011-operator-dashboard/spec.md`
**Input**: Feature specification from `/specs/011-operator-dashboard/spec.md`

**Parent PRD**: [AGE-1](https://github.com/bivas/agentkeeper/issues/16) ·
GH #16 · Board approval `dfc73d08-dd01-4920-a6ad-c8bd74a6b86b`
(`approve_ceo_strategy`, GRANTED 2026-05-06).

## Revision History

| Cycle | Date | Trigger | HEAD | Summary |
|------:|------|---------|------|---------|
| LLD-0 | 2026-05-06 | Initial LLD authoring under `/speckit-plan` (PE post-PRD board approval `dfc73d08-dd01-4920-a6ad-c8bd74a6b86b`). | `9e08ce85` | Three-layer LLD: (1) new `dashboard-api` BFF binary at `cmd/dashboard-api/` with `internal/dashboard/{transport,service,downstream,identity,operatorintent}` packages; (2) additive endpoints on `client-admin` (`GET /v1/clients`), `session-manager` (`GET /v1/sessions`, `DELETE /v1/sessions/{id}`) and `client-auditor` (`GET /v1/events`, `GET /v1/events/export`, retention worker); (3) React 19 + TypeScript 5.9 + Vite 7 + Mantine v8 + Tailwind v4 + SWR + Zod v4 + Vitest 4 + ESLint 9 + Prettier 3 SPA at `web/dashboard/`, served by an `nginx` static container; (4) `deploy/kustomize/dashboard/base/` overlay with NetworkPolicy ingress/egress restrictions. Track A (PO) and Track B (Codex LLD Reviewer) fanned out in same batch (sub-issues created concurrently with this commit). **Both-tracks-PASS gate:** board LLD approval is gated on Track A AND Track B each returning PASS with zero findings (any severity); either track returning NEEDS RE-PLANNING triggers an LLD-stage re-plan on its own sub-issue. LLD-stage re-plans are NOT counted against the post-implementation 5-cycle re-plan-ledger cap. |
| LLD-1 | 2026-05-06 | Track B finding remediation — Codex LLD audit FAIL on initial plan ([AGE-6](/AGE/issues/AGE-6) comment `5c44c832`) flagged 3 high / 2 medium / 1 low across action namespace, audit-export carve-out, CSV export schema, schema-delta claim, polling defaults, and Revision-History gate language. | `03a28ae8` | Spec amendment FR-102 (closed canonical action verb namespace incl. `operator.credential.{create,revoke}` and `operator.audit.export`; locks `pathrule` no-underscore form). Spec amendment FR-106 (explicit audit-export carve-out — BFF MUST emit `operator.audit.export`, auditor MUST NOT recurse). `data-model.md` §0 — schema-delta table now lists the additive composite indexes for `client-admin.clients` and `session-manager.sessions` and the new migration files. `data-model.md` §1.2 + `dashboard-api.md` §2.2 + `operator-intent-events.md` §2 — `path_rule` → `pathrule` rename. `client-auditor-additions.md` §2.2 / §2.3 — filename pattern `audit-YYYYMMDD-HHMMSS-{format}.{csv\|jsonl}` (FR-085) + CSV columns rebuilt to FR-126 (camelCase compound names, `actor.roles` joined by `;`, `source.version` removed, FR-126 ordering). `data-model.md` §3.2 / `quickstart.md` §1.5 / `frontend-stack.md` §4.3 — Sessions polling default 15 s (FR-053), Audit live-tail polling 2 s with 10-min auto-disable (FR-079/FR-082); independent prefs keys, no shared `live_polling_*`. Project structure §3 — additive composite-index migration files added under `internal/admin/postgres/migrations/` and `internal/session/postgres/migrations/`. LLD-0 Revision-History row carries the both-tracks-PASS gate language explicitly. Re-routed [AGE-6](/AGE/issues/AGE-6) to [@Codex LLD Reviewer](agent://f2a38e89-7790-46e4-9a39-014d3ea7c7b8) for the next audit cycle on the same sub-issue. |
| LLD-2 | 2026-05-06 | Track A finding remediation — Product Owner LLD review FAIL on [AGE-5](/AGE/issues/AGE-5) comment `2c5fdd62`, posted after LLD-1 commit `03a28ae8`. 8 findings: F1 action verb drift (HIGH — overlap with Track B H1, already covered in LLD-1 via FR-102 Option-B amendment); F2 `operator.audit.export` contradicts FR-105 (HIGH — overlap with Track B H2, already covered in LLD-1 via FR-106 carve-out); F3 BFF revoke-all wire shape vs spec AC-10 (MEDIUM); F4 polling cadence drift (MEDIUM — overlap with Track B M2, already covered in LLD-1); F5 frontend stack defers PRD-mandated packages (MEDIUM); F6 internal FR-ID typos `FR-046`/`FR-053` (LOW); F7 US-1 system test description omits AC-07 (LOW); F8 quickstart §3 mislabels acceptance scenarios as `AS-*` (LOW). Track A explicitly authorised consolidating remaining Track-A-only findings (F3, F5, F6, F7, F8) into a follow-up cycle. | `166c0a0` | **F3 (revoke-all wire shape)** — Option A: `dashboard-api.md` §2.3 retitled `DELETE /api/sessions/by-client/{clientId}` to mirror spec AC-10 verbatim (was `POST /api/sessions/revoke-all`). Response shape kept at `200 + {"revoked_count": N}` so the SPA's uniform fetcher boundary in `src/api/client.ts` does not need a parallel branch for `204 + custom-header`; the choice is documented in the contract. **F5 (frontend stack defers PRD-mandated packages)** — Option A: `frontend-stack.md` §1.5 retitled "PRD §3.3 visualisation / interaction packages"; Framer Motion, Recharts, `@xyflow/react`, dagre, `@dnd-kit/{core,sortable,utilities}`, `react-markdown`, `remark-gfm` installed up-front in `package.json` so PRD §3.3 "MUST use this exact stack" wording is satisfied byte-for-byte. Vite tree-shakes unused exports, so v1 bundle stays within the FR-022 / SC-009 envelope. The first feature that imports each package is responsible for adding the corresponding Vitest catching test (no free-rider exemption). **F6 (internal FR-ID typos)** — `frontend-stack.md` line 117 `TypedConfirmModal.tsx # FR-046, FR-053` → `# FR-039, FR-040`; line 118 `OneTimeSecretModal.tsx # FR-040` → `# FR-037, FR-038, FR-108`; §4.4 heading `(FR-040)` → `(FR-037, FR-038, FR-108)`; §4.5 heading `(FR-046, FR-053)` → `(FR-039, FR-040)`; `data-model.md` §4.1 `(typed confirmation per FR-046)` → `(per FR-040)`. `FR-046` no longer cited anywhere in the LLD artefacts. **F7 (US-1 test omits AC-07)** — `plan.md` Project Structure `us1_onboarding_test.go` description extended with `→ revoke API key (AC-07)` step and the matching `operator.apikey.revoke` paired-audit assertion. **F8 (quickstart §3 mislabel)** — `quickstart.md` §3 relabelled rows `AS-*` → `US-1..US-6` with an explicit AC-NN coverage column matching `plan.md` §Project Structure system-test naming. **F1 / F2 / F4 — already remediated in LLD-1 commit `03a28ae8`**; this commit references the existing remediations from those Track-B + Track-A overlap findings; no further edits required. **`plan.md` §Storage** — softened "Existing Postgres tables … unchanged" to "table schemas unchanged (0 new columns / 0 new tables)" and explicitly names the three additive composite indexes per LLD-1 §0 schema-delta table (precision fix; not a finding). Re-requesting review on both sub-issues: Track A on [AGE-5](/AGE/issues/AGE-5), Track B on [AGE-6](/AGE/issues/AGE-6) (Track B's LLD-1 remediations stand; Track-A-only deltas in this commit do not regress any Track B finding). LLD-stage re-plans NOT counted against the post-implementation 5-cycle re-plan-ledger cap (per AGE-5 routing contract). |
| LLD-3 | 2026-05-06 | Track B finding remediation — Codex LLD audit FAIL on [AGE-6](/AGE/issues/AGE-6) comment `d3872f2c`, posted after LLD-2 commit `9542048` (HEAD-patch row). 4 findings, no high: M1 frontend dependency decision is contradictory after LLD-2 (`research.md` §R5 still says "deferred to v2" / "DO NOT install in `package.json` initially" while `plan.md` and `contracts/frontend-stack.md` say upfront install; `frontend-stack.md` §7 Constitution alignment also still claims "no premature animation library" while installing `framer-motion`); M2 FR-156 Make target surface is not canonical (`spec.md` and most of `plan.md` mandate `dashboard-build` / `dashboard-lint` / `dashboard-test`, while `contracts/frontend-stack.md` §3, `quickstart.md` §2.2, and `plan.md` Post-Design Re-evaluation Toolchain row still describe `web-install` / `web-build` / `web-test` / `web-lint`); M3 `quickstart.md` §3 acceptance-scenario coverage table mislabels AC mappings (US-1 mapped to `AC-03 grant path rule`, `AC-04 create credentials`, `AC-05 create API key`, `AC-06 paired audit`; US-2 mapped to `AC-08 list/group`; US-4 mapped to `AC-13 cascade` — all of which contradict `spec.md` §User Story acceptance-scenario numbering where US-1 covers AC-01..AC-08, US-2 covers AC-09/AC-10, US-3 covers AC-11/AC-12/AC-13, US-4 covers AC-14, US-5/US-6 are unnumbered); L1 `data-model.md` §7 Constitution alignment Principle II says "no new indexes" while §0 schema-delta table and `contracts/{client-admin,session-manager}-additions.md` correctly list +1 client-admin and +2 session-manager composite indexes. | `6e586b5` | **M1 (frontend dependency contradiction)** — `research.md` §R5 rewritten: stack table extended with the PRD §3.3 visualisation / interaction row (Framer Motion, Recharts, `@xyflow/react`, dagre, `@dnd-kit/{core,sortable,utilities}`, `react-markdown`, `remark-gfm`); rationale rewritten to state full PRD-pinned stack installs up front and Vite tree-shakes unused exports out of v1 bundle (cross-references `contracts/frontend-stack.md` §1.5 future-caller table); LLD-2 cross-reference noted. `frontend-stack.md` §7 Principle II rewritten: drops "no premature animation library" wording; explicitly notes the visualisation / interaction packages install up front per FR-020's "MUST use this exact stack" wording with no v1 import sites and Vite tree-shaking keeping bundle within FR-022 / SC-009 envelope. **M2 (FR-156 Make target surface)** — `contracts/frontend-stack.md` §3 rewritten: `.PHONY` line, four target bodies, and the umbrella-deps paragraph all renamed `web-* → dashboard-*`; non-FR-156 helper `dashboard-install` introduced and chained as prerequisite to the three FR-156 mandatory targets (`dashboard-build`, `dashboard-lint`, `dashboard-test`); `dashboard-test` body updated to `npm run test:coverage` (matches FR-155 70% gate); explicit "no `web-*` aliases" line added. `quickstart.md` §2.2 first-time-setup block renamed `make web-install` / `make web-build` / `make web-test` → `make dashboard-build` / `make dashboard-test` (install is a `dashboard-install` prerequisite — no separate operator step) plus a new `make dashboard-lint` row. `plan.md` Post-Design Re-evaluation Toolchain row rewritten to cite the FR-156 canonical names + the `dashboard-install` helper + the umbrella-deps wording. **M3 (quickstart.md AC table)** — `quickstart.md` §3 table rewritten end-to-end: US-1 row now lists `AC-01 register · AC-02 assign role · AC-03 revoke role · AC-04 grant path rule · AC-05 revoke path rule · AC-06 create API key · AC-07 revoke API key · AC-08 create credentials` with an inline note that each step asserts the paired `operator.<verb>` + service-primitive event on a shared `correlation_id` (FR-100/FR-102/FR-104); US-2 lists `AC-09 single revoke · AC-10 bulk revoke + typed confirmation + metadata.revoked_count=N`; US-3 lists `AC-11 filtered query + drawer + correlation pivot · AC-12 streaming export (CSV/JSONL) + 7-day server-side cap · AC-13 saved views (per-operator localStorage)`; US-4 lists only `AC-14 typed-confirmation modal + cascade`; US-5 / US-6 explicitly call out that their acceptance scenarios are unnumbered in `spec.md`. **L1 (data-model.md Constitution alignment)** — `data-model.md` §7 Principle II rewritten: keeps "no new persistent stores, no new tables, no new columns" but explicitly enumerates the +1 `client-admin.clients` composite index and the +2 `session-manager.sessions` composite indexes that §0 schema-delta table and the contract docs already list; reasserts that drops are no-ops on rollback because the additions are strictly additive over existing single-column indexes; cross-references `contracts/client-admin-additions.md` §1.5 and `contracts/session-manager-additions.md` §1.6. Re-routing [AGE-6](/AGE/issues/AGE-6) to [@Codex LLD Reviewer](agent://f2a38e89-7790-46e4-9a39-014d3ea7c7b8) for the next audit cycle on the same sub-issue. Track A on [AGE-5](/AGE/issues/AGE-5) is unaffected by this commit (no spec / contract / data-model surface that Track A previously cleared regresses; the four edits are scoped to artefacts already covered by LLD-2 Track-A PASS). LLD-stage re-plans NOT counted against the post-implementation 5-cycle re-plan-ledger cap. |
| LLD-4 | 2026-05-07 | Track B finding remediation — Codex LLD audit FAIL on [AGE-6](/AGE/issues/AGE-6) comment `f88201d2` (corrected verdict superseding the mangled `2429fef4`), posted after LLD-3 commits `6e586b5` + Revision-History HEAD-patch `e1a3a8d` + Revision-History literals fix `24854d3`. 1 finding, no high: M1 `plan.md` Post-Design Re-evaluation Toolchain row still allows `pnpm --dir web/dashboard build` as an alternate to `npm --prefix web/dashboard run build`, contradicting the canonical npm-only contract in `contracts/frontend-stack.md` §3 (which uses the `cd web/dashboard && npm run …` pattern with `dashboard-install` as the prerequisite). Codex confirms the other three LLD-3 findings (M1 frontend dependency contradiction, M2/M3 quickstart AC table) are closed at HEAD `24854d3e` — only the Toolchain-row consistency check remains. Re-audit at HEAD `24854d3e` and one heartbeat earlier at HEAD `6e586b5` both flag the same `pnpm` line. | `a2087c0` | **M1 (Toolchain row `pnpm` alternate)** — `plan.md` line 357 Toolchain row rewritten end-to-end: drops the `pnpm --dir web/dashboard build or` alternate phrasing AND the `npm --prefix web/dashboard run …` alternate phrasing; adopts the `cd web/dashboard && npm run …` pattern verbatim from `contracts/frontend-stack.md` §3 for all three FR-156 mandatory targets (`dashboard-build` → `cd web/dashboard && npm run build`; `dashboard-lint` → `cd web/dashboard && npm run lint && npm run typecheck`; `dashboard-test` → `cd web/dashboard && npm run test:coverage`); explicitly names the non-FR-156 helper `dashboard-install` (`cd web/dashboard && npm ci`) as the prerequisite of all three; reasserts npm-only ("no `pnpm`, no `yarn`") for the repo-level package manager surface; cross-references `contracts/frontend-stack.md` §3 with a "byte-for-byte" claim and explicit "no `web-*` aliases, no `npm --prefix`/`pnpm --dir` alternates" line. **Preventive consistency fix (same M1 pattern, not separately flagged by Codex)** — `plan.md` Documentation §quickstart description bullet for §2 Local dev: `npm --prefix web/dashboard run dev` → `cd web/dashboard && npm run dev` so the plan.md narrative matches the canonical pattern that `quickstart.md` line 94 already uses; eliminates the only other `npm --prefix` literal in the LLD artefacts. No edit to `research.md`, `quickstart.md`, `data-model.md`, `contracts/*`, `spec.md`, or `.specify/**` — all those artefacts already use the canonical `cd web/dashboard && npm …` pattern. Track A on [AGE-5](/AGE/issues/AGE-5) is **NOT regressed** by this commit: the change strengthens consistency on a wording surface that Track A previously cleared in LLD-2 (F5 frontend stack PRD-mandate audit) and never re-opened — no spec / contract / data-model surface that Track A cleared is touched. Plan-stage runtime previously HALTed by [AGE-1 comment `99e75470`](/AGE/issues/AGE-1#comment-99e75470-6469-48f3-a902-9a44093c231d) (CTO HALT — Plan-stage agents in adapter `error`); CEO restored Principal Engineer runtime ahead of this run. Re-routing [AGE-6](/AGE/issues/AGE-6) to [@Codex LLD Reviewer](agent://f2a38e89-7790-46e4-9a39-014d3ea7c7b8) for the next audit cycle on the same sub-issue. LLD-stage re-plans NOT counted against the post-implementation 5-cycle re-plan-ledger cap. |
| LLD-6 | 2026-05-07 | Track B finding remediation — Codex LLD audit FAIL on [AGE-6](/AGE/issues/AGE-6) comment `63f2f159`, posted after LLD-5 commits `e077bc1` + HEAD-patch `65c7903`. 2 findings, no high: M1 BFF audit boot order references an undefined/local file-sink config — `contracts/dashboard-api.md:286` instructs `pkg/audit.MultiAuditor(file=cfg.audit.output_path, http=cfg.auditor.*)` while the `dashboard-api` config schema (`contracts/dashboard-api.md:243-281`) only defines the `auditor` HTTP-sink block (`base_url`, `timeout`, `service`, `version`) and `plan.md` §Storage / §Constitution Check declare the BFF stateless with no new persistent stores. The `MultiAuditor` shape is structurally inapplicable to the BFF: `pkg/audit/multi.go` Cross-Entity Invariant 3 (`pkg/audit/multi.go:50-51`) refuses non-`*FileWriter` primaries, so any BFF use of `MultiAuditor` would have to introduce a file sink — directly contradicting the no-new-persistent-store invariant. Drift surface spans `plan.md` (5 sites: §Primary Dependencies, §Performance Goals SC-001, §Performance Goals BFF-p99, §Constitution Check Principle II, §Project Structure pkg/audit comment, §Phase 1 R4), `research.md` (3 sites: §R4 decision, §R4 FR-103 rationale, §Resolutions table), `contracts/dashboard-api.md` §3 boot order step 3, `contracts/operator-intent-events.md` §4.4 best-effort emission. L1 saved-view localStorage key shape is not canonical — `plan.md:690` declares `agentkeeper.dashboard.savedViews.<operatorName>` (raw operator name) while `data-model.md:296,329` declares the canonical `<operator-name-hash>` shape (SHA-256 hex of `Operator.Name` truncated to 16 chars) used by both the saved-views and prefs keys. Two competing per-operator-namespacing schemes for the same FR-087 surface. | `7476609` | **M1 (BFF audit pipeline canonicalisation)** — picked **HTTP-only via `pkg/audit.NewHTTPAuditor`** as the canonical surface (the only shape that satisfies BOTH the BFF stateless invariant AND `pkg/audit/multi.go` Cross-Entity Invariant 3) and aligned all 11 drift sites: `contracts/dashboard-api.md` §3 boot order step 3 — `MultiAuditor(file=cfg.audit.output_path, http=cfg.auditor.*)` → `audit.NewHTTPAuditor(audit.HTTPConfig{BaseURL: cfg.auditor.base_url, Timeout: cfg.auditor.timeout, Service: cfg.auditor.service})`; explicitly notes that `cmd/client-admin/main.go::newAuditor` is NOT mirrored byte-for-byte (BFF has no service-primitive events to durably persist; durability lives one HTTP hop away on the central `client-auditor`'s file sink); fail-fast on `NewHTTPAuditor` construction error so we never silently degrade to a no-op auditor. `plan.md` §Primary Dependencies — `audit.NewMultiAuditor` → `audit.NewHTTPAuditor` with explicit "no file sink because BFF is stateless" wording. `plan.md` §Performance Goals SC-001 — drops "primary file sink durability per `pkg/audit` `MultiAuditor` semantics" claim; restates as HTTP-only best-effort with the 010-kind-up-dev `MaxAttempts=4`/`Backoffs=[100ms,500ms,2s]` envelope and the existing `dashboard_operator_intent_emit_failures_total{reason}` counter for failure visibility. `plan.md` §Performance Goals BFF-p99 — rewritten to drop the primary-file-sink claim and restate that operator-intent emission is HTTP-only and best-effort (FR-104 failure-path semantics). `plan.md` §Constitution Check Principle II — `audit.NewMultiAuditor` composition → `audit.NewHTTPAuditor` constructor + explicit "BFF deliberately does NOT use `MultiAuditor` here" rationale citing the `*FileWriter` primary requirement. `plan.md` §Project Structure pkg/audit inline comment — "BFF builds a MultiAuditor at startup mirroring cmd/client-admin/main.go's newAuditor helper" → "BFF builds an HTTPAuditor directly via `audit.NewHTTPAuditor` (no file sink — BFF is stateless per §Storage)". `plan.md` §Phase 1 R4 outputs description — `pkg/audit.MultiAuditor` reference replaced with `pkg/audit.NewHTTPAuditor` + the same stateless rationale. `research.md` §R4 decision text — `audit.NewMultiAuditor(logger, file, http)` composition → `audit.NewHTTPAuditor(audit.HTTPConfig{...})` direct construction with the Cross-Entity-Invariant-3 explanation. `research.md` §R4 FR-103 rationale — replaces "BFF builds a `MultiAuditor(file, http)` at startup mirroring `cmd/client-admin/main.go`'s `newAuditor` helper" with the HTTP-only direct-construction shape + the "durability tier lives one HTTP hop away on the central client-auditor's file sink" framing. `research.md` §Resolutions table row R4 — `Reuse pkg/audit.MultiAuditor` → `Reuse pkg/audit.NewHTTPAuditor (BFF stateless — no file sink, no MultiAuditor)`. `contracts/operator-intent-events.md` §4.4 best-effort emission — rewritten to make the HTTP-only nature explicit; the failure mode is explicitly named (HTTP-sink retry-budget exhaustion) and the durability framing matches the rest of the LLD ("one HTTP hop away on the central client-auditor"). The existing `/readyz` gating is preserved because `pkg/audit.HTTPSink.Health()` already exists in `pkg/audit/http_sink.go:487` and satisfies the `Auditor` interface contract — no edit to `plan.md` Project Structure `health.go` description needed. **L1 (saved-view localStorage key shape canonicalisation)** — picked **`<operator-name-hash>` from `data-model.md` §3.1** as the canonical surface (Track-A-cleared on previous cycles; the SHA-256 hashing is the only shape with a documented derivation rule and the only one mirrored by both `savedViews.*` and `prefs.*` keys). Aligned `plan.md:690` SavedView bullet — `agentkeeper.dashboard.savedViews.<operatorName>` → `agentkeeper.dashboard.savedViews.<operator-name-hash>` with an inline cross-reference to `data-model.md` §3.1 (SHA-256 hex of `Operator.Name` truncated to first 16 hex chars) and a note that the same hash value namespaces the prefs key `agentkeeper.dashboard.prefs.<operator-name-hash>` from `data-model.md` §3.2. `data-model.md` §3.1 / §3.2 are unchanged (already canonical). `contracts/frontend-stack.md` §lib row points only to the implementation files (`saved-views.ts`, `prefs.ts`) and does not name a key shape, so no edit needed; the canonical key shape is owned by `data-model.md` and now mirrored by `plan.md`. **`spec.md` is unchanged** — picking `data-model.md`'s `<operator-name-hash>` as canonical means PO Track A LLD-2 PASS @ `9542048` (which validated FR-087 at the spec surface) is not regressed; FR-087 in `spec.md` only requires per-operator namespacing and does not constrain the hash-vs-raw choice. Track A on [AGE-5](/AGE/issues/AGE-5) is **NOT regressed** by this commit: zero edits to `spec.md`; the M1 BFF audit pipeline change is wholly internal to the LLD planning artefacts (no spec FR is added/removed/renumbered) and the audit pipeline's externally observable contract (`POST /v1/events` to `client-auditor` with the FR-100/FR-104 paired-audit semantics) is preserved byte-for-byte; the L1 saved-view key shape change aligns plan.md to the data-model.md canonical that Track A already cleared. Re-routing [AGE-6](/AGE/issues/AGE-6) to [@Codex LLD Reviewer](agent://f2a38e89-7790-46e4-9a39-014d3ea7c7b8) for the next audit cycle on the same sub-issue. LLD-stage re-plans NOT counted against the post-implementation 5-cycle re-plan-ledger cap. |
| LLD-5 | 2026-05-07 | Track B finding remediation — Codex LLD audit FAIL on [AGE-6](/AGE/issues/AGE-6) comment `58836b9e`, posted after LLD-4 commits `a2087c0` + HEAD-patch `f70c182`. 2 findings, no high: M1 frontend script names are not canonical across `spec.md:595-597`, `plan.md:358`, `contracts/frontend-stack.md:195-198 + 215-216`, and `quickstart.md:141-145` — `spec.md` FR-029 declares `watch-test` and `coverage-test`; `contracts/frontend-stack.md` §2 documents `npm run test:watch` and `npm run coverage`; `quickstart.md` §2.6 says `npm run test:watch` and `npm run coverage`; `plan.md` Toolchain row + `frontend-stack.md` §3 `dashboard-test` Make body invoke `npm run test:coverage`. Three competing coverage-script names (`coverage`, `coverage-test`, `test:coverage`) and two competing watch-script names (`watch-test`, `test:watch`). L1 US-3 system-test callouts cite non-canonical `FR-71` instead of `FR-071` in `plan.md:587-588` (`us3_audit_query_test.go`) and `research.md:687-690` (US-3 test description) — the 7-day audit-query cap traces to `FR-071` everywhere else. | `e077bc1` | **M1 (script-name canonicalisation)** — picked **spec.md `watch-test`/`coverage-test` as the canonical surface** (Track-A-cleared, untouched) and aligned the four other artefacts to it: `contracts/frontend-stack.md` §2 — `npm run test:watch` → `npm run watch-test`; `npm run coverage` → `npm run coverage-test` (vitest comment column preserved). `contracts/frontend-stack.md` §3 — `dashboard-test` Make body `cd web/dashboard && npm run test:coverage` → `cd web/dashboard && npm run coverage-test`. `quickstart.md` §2.6 — `npm run test:watch` → `npm run watch-test`; `npm run coverage` → `npm run coverage-test`. `plan.md` Toolchain row — `dashboard-test (cd web/dashboard && npm run test:coverage)` → `dashboard-test (cd web/dashboard && npm run coverage-test)`. **`spec.md` is unchanged** — picking `spec.md`'s wording as canonical means PO Track A LLD-2 PASS @ `9542048` (which validated the script-name surface in `spec.md` FR-029) is not regressed. The previous-cycle (LLD-3 / LLD-4) Revision History rows still cite the older `test:coverage` literal as a historical record of what the Toolchain row read AT THAT TIME — those rows are immutable change-log entries; the current canonical (post-LLD-5 HEAD) is `coverage-test`. **L1 (FR-71 → FR-071 traceability)** — `plan.md:588` (`us3_audit_query_test.go` description) `(FR-71/FR-123)` → `(FR-071, FR-123)`. `research.md:689` (US-3 test description) `(FR-71/FR-123)` → `(FR-071, FR-123)`. Both spec.md `FR-071`-canonical references at `spec.md:681-683` and contract references at `contracts/dashboard-api.md:227-228` and `contracts/client-auditor-additions.md:24-26` already use `FR-071` — no edit needed. The 7-day audit-query cap now traces to `FR-071` everywhere across the LLD artefacts (per-FR test-traceability table strengthened). Track A on [AGE-5](/AGE/issues/AGE-5) is **NOT regressed** by this commit: zero edits to `spec.md` (Track A's primary surface); the FR-71 → FR-071 traceability fix is a label normalisation that strengthens (does not weaken) the spec→test traceability table that Track A previously cleared. Re-routing [AGE-6](/AGE/issues/AGE-6) to [@Codex LLD Reviewer](agent://f2a38e89-7790-46e4-9a39-014d3ea7c7b8) for the next audit cycle on the same sub-issue. LLD-stage re-plans NOT counted against the post-implementation 5-cycle re-plan-ledger cap. |
| LLD-7 | 2026-05-07 | Track B finding remediation — Codex LLD audit FAIL on [AGE-6](/AGE/issues/AGE-6) comment `427f977a`, posted after LLD-6 commits `7476609` + HEAD-patch `3ff2f9b`. 1 finding, no high: L1 export-filename pattern is not verbatim between `spec.md` AC-12 acceptance scenario and the canonical FR-085 + `contracts/client-auditor-additions.md` §2.2 surface — `spec.md:715` FR-085 and `contracts/client-auditor-additions.md:124` both use `audit-YYYYMMDD-HHMMSS-{format}.{csv|jsonl}` with the contract explicitly constraining `{format}` to be byte-identical to the file extension (`csv.csv` or `jsonl.jsonl`); `spec.md:267-271` US-3 AC-12 still wrote `audit-YYYYMMDD-HHMMSS-{csv|jsonl}.{csv|jsonl}`, which permits structurally invalid mismatched combinations such as `csv.jsonl` and leaves the AC ambiguous. `spec.md:225-226` US-3 narrative is fine — it cites the byte-identical concrete instances `audit-YYYYMMDD-HHMMSS-csv.csv` / `-jsonl.jsonl` directly. `research.md:542` already uses the canonical `{format}` form. Other current-surface artefacts on the audit pipeline / saved-views FR-087 surface remain canonical from LLD-6 (`MultiAuditor` references everywhere are negative — "intentionally NOT used" — and `savedViews.<operator-name-hash>` is consistent across `plan.md:713`, `data-model.md:296,329`). | `a25eb55` | **L1 (AC-12 export-filename canonicalisation)** — picked **`audit-YYYYMMDD-HHMMSS-{format}.{csv|jsonl}` as the canonical surface** (already canonical at FR-085 in `spec.md:715` and `contracts/client-auditor-additions.md:124`; Track-A-cleared at the FR-085 surface) and tightened the only non-canonical site at `spec.md:267-271` US-3 AC-12: replaced `audit-YYYYMMDD-HHMMSS-{csv|jsonl}.{csv|jsonl}` with `audit-YYYYMMDD-HHMMSS-{format}.{csv|jsonl}` and added an inline byte-identical clarification ("the `{format}` segment is `csv` or `jsonl`, byte-identical to the file extension — i.e. only `csv.csv` or `jsonl.jsonl`, never a mismatched combination such as `csv.jsonl`") so the AC matches FR-085 + the export contract verbatim and explicitly excludes the `csv.jsonl`-style mismatched-combination loophole. **No edit to** `spec.md` FR-085 line 715 (already canonical), `contracts/client-auditor-additions.md` §2.2 line 124 (already canonical), `research.md:542` (already canonical), `data-model.md`, `quickstart.md`, or any other contract — the only drift was the AC-12 acceptance scenario surface. **Track A on [AGE-5](/AGE/issues/AGE-5)** — this commit DOES touch `spec.md` (Track A's primary surface), but the change is a strict semantic tightening of an existing acceptance criterion: AC-12 already required FR-085-conformant filenames (it cites the same FR-085 surface implicitly via the streaming-export AC), so closing the `csv.jsonl` loophole narrows the AC's accepted outputs to the subset already mandated by FR-085 + the contract — no new behaviour is asserted, no acceptance criterion is added/removed/renumbered, and no FR is renumbered or reworded. The verbatim text of FR-085 and AC-12's surrounding clauses (`Content-Type`, `Content-Disposition`, 31-day client-side reject, 7-day server-side reject) is unchanged. **Track A is therefore NOT semantically regressed by this commit, but because `spec.md` is touched the LLD review policy requires Track A re-validation on the same surface.** Re-requesting review on both sub-issues per the LLD-2 precedent: Track A on [AGE-5](/AGE/issues/AGE-5) (spec.md AC-12 semantic tightening), Track B on [AGE-6](/AGE/issues/AGE-6) (the L1 finding remediation itself). LLD-stage re-plans NOT counted against the post-implementation 5-cycle re-plan-ledger cap. |
| LLD-8 | 2026-05-07 | Track B finding remediation — Codex LLD audit FAIL on [AGE-6](/AGE/issues/AGE-6) comment `ff0a5bc3`, posted after LLD-7 commits `a25eb55` + HEAD-patched `9871065`. HEAD = `550e707`. Codex confirms the LLD-7 L1 export-filename finding is CLOSED at HEAD `9871065` (re-validated AC-12, FR-085, R10, and `contracts/client-auditor-additions.md` §2.2 all use the byte-identical `{format}.{csv|jsonl}` surface). 1 finding, no high: M1 retired BFF `MultiAuditor` / local-audit config wording reappears on two `plan.md` sites that the LLD-6 11-site sweep did not cover — `plan.md:376` (Constitution Check Principle V row) still gates `/readyz` on `MultiAuditor.Health()`, and `plan.md:421` (`cmd/dashboard-api/config.go` description) still names a separate `Audit` field on `AppConfig` alongside `Auditor`. Both contradict the canonical surface in `contracts/dashboard-api.md` §3 (only `auditor:` HTTP-sink block, explicit "no `cfg.audit` block, no file sink, no PVC", and explicit "`pkg/audit.MultiAuditor` is intentionally NOT used") and `contracts/operator-intent-events.md` §4.4 (HTTP-only best-effort emission). `plan.md:439` already uses the canonical `/readyz (gated on auditor.Health().Healthy)` wording, so the file is internally inconsistent. Ripgrep sweep confirms the only positive `MultiAuditor` references and `Audit, Auditor` literal in the LLD artefacts are at `plan.md:376` and `plan.md:421` respectively; every other `MultiAuditor` mention is explicitly negative ("intentionally NOT used" / "is NOT used because"). | `550e707` | **M1 (BFF audit pipeline wording — final 2-site canonicalisation)** — kept the LLD-6 canonical surface (HTTP-only via `pkg/audit.NewHTTPAuditor`, no `cfg.audit` block) and aligned the two remaining `plan.md` sites: `plan.md:376` Principle V row — `gated on the audit pipeline being healthy via MultiAuditor.Health()` → `gated on the HTTP auditor being healthy via auditor.Health().Healthy — the auditor is pkg/audit.NewHTTPAuditor's *HTTPSink, mirroring contracts/dashboard-api.md §3 boot order step 3; pkg/audit.MultiAuditor is **not** used here per the BFF stateless invariant`. `plan.md:421` `cmd/dashboard-api/config.go` description — `viper-bound AppConfig: Server, Log, OTel, Identity, Backends, Audit, Auditor (HTTP sink — reuses pkg/audit.HTTPConfig)` → `viper-bound AppConfig: Server, Log, OTel, Identity, Backends, Auditor (HTTP sink — reuses pkg/audit.HTTPConfig). NO cfg.audit block — the BFF is stateless (no file sink, no PVC) per contracts/dashboard-api.md §3 schema; only the auditor: HTTP-sink block is bound`. **No edit to** any contract, `data-model.md`, `research.md`, `quickstart.md`, or `spec.md` — all of those already use the canonical surface. **No edit to** `plan.md:439` `health.go` description (already canonical). **Track A on [AGE-5](/AGE/issues/AGE-5) is NOT regressed** by this commit: zero edits to `spec.md` (Track A's primary surface) and zero contract surface changes; the M1 fix is wholly internal to the LLD planning artefact and the externally observable contract (`POST /v1/events` to `client-auditor` with FR-100/FR-104 paired-audit semantics, `/readyz` gated on configured auditor health) is preserved byte-for-byte. Re-routing [AGE-6](/AGE/issues/AGE-6) to [@Codex LLD Reviewer](agent://f2a38e89-7790-46e4-9a39-014d3ea7c7b8) for the next audit cycle on the same sub-issue. LLD-stage re-plans NOT counted against the post-implementation 5-cycle re-plan-ledger cap. |

## Summary

Replace `curl`-driven operator administration with a single web dashboard that fans
three workflows — **client lifecycle management** (US-1 / US-4 / FR-030..FR-042),
**live session observability** (US-2 / FR-050..FR-059), and
**audit-trail exploration** (US-3 / FR-070..FR-089) — over the existing four-service
Agentkeeper backend, with a thin Backend-for-Frontend (BFF) sitting between the
SPA and the three service surfaces it composes.

Concretely the plan delivers four layers, partitioned to mirror the PRD §7 chunk
graph (so `/speckit-tasks` can serialise and parallelise independently):

1. **Backend additions on existing services (FR-120..FR-128, FR-140..FR-145)** —
   five additive HTTP endpoints (`client-admin` `GET /v1/clients`,
   `session-manager` `GET /v1/sessions` and `DELETE /v1/sessions/{sessionId}`,
   `client-auditor` `GET /v1/events` and `GET /v1/events/export`) plus the
   `client-auditor` retention worker (FR-140..FR-145), plus an operator-identity
   header read on every existing service mutation handler so service-primitive
   audit events attribute correctly (FR-014, FR-107). All additions are
   strictly additive — no existing endpoint contract changes.
2. **`dashboard-api` Go BFF (FR-001, FR-004, FR-007..FR-017, FR-100..FR-108,
   FR-150..FR-152)** — a new fifth service binary at `cmd/dashboard-api/` (the
   first new service binary since `secret-broker`) with internals namespaced
   under `internal/dashboard/`. It owns operator-identity extraction from
   `X-Forwarded-User` / `X-Forwarded-Email` (FR-010, FR-011) with a
   `--dev-operator=<name>` localhost mode (FR-012), correlation-id propagation
   into downstream calls (FR-101), the two-event operator-intent audit pattern
   (FR-100..FR-104), the FR-108 secret-redaction discipline on the API-key and
   credentials endpoints, and the per-endpoint OTel telemetry (FR-150, FR-151).
   Audit egress reuses the `pkg/audit` HTTP-sink pipeline shipped in
   010-kind-up-dev (no second copy of the HTTP/retry surface).
3. **Frontend SPA (FR-002, FR-003, FR-013, FR-020..FR-029)** — a new
   self-contained React 19 + TypeScript ~5.9 + Vite 7 + Mantine v8 + Tailwind
   CSS v4 project at `web/dashboard/`, served by an `nginx:alpine` container
   that reverse-proxies `/api/*` to the BFF (FR-003) and forwards
   `X-Forwarded-*` headers from the upstream proxy (FR-013). The three tabs
   (Users / Sessions / Audit), the typed-confirmation modal pattern, the
   one-time secret-display modal, and the URL-synced filter state on
   Sessions+Audit (FR-026, FR-072) all land here. SWR + Zod is the
   fetcher+validator boundary on every BFF response (FR-027, FR-028).
4. **Kustomize overlay + system tests + Make targets (FR-005, FR-006, FR-153,
   FR-154, FR-155, FR-156)** — `deploy/kustomize/dashboard/base/` (Deployment,
   Service, ConfigMap, NetworkPolicy, Ingress) for both the static-asset
   container and the BFF, with NetworkPolicy that restricts BFF egress to the
   three backend services and BFF ingress to the static-asset pod (FR-006). A
   stored Testcontainers system test exercises the US-1 onboarding flow
   end-to-end with paired-audit assertion (FR-153). A Vitest test surface
   covers the SPA-side invariants (FR-154). Three new Make targets (`dashboard-build`,
   `dashboard-lint`, `dashboard-test`) wrap the frontend toolchain (FR-156).

The PRD's authorisation scope (FR-017) is taken at face value: the dashboard
implements **no** in-product RBAC/ABAC; the trusted-network posture and the
upstream reverse proxy are the sole authorization boundary; the two-event audit
pattern is the compensating accountability layer. The single exception is
Constitution Principle V: every operator mutation MUST emit a paired
operator-intent + service-primitive audit event regardless of downstream
outcome (FR-104, FR-200), and raw secret materials MUST NOT leak through any
log, metric, span, audit-event metadata, or notification (FR-108). Both
constraints land in the `internal/dashboard/operatorintent/` package design
(see §Project Structure and `contracts/operator-intent-events.md`).

A single replica per container is acceptable in v1 (FR-009); HA is an explicit
v2 concern. Saved views are per-browser `localStorage` only (FR-087, FR-089).
The `client-auditor` query engine is a file-scan implementation in v1 with a
clean seam for a future search backend (FR-127); FR-128 formally overturns
`specs/001-client-auditor/spec.md` §201 in this same change.

Test strategy honours Constitution Principle I and spec SC-009: each of
US-1..US-6 ships with at least one stored Testcontainers-resident system test
(`tests/system/operator_dashboard/{us1_onboarding,us2_session_revoke,us3_audit_query,us4_delete_client,us5_identity_propagation,us6_retention}_test.go`,
all default `//go:build system` so they run inside `make test-system`).
Validation gates `make fmt`, `make lint`, `make test-unit`, `make test-system`,
`make vulncheck`, AND `make kustomize-check` MUST all continue to exit 0
post-merge (FR-203 / SC-009).

## Technical Context

**Language/Version**: Go 1.26+ for the BFF + the three additive endpoint sets
(per `go.mod`; latest stable per Constitution §Technical Standards). Go version
unchanged. Frontend stack pinned by FR-020..FR-022: React 19, TypeScript ~5.9,
Vite 7, Mantine v8 (`@mantine/core`, `@mantine/dates`, `@mantine/hooks`,
`@mantine/notifications`, `@mantine/modals`), Tailwind CSS v4 via
`@tailwindcss/vite`, Tabler Icons (`@tabler/icons-react`), SWR, Zod v4, Day.js,
Vitest 4 + jsdom + `@testing-library/react` + `@testing-library/jest-dom` +
`@testing-library/user-event`, ESLint 9 + `typescript-eslint` +
`eslint-plugin-react-hooks` + `eslint-plugin-react-refresh`, Prettier 3,
React Router 7 (FR-025 default; TanStack Router is the documented acceptable
alternative but not selected here for v1).

**Primary Dependencies**: no new Go dependencies — BFF reuses
`go-chi/chi/v5` (HTTP routing), `viper` (config), `cobra` (CLI),
`zap` (structured logging), `go.opentelemetry.io/otel` (metrics + traces),
`google/uuid` (correlation IDs), `pkg/audit` (operator-intent emission via
`audit.NewHTTPAuditor` from 010-kind-up-dev — HTTP-only, no file sink,
because the BFF is stateless per §Storage; `pkg/audit.MultiAuditor` is NOT
used here since its constructor requires a `*FileWriter` primary that the
BFF cannot satisfy without violating the no-new-persistent-store invariant),
`testify` (assertions),
`Testcontainers-go` (system tests). The BFF talks to the three backend
services via `net/http` + `otelhttp.NewTransport` only; no new HTTP client
library is introduced. Frontend dependencies are pinned by FR-020..FR-022 and
land in `web/dashboard/package.json`; the dependency set is consciously
minimised (no Redux, no React Query, no UI-form library beyond Mantine's
built-ins, no bundler other than Vite's defaults).

**Storage**: no new persistent stores. The BFF is **stateless** (FR-001 /
§Assumptions "No new persistent store"); operator preferences (saved views,
polling cadence) live in per-browser `localStorage` keyed by the operator
name from `X-Forwarded-User`. Existing Postgres **table schemas** on
`client-admin` and `session-manager` are unchanged (0 new columns, 0 new
tables). The only additive DDL change is three composite indexes
backing the FR-120 / FR-121 cursor stability — `idx_clients_created_at_id`
on `client-admin.clients`, `idx_sessions_client_created_id` and
`idx_sessions_created_id` on `session-manager.sessions` — all delivered via
the existing `golang-migrate` toolchain (see `data-model.md` §0 and the
matching migration files in §Project Structure below). The
`client-auditor` query engine reads the existing append-only JSONL files
in `/var/lib/agentkeeper/audit/` (file-scan in v1 per FR-127). The
retention worker (FR-140..FR-145) deletes whole partition files via
`os.Remove` only — no schema migration, no index, no sidecar database.

**Testing**:

- **Stored Testcontainers system tests** at `tests/system/operator_dashboard/`
  (`//go:build system`, default `make test-system` gate). One test per user
  story (US-1..US-6 → six tests) brings up `postgres:18-alpine` + the four
  backend services + the BFF binary + a stub static-asset container (or a
  direct BFF call) and walks the story end-to-end. The US-1 onboarding test
  is the FR-153 smoke + the US-1 / SC-004 / SC-005 assertion vehicle (paired
  operator + service audit events with matching correlation ID, AND the
  raw API-key string MUST NOT appear in BFF logs, OTel span attributes, or
  audit-event metadata).
- **Stored Vitest unit + component tests** at `web/dashboard/src/**/*.test.{ts,tsx}`
  covering SWR-Zod fetcher validation, URL-filter-state sync on the Audit
  tab, session-grouping collapse/expand, saved-view localStorage round-trip,
  and the Delete-Client typed-confirmation modal (FR-154). Vitest is invoked
  via `make dashboard-test`.
- **Stored Go unit tests** at `internal/dashboard/**/*_test.go` covering BFF
  fan-out aggregation, operator-identity header extraction, operator-intent
  emission (including the failure-path emission required by FR-104),
  correlation-id propagation, and the CSV/JSONL encoder (FR-152). These run
  inside the existing `make test-unit` gate.
- **Unit tests for backend additions** at
  `internal/admin/{service,transport/http,postgres}/*_test.go`,
  `internal/session/{service,transport/http}/*_test.go`,
  `internal/auditor/{query,retention,transport/http}/*_test.go` — covering
  cursor-pagination encoding, filter parsing, the 7-day window cap, the
  `after_id` cursor semantics (FR-124), CSV column header contract (FR-126),
  and retention age + size + failure cases (FR-141..FR-145).

**Target Platform**: Linux containers on Kubernetes for the runtime services
(unchanged). The static-asset container is `nginx:alpine` on
`linux/amd64,linux/arm64`. The frontend toolchain runs on macOS / Linux / WSL2
hosts with Node.js 22+ (LTS) — Vite 7 / Vitest 4 baseline; Node 20 is the
documented minimum but Node 22 LTS is the default per `web/dashboard/.nvmrc`.

**Project Type**: Multi-service Go repository (existing) plus a new
`web/dashboard/` frontend project plus a new BFF service binary. **One** new
service binary (FR-001) — `dashboard-api`, the 5th binary after
`client-auditor`, `client-admin`, `session-manager`, `secret-broker`.

**Performance Goals**:

- **SC-001 (onboarding speed)**: full Users-tab onboarding journey
  (register → assign role → grant path rule → create credentials → create
  API key) completes in **< 60 s** wall-clock. This is the BFF fan-out
  budget — five backend round-trips total, p95 each ≤ 250 ms. Operator-intent
  audit emission is HTTP-only via `pkg/audit.NewHTTPAuditor` (no file sink
  on the stateless BFF — see §Storage), best-effort per the FR-104
  failure-path semantics, and SHOULD complete within the 5 s
  `auditor.timeout` per emission attempt with a worst-case impact bounded
  by the existing 010-kind-up-dev `pkg/audit` HTTP-sink contract
  (`MaxAttempts=4`, `Backoffs=[100ms,500ms,2s]` ±20% jitter) — emission
  failures increment `dashboard_operator_intent_emit_failures_total{reason}`
  and do NOT fail the operator's request.
- **SC-002 (session-revocation MTTR)**: per-session revoke ≤ **10 s**
  perceived (UI click → notification); per-client revoke-all ≤ **20 s**
  including typed confirmation. Backend budget: per-session revoke is one
  `DELETE /v1/sessions/{id}` round-trip ≤ 200 ms p95; revoke-all is one
  `DELETE /v1/sessions/by-client/{id}` ≤ 500 ms p95 over an active set of
  ≤ 100 sessions.
- **SC-003 (audit query responsiveness)**: at the persona-A volume cap
  (≤ 200 000 events/day, ≤ 1.4 M events per 7-day query), 95% of filtered
  audit queries return in **< 1 s** of perceived UI time. The
  file-scan engine in v1 (FR-127) is dimensioned for this: linear scan
  through ≤ 7 partition files at ~200 MB each, ~200 000 events per partition,
  with early-exit on the cursor + page_size cap. The "elapsed time"
  indicator on the results table (FR-074) is the user-visible safety valve
  for slower queries.
- **BFF p99 emission latency on operator-intent events**: bounded by the
  010-kind-up-dev `pkg/audit` HTTP-sink contract (`MaxAttempts=4`,
  `Backoffs=[100ms,500ms,2s]` ±20% jitter, per-attempt `Timeout=5s`). The
  BFF uses `pkg/audit.NewHTTPAuditor` directly (no file sink — BFF is
  stateless per §Storage) so emission is HTTP-only and best-effort: the
  central `client-auditor` provides the durability tier one HTTP hop away,
  and BFF-side HTTP-sink failure increments
  `dashboard_operator_intent_emit_failures_total{reason}` without failing
  the operator's request (FR-104 failure-path semantics). The
  `MultiAuditor(file, http)` shape used by `cmd/client-admin/main.go` is
  NOT applicable here because its constructor requires a `*FileWriter`
  primary (`pkg/audit/multi.go` Cross-Entity Invariant 3).
- **Sessions-tab live polling**: 5 s / 15 s (default) / 30 s / 60 s / manual
  per FR-053. Audit live tail polls every 2 s via the `after_id` cursor (FR-079)
  and auto-disables after 10 minutes (FR-082) so an idle tab cannot leak
  poll traffic indefinitely.
- **Audit export streaming**: the export endpoint streams chunks straight
  from the file-scan iterator to the HTTP response writer (FR-084). The
  browser MUST receive the bytes without the SPA buffering them in memory
  (FR-084 / AC-12). Server-side memory budget per export request: O(page) ≤
  ~1 MB regardless of result-set size.

**Constraints**:

- **Layer separation (FR-202, Constitution Principle III)**:
  - The BFF (`internal/dashboard/`) MUST NOT access any backend database
    directly (FR-004). All backend reads/writes go through the existing
    HTTP surfaces of `client-admin`, `session-manager`, `client-auditor`.
  - HTTP transport, service composition, downstream-service clients,
    operator-identity extraction, operator-intent emission, and
    auditor-export streaming each live in **separate packages** under
    `internal/dashboard/{transport,service,downstream,identity,operatorintent}/`
    so the seams stay narrow. No business logic is embedded in transport
    handlers; no transport concerns leak into the operator-intent emitter.
  - Frontend `src/` is partitioned to match: `src/api/` (SWR fetchers + Zod
    schemas + types), `src/features/{users,sessions,audit}/` (per-tab UI),
    `src/components/` (shared Mantine wrappers), `src/lib/` (URL state sync,
    localStorage saved-view persistence, secret-redaction guard).
- **No silent failure (FR-200, Constitution Principle V)**:
  - The BFF MUST emit the operator-intent audit event for every mutation
    regardless of downstream outcome, with `result.status` reflecting the
    actual outcome (FR-104). The downstream error MUST surface to the SPA
    as an error notification — NEVER silently swallowed (Edge Case "Backend
    partial failure during a fan-out").
  - The 7-day window cap on audit queries is enforced **both** client-side
    (FR-071) and server-side (FR-123) — the spec explicitly forbids silent
    coercion (Edge Case "Filter state vs. server cap"). Server returns 400
    with a stable error body; SPA surfaces a Mantine error notification.
  - Live tail auto-disables after 10 minutes (FR-082) — never silent
    continuous poll (Edge Case "Live tail orphan").
  - Schema validation failures at the SWR fetcher boundary (FR-028) MUST
    surface as Mantine notifications and log the raw payload — never
    silently retry or fall back to untyped data.
- **Secret-redaction discipline (FR-108, SC-005)**:
  - The BFF's request-logging middleware MUST redact request and response
    bodies on the API-key and credentials creation endpoints (a
    middleware-level allowlist of redacted endpoints, not a body-content
    inspector — defence-in-depth).
  - OTel instrumentation MUST NOT attach `http.request.body` or
    `http.response.body` span attributes anywhere in the BFF (no opt-in
    body-capture middleware is introduced; the constraint is enforced by a
    `golangci-lint` `forbidigo` rule documented in
    `contracts/operator-intent-events.md` §6).
  - The operator-intent emitter for `operator.apikey.create` and
    `operator.credential.create` MUST record only the resource identifier
    (UUID + prefix for keys, UUID for credentials) — never the raw secret.
    The corresponding `session-manager` primitive event MUST follow the
    same redaction discipline (FR-108(d)).
  - The frontend Mantine notifications MUST surface only metadata (e.g.
    "API key created — `agk_a3...`") — never the raw key body.
  - Browser back / refresh / re-open of a client detail page MUST NOT
    re-display a previously created API key (FR-108 + Edge Case "One-time
    secret leak via browser back/refresh"). The raw secret MUST be dropped
    from React state and any in-memory cache when the secret-display modal
    closes.
- **Existing `make kustomize-check` stays green (FR-203 / SC-009)** — the
  dashboard overlay is **additive** under `deploy/kustomize/dashboard/base/`;
  the existing OpenBao overlay golden file is not touched. The new
  `dashboard/base/` files do not need a golden file for v1 (single-overlay
  base; no overlay layer). If a `deploy/kustomize/dashboard/overlays/`
  subtree is later introduced for production deployment, a golden +
  `kustomize-check` invocation will be added in that follow-up — out of
  scope for v1.
- **No production-path regressions** — every existing `client-admin`,
  `session-manager`, `client-auditor` route is preserved unchanged. The new
  endpoints (`GET /v1/clients`, `GET /v1/sessions`, `DELETE /v1/sessions/{id}`,
  `GET /v1/events`, `GET /v1/events/export`) are strictly additive. The new
  operator-identity headers (FR-014) are read **only when present** —
  legacy callers (e.g. direct CLI consumers of `client-admin`) keep
  `actor.type=system` per FR-107.
- **No new external Go dependencies** — strictly enforced (§Assumptions
  "No new external Go dependencies for the BFF"). If a future task argues
  for one, it must be justified individually in a later plan revision and
  pass through the LLD review board.

**Scale/Scope**:

- **Backend additions (Layer 1)**:
  - `client-admin`: 1 new endpoint (`GET /v1/clients`), ~150 LOC of
    handler + service + repository + tests across
    `internal/admin/transport/http/`, `internal/admin/service/`,
    `internal/admin/postgres/`. Cursor pagination + `status` filter +
    `name` substring search.
  - `session-manager`: 2 new endpoints (`GET /v1/sessions`,
    `DELETE /v1/sessions/{sessionId}`), ~250 LOC across the same package
    structure. Per-session revoke emits `actor.type=operator` audit when
    `X-Agentkeeper-Operator-Name` is present. Operator-identity-header
    read on every existing mutation handler so service-primitive events
    attribute correctly (FR-107) — ~50 LOC change.
  - `client-auditor`: 2 new endpoints (`GET /v1/events`,
    `GET /v1/events/export`) + the file-scan query engine + the retention
    worker, ~600 LOC across new `internal/auditor/query/` and
    `internal/auditor/retention/` packages. Plus the cross-reference
    note in `specs/001-client-auditor/spec.md` (FR-128).
- **BFF (Layer 2)**:
  - 1 new service binary (`cmd/dashboard-api/`), ~250 LOC of `main.go` +
    `config.go` + `otel.go` + tests, mirroring the
    `cmd/{client-admin,session-manager,client-auditor}` pattern.
  - 5 new internal packages under `internal/dashboard/`, ~1500 LOC total:
    - `transport/http/` (chi router, middleware, ~600 LOC)
    - `service/` (per-feature service composition, ~300 LOC)
    - `downstream/` (HTTP clients to client-admin / session-manager /
      client-auditor, ~300 LOC)
    - `identity/` (operator-identity middleware + propagation, ~150 LOC)
    - `operatorintent/` (two-event emitter + redaction guard, ~150 LOC)
- **Frontend (Layer 3)**:
  - 1 new `web/dashboard/` project, ~3500 LOC of TypeScript across:
    - `src/api/` (SWR fetchers + Zod schemas + types, ~600 LOC)
    - `src/features/users/` (Users tab list + detail + 5 sub-sections + 3
      modals, ~1000 LOC)
    - `src/features/sessions/` (Sessions tab grouped table + drawer +
      polling cadence picker + filters, ~600 LOC)
    - `src/features/audit/` (Audit tab filter form + results table +
      drawer + live tail + saved views + export buttons, ~900 LOC)
    - `src/components/` (shared Mantine wrappers, AppShell, modals
      framework, ~250 LOC)
    - `src/lib/` (URL state sync, localStorage adapters, secret guard,
      ~150 LOC)
  - 1 new `Dockerfile` + `nginx.conf` + `docker-entrypoint.sh` (~80 LOC).
- **Kustomize + tests + Make (Layer 4)**:
  - 1 new `deploy/kustomize/dashboard/base/` (Deployment for static-asset
    pod, Deployment for BFF pod, Service for each, ConfigMap, NetworkPolicy
    × 2, Ingress, kustomization.yaml). ~250 LOC of YAML.
  - 6 new system tests under `tests/system/operator_dashboard/`, ~1500
    LOC of Go test code.
  - 3 new Make targets (`dashboard-build`, `dashboard-lint`, `dashboard-test`)
    in `Makefile`. Existing Go targets pick up the new BFF without changes
    via the existing `./cmd/...`, `./internal/...`, `./pkg/...` globs.
- **Documentation**: ~6 new contract documents under
  `specs/011-operator-dashboard/contracts/` + `quickstart.md` +
  `data-model.md` + `research.md` (~3000 LOC total in this `specs/`
  directory). The cross-reference note in
  `specs/001-client-auditor/spec.md` is ~10 lines (FR-128).

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-checked after Phase 1 design.*

| Principle | Status | Rationale |
|-----------|--------|-----------|
| **I. Test-First Delivery** | PASS | Each of US-1..US-6 has at least one stored Testcontainers-resident system test under `tests/system/operator_dashboard/{us1,us2,us3,us4,us5,us6}_*_test.go` (`//go:build system`, default `make test-system` gate). Every new Go file is preceded by a failing unit test (BFF identity middleware, operator-intent emitter, downstream HTTP clients, CSV/JSONL encoder, retention worker). Every new SPA component is preceded by a failing Vitest test (SWR-Zod fetcher boundary, URL filter sync, session grouping, saved-view persistence, typed-confirmation modal). The TDD ordering is captured in the `/speckit-tasks` graph generated post-LLD board approval. The US-1 system test is the SC-004 (correlation completeness) and SC-005 (secret-material redaction) assertion vehicle (FR-153 → assertion that paired `operator.<verb>` + service-primitive events share a correlation_id AND that the raw API-key string never appears in any captured log line, span attribute, or audit-event metadata). |
| **II. Simple, Production-Grade Design** | PASS | The BFF is **stateless** (no new persistent store, no second cache, no second message bus); it composes existing service surfaces over HTTP. The two-event audit pattern reuses the existing `pkg/audit.Auditor` interface and the `audit.NewHTTPAuditor` constructor shipped in 010-kind-up-dev — no new audit pipeline. The BFF deliberately does NOT use `pkg/audit.MultiAuditor` here because its constructor requires a `*FileWriter` primary (Cross-Entity Invariant 3 in `pkg/audit/multi.go`); a file sink would contradict the no-new-persistent-store invariant. The central `client-auditor` provides the durability tier one HTTP hop away, and BFF-side emission failures are best-effort per FR-104. The audit query engine in v1 is a simple file-scan (FR-127); the seam to a future search backend is the existing `internal/auditor/query.Engine` interface, kept narrow. Five simpler alternatives were considered and **rejected**: (a) **inline the BFF inside the static-asset container** — rejected because it would conflate Go runtime + static asset serving and break Constitution Principle III layer boundaries; (b) **drop the BFF and call backends directly from the SPA** — rejected because (i) the SPA cannot mint operator-intent audit events securely (the BFF is the trusted layer that owns redaction discipline FR-108) and (ii) it would require the SPA to compose three CORS-distinct origins; (c) **introduce a SQLite FTS5 index for audit queries** — rejected for v1 because file-scan satisfies SC-003 at the persona-A volume cap; the seam at FR-127 keeps the door open; (d) **add a Redis cache for the BFF** — rejected because the BFF is stateless and the backend caches (e.g. `client-admin`'s authorization cache) already absorb the read fan-out shape; (e) **add a server-side saved-view store** — rejected for v1 (FR-089); per-browser localStorage absorbs the use case, server-sync is a v2 concern. None of these would change the test signal; they would only add infrastructure. The `dashboard-api` directory mirrors the existing four-binary pattern exactly (`cmd/<service>/{main.go,config.go,otel.go}`) so the binary lifecycle is uniform. |
| **III. Explicit Layer Boundaries** | PASS | The BFF is sited at the transport seam between SPA and backend services — it is the layer that owns operator-identity extraction (transport concern), correlation-id propagation (transport concern), and operator-intent audit emission (a domain concern that wraps the transport-layer outcome). Each `internal/dashboard/{transport,service,downstream,identity,operatorintent}/` package has a single layer responsibility (transport / application / outbound infrastructure / cross-cutting transport / cross-cutting domain) and depends only inward (`transport → service → downstream + operatorintent`; `identity` is consumed by `transport` only; `operatorintent` is consumed by `service` only). The `client-auditor` query and retention surfaces live in `internal/auditor/{query,retention}/` — separate packages from `internal/auditor/{transport,domain,storage}/` so the new behaviours don't leak into the existing storage path. The frontend mirrors this with `src/api/` (transport boundary, the only place SWR + Zod + the BFF base URL appear) vs `src/features/<tab>/` (presentation) vs `src/lib/` (cross-cutting persistence + URL sync + secret guard). The Tailwind-vs-Mantine split is itself a layer-boundary discipline (FR-024): Mantine owns components; Tailwind owns layout; using Tailwind to restyle Mantine internals is forbidden by the FR-024 convention document. |
| **IV. Interface-Driven Composition** | PASS | The new seams are deliberately narrow: (a) `internal/dashboard/downstream.{ClientAdminClient, SessionManagerClient, ClientAuditorClient}` interfaces — one per backend, allowing the service layer to be unit-tested with stubs; (b) `internal/dashboard/identity.OperatorExtractor` interface — single method `Extract(ctx, *http.Request) (Operator, error)`, allowing dev-operator and header-extracted modes to be substituted; (c) `internal/dashboard/operatorintent.Emitter` interface — single method `Emit(ctx, intent OperatorIntent)`, allowing the failure-path emission (FR-104) to be unit-tested against a fake auditor without spinning up the HTTP sink; (d) `internal/auditor/query.Engine` interface — `Query(ctx, Filter) (iter.Seq[Event], error)` and `Export(ctx, Filter, Format, io.Writer) error`, with the v1 `FileScanEngine` as the only implementation; the seam is the FR-127 future-proofing point; (e) `internal/auditor/retention.Worker` interface — `RunOnce(ctx) (Report, error)` and a separate scheduling loop. **No** speculative interfaces are introduced (no `BFFAggregator`, no `BackendFanOut`, no `OperatorPolicyEngine`); each interface backs at least two concrete usages (one production + one test fake). The frontend follows the same pattern at the SWR fetcher boundary — every BFF endpoint has one Zod schema + one fetcher hook; no GraphQL layer, no client-side ORM, no normalised cache (SWR's per-key cache is sufficient). |
| **V. Security, Errors, and Observability** | PASS | **Security**: (1) AuthN at FR-010..FR-013 (header-trust + dev-operator opt-in + `X-Forwarded-*` preservation by nginx + propagation to backends via `X-Agentkeeper-Operator-{Name,Email}`). (2) AuthZ scope explicitly bounded to FR-017 (no in-product RBAC; trusted-network + upstream-proxy posture; two-event audit pattern as compensating control). (3) Secret-redaction discipline (FR-108) lands as four concrete artefacts: BFF middleware allowlist for redacted endpoints (covers (a)+(b)); operator-intent emitter that ignores secret fields (covers (c)); session-manager primitive emitter follows the same redaction (covers (d)); SPA notifications surface only metadata (covers (e)); the SC-005 system-test assertion is the regression catch. (4) NetworkPolicy restricts BFF egress to the three backend Service names (FR-006) and BFF ingress to the static-asset pod label only. **Errors**: every BFF endpoint MUST emit the operator-intent event with `result.status=error` on downstream failure (FR-104) and surface the failure to the SPA — no silent fall-through (FR-200). The 7-day window cap is enforced server-side at FR-123 (400 + stable error body) and client-side at FR-071 (Mantine notification) — both layers fail loudly. The retention worker logs at ERROR on cleanup failure and continues (FR-145) — no silent crash, no silent retry. **Observability**: per-endpoint request rate + latency, per-backend downstream call rate + latency, operator-action audit emission count + error rate (FR-150). Full fan-out trace from incoming SPA request → BFF handler → 1..N backend calls → audit emission (FR-151). Health endpoints `/healthz` (liveness) + `/readyz` (readiness, gated on the HTTP auditor being healthy via `auditor.Health().Healthy` — the auditor is `pkg/audit.NewHTTPAuditor`'s `*HTTPSink`, mirroring `contracts/dashboard-api.md` §3 boot order step 3; `pkg/audit.MultiAuditor` is **not** used here per the BFF stateless invariant) per FR-007. Structured Zap logs use the keys `dashboard.request`, `dashboard.fanout.call`, `dashboard.audit.emit`, `dashboard.audit.failed`, `dashboard.identity.reject`. |
| **Toolchain (Technical Standards)** | PASS | Go: existing toolchain unchanged (`cobra`, `viper`, `zap`, OpenTelemetry, `testify`, Testcontainers-go, `golangci-lint`, `gofmt`, `goimports`, `govulncheck`). Frontend: pinned by FR-020..FR-022 (Vite 7 / TypeScript 5.9 / ESLint 9 / Prettier 3 / Vitest 4). Required Make targets unchanged (`build`, `test`, `test-unit`, `test-system`, `lint`, `fmt`, `vulncheck`, `all`, `kustomize-check`, `kustomize-regenerate`, `kind-*`, `test-kind`). Three additive FR-156 mandatory targets — `dashboard-build` (`cd web/dashboard && npm run build`), `dashboard-lint` (`cd web/dashboard && npm run lint && npm run typecheck`), `dashboard-test` (`cd web/dashboard && npm run coverage-test`) — plus one non-FR-156 helper `dashboard-install` (`cd web/dashboard && npm ci`) chained as the prerequisite of all three so the install step is named once. The frontend toolchain is invoked exclusively by `npm` to avoid pulling in a new repo-level package manager (no `pnpm`, no `yarn`); contributors with Node.js 22 LTS need only `npm` plus `make`. Matches `contracts/frontend-stack.md` §3 byte-for-byte (no `web-*` aliases, no `npm --prefix`/`pnpm --dir` alternates). |

**Complexity Tracking**: zero unjustified deviations. The single design seam
that warrants explicit justification — adding a fifth Go service binary
(`dashboard-api`) — is required by FR-001 / FR-004 (the BFF must NOT access
backend databases directly) and by Constitution Principle III (the operator-
intent audit emitter cannot live in the SPA because the SPA cannot be trusted
with secret redaction or correlation-id minting). The simpler alternative —
embedding the BFF inside an existing service binary (e.g. `client-admin`) —
was rejected because it would entangle three lifecycles (the BFF, the
underlying admin service, and the static-asset container) and break the
"each binary owns one bounded context" pattern that the four existing
binaries follow.

## Project Structure

### Documentation (this feature)

```text
specs/011-operator-dashboard/
├── plan.md              # This file (/speckit-plan output)
├── research.md          # Phase 0 output — operator identity, audit pipeline, frontend stack, query engine, retention, kustomize layout, system-test strategy
├── data-model.md        # Phase 1 output — Operator, Client list response, Session row, Audit Event, Operator-Intent Event, Saved View, Filter
├── quickstart.md        # Phase 1 output — operator + contributor run sheet (deploy on Kind, smoke-test the three tabs, hit the export endpoint)
├── contracts/
│   ├── dashboard-api.md            # Phase 1 output — BFF HTTP surface (every /api/* endpoint, request + response schema, error model, redacted-endpoint list)
│   ├── client-admin-additions.md   # Phase 1 output — GET /v1/clients (FR-120) + operator-identity header read on existing mutations (FR-107)
│   ├── session-manager-additions.md  # Phase 1 output — GET /v1/sessions (FR-121), DELETE /v1/sessions/{id} (FR-122), operator-identity header read on existing mutations (FR-107)
│   ├── client-auditor-additions.md # Phase 1 output — GET /v1/events (FR-123, FR-124), GET /v1/events/export (FR-125, FR-126), file-scan engine seam (FR-127)
│   ├── audit-retention.md          # Phase 1 output — retention worker contract (FR-140..FR-145): age + size limits, scheduling loop, per-deletion log, OTel counter, failure containment
│   ├── operator-identity.md        # Phase 1 output — header model (FR-010, FR-014), dev-operator (FR-012), 401 contract (FR-011), nginx propagation (FR-013), backend extraction (FR-107)
│   ├── operator-intent-events.md   # Phase 1 output — two-event audit pattern (FR-100..FR-108): action verb namespace, correlation-id propagation, FR-108 redaction discipline
│   └── frontend-stack.md           # Phase 1 output — pinned dependency table (FR-020..FR-029), Mantine vs Tailwind boundary (FR-024), SWR + Zod fetcher pattern (FR-027, FR-028), URL filter sync (FR-026, FR-072), build/test/lint scripts (FR-029, FR-156)
├── checklists/
│   └── requirements.md             # Created at /speckit-specify time (PO phase)
└── tasks.md             # Phase 2 output (NOT created by /speckit-plan — generated by /speckit-tasks after board LLD approval)
```

### Source Code (repository root — edit + new surfaces)

```text
# --- New BFF service binary (FR-001) ---
cmd/dashboard-api/                                       # NEW dir
├── main.go                                              # NEW — CLI entrypoint with --config, --dev-operator flags; mirrors cmd/client-admin/main.go
├── config.go                                            # NEW — viper-bound AppConfig: Server, Log, OTel, Identity, Backends, Auditor (HTTP sink — reuses pkg/audit.HTTPConfig). NO `cfg.audit` block — the BFF is stateless (no file sink, no PVC) per `contracts/dashboard-api.md` §3 schema; only the `auditor:` HTTP-sink block is bound.
├── config_test.go                                       # NEW — TestLoadConfig_Defaults, _EnvOverride, _MissingFile, _DevOperatorFlag
├── main_test.go                                         # NEW — TestRunServer_StartsAndShutsDown (mirrors cmd/client-admin/main_test.go)
└── otel.go                                              # NEW — setupOTel(ctx, cfg) → providers; mirrors cmd/client-admin/otel.go

# --- BFF internals (FR-001 / FR-004 / FR-007 / FR-010..FR-017 / FR-100..FR-108 / FR-150..FR-152) ---
internal/dashboard/                                      # NEW dir
├── transport/
│   └── http/
│       ├── routes.go                                    # NEW — chi router; /api/* surface; mirrors internal/admin/transport/http/routes.go
│       ├── middleware.go                                # NEW — RequestID, RequestLogging (with FR-108 redacted-endpoint allowlist), PanicRecovery, OperatorIdentity, OTel-instrumented HTTP
│       ├── middleware_test.go                           # NEW — request-id round-trip, redacted-endpoint body discard, panic recovery, identity 401 path, dev-operator path
│       ├── handlers_users.go                            # NEW — Users-tab handlers (list/get/create/delete clients, roles, path rules, api keys, credentials)
│       ├── handlers_users_test.go                       # NEW — table-driven handler tests with downstream stubs (testify) + operator-intent emitter assertions
│       ├── handlers_sessions.go                         # NEW — Sessions-tab handlers (list, drawer, single revoke, revoke-all)
│       ├── handlers_sessions_test.go                    # NEW
│       ├── handlers_audit.go                            # NEW — Audit-tab handlers (query, event drawer, export streaming, live tail)
│       ├── handlers_audit_test.go                       # NEW
│       ├── health.go                                    # NEW — /healthz (always 200), /readyz (gated on auditor.Health().Healthy)
│       ├── health_test.go                               # NEW
│       └── response.go                                  # NEW — write JSON, write error, redact-aware response logging hook
├── service/
│   ├── users.go                                         # NEW — UsersService composes ClientAdminClient + SessionManagerClient + OperatorIntentEmitter
│   ├── users_test.go                                    # NEW — paired-emit-on-error, paired-emit-on-success, redacted-secret-on-emit
│   ├── sessions.go                                      # NEW — SessionsService composes SessionManagerClient + OperatorIntentEmitter
│   ├── sessions_test.go                                 # NEW
│   ├── audit.go                                         # NEW — AuditService composes ClientAuditorClient (query + export passthrough); no operator-intent emit on read (FR-105, FR-106)
│   └── audit_test.go                                    # NEW
├── downstream/
│   ├── client_admin.go                                  # NEW — ClientAdminClient interface + httpClientAdminClient impl over net/http + otelhttp.Transport
│   ├── client_admin_test.go                             # NEW — uses httptest.Server fixtures
│   ├── session_manager.go                               # NEW — SessionManagerClient interface + impl
│   ├── session_manager_test.go                          # NEW
│   ├── client_auditor.go                                # NEW — ClientAuditorClient interface + impl (query + export streaming via http.Response.Body io.Reader pass-through)
│   ├── client_auditor_test.go                           # NEW
│   └── headers.go                                       # NEW — propagation helper: X-Agentkeeper-Operator-Name, X-Agentkeeper-Operator-Email, X-Agentkeeper-Correlation-Id
├── identity/
│   ├── extractor.go                                     # NEW — OperatorExtractor interface + headerExtractor impl + devOperatorExtractor impl
│   ├── extractor_test.go                                # NEW — header parsing, missing-header 401, dev-operator opt-in, header collision (Edge Case)
│   ├── middleware.go                                    # NEW — chi middleware that calls Extract and stores Operator in request context
│   └── middleware_test.go                               # NEW
└── operatorintent/
    ├── emitter.go                                       # NEW — Emitter interface + auditEmitter impl wrapping pkg/audit.Auditor
    ├── emitter_test.go                                  # NEW — paired emit on success, paired emit on downstream-error (FR-104), correlation-id round-trip, redacted metadata invariant (FR-108(c))
    ├── verbs.go                                         # NEW — operator action verb namespace (FR-102): operator.client.create, operator.client.delete, operator.role.assign, ...
    ├── verbs_test.go                                    # NEW — every verb in the FR-102 namespace is enumerated; the table is the contract
    └── redact.go                                        # NEW — redact() helper that strips API-key body / credential body fields from operator-intent metadata before emit

# --- Backend additions on existing services (FR-120..FR-128, FR-140..FR-145) ---
internal/admin/transport/http/handler.go                 # EDIT — add ListClients (FR-120) handler; ~80 LOC
internal/admin/transport/http/handler_test.go            # EDIT — add ListClients tests (cursor + status + name filter + page_size cap)
internal/admin/transport/http/routes.go                  # EDIT — register r.Get("/clients", handler.ListClients) inside r.Route("/v1", ...)
internal/admin/service/client.go                         # EDIT — add ListClients(ctx, ListClientsFilter) ([]Client, NextCursor, error) method
internal/admin/postgres/client_repo.go                   # EDIT — add ListClients(ctx, filter) query (cursor on (created_at DESC, id DESC))
internal/admin/postgres/migrations/002_clients_list_indexes.up.sql    # NEW — CREATE INDEX idx_clients_created_at_id ON clients (created_at DESC, id DESC); FR-120 cursor stability
internal/admin/postgres/migrations/002_clients_list_indexes.down.sql  # NEW — DROP INDEX IF EXISTS idx_clients_created_at_id; safe rollback
internal/admin/service/audit_emitter.go                  # EDIT — read X-Agentkeeper-Operator-{Name,Email} headers from ctx, set actor.type=operator on existing primitive events when present (FR-107)

internal/session/transport/http/handler.go               # EDIT — add ListSessions (FR-121) and RevokeSession (FR-122) handlers; FR-122 emits actor.type=operator audit when X-Agentkeeper-Operator-Name present
internal/session/transport/http/handler_test.go          # EDIT — table-driven tests for both new endpoints
internal/session/transport/http/routes.go                # EDIT — register r.Get("/sessions", ...) and r.Delete("/sessions/{sessionId}", ...)
internal/session/service/session.go                      # EDIT — add ListSessions(ctx, ListSessionsFilter) and RevokeSession(ctx, sessionID, OperatorIdentity)
internal/session/postgres/session_repo.go                # EDIT — add ListSessions query and RevokeByID query (atomic UPDATE … RETURNING for audit attribution)
internal/session/postgres/migrations/003_sessions_list_indexes.up.sql    # NEW — CREATE INDEX idx_sessions_client_created_id ON sessions (client_id, created_at DESC, id DESC); CREATE INDEX idx_sessions_created_id ON sessions (created_at DESC, id DESC); FR-121 cursor stability for both order_by modes
internal/session/postgres/migrations/003_sessions_list_indexes.down.sql  # NEW — DROP INDEX IF EXISTS idx_sessions_client_created_id; DROP INDEX IF EXISTS idx_sessions_created_id; safe rollback

internal/auditor/                                        # EDIT — significant additions
├── query/                                               # NEW dir
│   ├── filter.go                                        # NEW — Filter struct (11 filters from FR-070), Validate() with 7-day cap (FR-071, FR-123), parseFromQuery() helper
│   ├── filter_test.go                                   # NEW
│   ├── engine.go                                        # NEW — Engine interface + FileScanEngine impl (file-walk, JSON-line decode, filter, cursor on (timestamp DESC, id DESC) AND after_id ascending for live tail)
│   ├── engine_test.go                                   # NEW — fixture-based: synthetic JSONL fixture under testdata/, exercises every filter combo + cursor + after_id semantics + 7-day cap
│   ├── csv.go                                           # NEW — CSV encoder per FR-126 column contract (id,timestamp,schemaVersion,action,actor.id,actor.type,actor.name,actor.roles,target.id,target.type,target.name,result.status,result.reason,source.service,source.instance,correlationId,metadata)
│   ├── csv_test.go                                      # NEW — golden-file test against a deterministic event fixture
│   ├── jsonl.go                                         # NEW — JSONL passthrough encoder (lossless 1:1 with on-disk format per FR-126)
│   └── jsonl_test.go                                    # NEW — byte-exact round-trip from on-disk JSONL → encoder → on-wire JSONL
├── retention/                                           # NEW dir
│   ├── worker.go                                        # NEW — Worker struct: max_age_days (default 90), max_total_size_bytes (default 10 GB), interval (default 24 h); RunOnce + scheduler loop
│   ├── worker_test.go                                   # NEW — age-eviction, size-eviction, failure-on-unlink (continues), Report shape, OTel counter increments
│   └── otel.go                                          # NEW — auditor_retention_files_deleted_total{reason} counter
├── transport/http/handler.go                            # EDIT — add HandleQuery, HandleExport handlers using internal/auditor/query.Engine
├── transport/http/handler_test.go                       # EDIT — endpoint tests against query.Engine fakes
├── transport/http/routes.go                             # EDIT — register r.Get("/v1/events", ...) + r.Get("/v1/events/export", ...)
└── (no domain/storage edits beyond surface above)

# --- pkg/audit (no changes — reuses 010-kind-up-dev surface) ---
# pkg/audit/{auditor.go,http_sink.go,multi.go,writer.go,...} unchanged. The
# BFF builds an HTTPAuditor directly via audit.NewHTTPAuditor (no file
# sink — BFF is stateless per §Storage; see contracts/dashboard-api.md §3
# Boot order step 3). pkg/audit.MultiAuditor is intentionally NOT used by
# the BFF because its constructor requires a *FileWriter primary.

# --- Frontend SPA project (FR-002, FR-020..FR-029) ---
web/dashboard/                                           # NEW dir
├── package.json                                         # NEW — pinned deps per FR-020..FR-022; scripts per FR-029
├── package-lock.json                                    # NEW — checked in (npm)
├── vite.config.ts                                       # NEW — Vite 7 config with @tailwindcss/vite + react plugin
├── tsconfig.json                                        # NEW — TypeScript ~5.9 config (strict, NodeNext, jsx: react-jsx)
├── tsconfig.node.json                                   # NEW — Node-side type root for vite.config.ts
├── eslint.config.js                                     # NEW — ESLint 9 flat config with typescript-eslint + react-hooks + react-refresh
├── prettier.config.js                                   # NEW — Prettier 3 config
├── vitest.config.ts                                     # NEW — Vitest 4 config with jsdom env + setup file
├── .nvmrc                                               # NEW — pinned Node LTS (22)
├── Dockerfile                                           # NEW — multi-stage: node:22-alpine builder → nginx:alpine runtime; entrypoint runs envsubst on nginx.conf.template (FR-023)
├── nginx.conf.template                                  # NEW — reverse-proxy /api/* to ${DASHBOARD_API_BASE_URL}; preserve X-Forwarded-* headers
├── docker-entrypoint.sh                                 # NEW — envsubst → nginx.conf, then exec nginx -g 'daemon off;'
├── README.md                                            # NEW — local dev setup; FR-024 Mantine-vs-Tailwind convention; how to run lint/test/build/preview
├── docs/
│   └── style-conventions.md                             # NEW — FR-024 normative document: Mantine for components, Tailwind for layout only
├── public/                                              # NEW — static assets (favicon)
├── index.html                                           # NEW — Vite entry HTML
└── src/
    ├── main.tsx                                         # NEW — React root, MantineProvider, ModalsProvider, Notifications, RouterProvider
    ├── App.tsx                                          # NEW — AppShell with NavLink tabs (Users / Sessions / Audit) + operator-identity widget in header
    ├── theme.ts                                         # NEW — Mantine theme overrides (color scheme = light by default, dark toggle in v2)
    ├── api/
    │   ├── client.ts                                    # NEW — base SWR fetcher; reads /api base path; converts non-2xx to typed errors
    │   ├── schemas.ts                                   # NEW — Zod schemas for every BFF response (Client, ClientList, Session, SessionList, AuditEvent, AuditEventList, Operator, etc.)
    │   ├── types.ts                                     # NEW — z.infer<>-derived TS types
    │   ├── users.ts                                     # NEW — useClients(), useClient(id), useCreateClient, useDeleteClient, useAssignRole, ...
    │   ├── sessions.ts                                  # NEW — useSessions(filter), useRevokeSession, useRevokeAllSessions
    │   ├── audit.ts                                     # NEW — useAuditQuery(filter), useAuditEvent(id), exportAudit(filter, format) (returns a streaming download)
    │   └── *.test.ts                                    # NEW — Vitest tests for schema validation, error mapping
    ├── features/
    │   ├── users/
    │   │   ├── ListPage.tsx                             # NEW — paginated/sortable/searchable Mantine Table (FR-030, FR-031); Register-Client modal trigger (FR-032)
    │   │   ├── DetailPage.tsx                           # NEW — header (FR-034) + 5 sub-sections; Delete-Client header action (FR-040, AC-14)
    │   │   ├── DeleteClientModal.tsx                    # NEW — typed-confirmation modal (FR-040)
    │   │   ├── RegisterClientModal.tsx                  # NEW — display name + metadata key-value editor (FR-032)
    │   │   ├── RolesSubsection.tsx                      # NEW — Assign + per-row Revoke (FR-035)
    │   │   ├── PathRulesSubsection.tsx                  # NEW — Grant + per-row Revoke (FR-036)
    │   │   ├── APIKeysSubsection.tsx                    # NEW — Create + Revoke; OneTimeSecretModal trigger (FR-037)
    │   │   ├── CredentialsSubsection.tsx                # NEW — Create; OneTimeSecretModal trigger (FR-038)
    │   │   ├── OneTimeSecretModal.tsx                   # NEW — high-contrast modal that REQUIRES "I have saved this …" checkbox before dismiss; drops the raw secret from React state on close (FR-037, FR-038, FR-108)
    │   │   ├── SessionsSubsection.tsx                   # NEW — this-client active-sessions summary + Revoke-All-Sessions trigger (FR-039)
    │   │   └── *.test.tsx                               # NEW — Vitest tests for each (typed-confirmation, secret-drop-on-close, etc.)
    │   ├── sessions/
    │   │   ├── SessionsPage.tsx                         # NEW — grouped Mantine Table (FR-050, FR-051); polling cadence picker (FR-053); Active vs Recent toggle (FR-052)
    │   │   ├── SessionGroup.tsx                         # NEW — collapsible group row; Revoke-All-for-Client action (FR-055)
    │   │   ├── SessionDrawer.tsx                        # NEW — side panel with full detail; "View audit events" pivot (FR-056, FR-057)
    │   │   └── *.test.tsx
    │   └── audit/
    │       ├── AuditPage.tsx                            # NEW — 11-filter form (FR-070); URL-state-synced (FR-072)
    │       ├── ResultsTable.tsx                         # NEW — Mantine Table with elapsed-time indicator (FR-074)
    │       ├── EventDrawer.tsx                          # NEW — full event flattened with metadata k/v list; Copy-JSON + Group-by-correlation actions (FR-077, FR-078)
    │       ├── LiveTailToggle.tsx                       # NEW — 2-s polling via after_id cursor; auto-disable after 10 min (FR-079..FR-082)
    │       ├── ExportButtons.tsx                        # NEW — CSV + JSONL streaming download via window.location with format=… (FR-083..FR-086)
    │       ├── SavedViewsDropdown.tsx                   # NEW — list/apply/save/rename/delete; localStorage round-trip (FR-087..FR-089)
    │       └── *.test.tsx
    ├── components/
    │   ├── AppShell.tsx                                 # NEW — Mantine AppShell with header + navbar (operator widget + tab nav)
    │   ├── ConfirmModal.tsx                             # NEW — soft-destructive Mantine Modal (FR-035, FR-036, FR-054)
    │   ├── TypedConfirmModal.tsx                        # NEW — hard-destructive typed-confirmation modal (FR-039, FR-040)
    │   ├── ErrorBoundary.tsx                            # NEW — top-level React ErrorBoundary that surfaces a Mantine notification
    │   └── *.test.tsx
    └── lib/
        ├── url-state.ts                                 # NEW — useUrlState hook: bidirectional sync between filter object and URLSearchParams (FR-026, FR-072)
        ├── url-state.test.ts                            # NEW
        ├── saved-views.ts                               # NEW — load/save/list/rename/delete saved views in localStorage keyed by operator name (FR-087, FR-089)
        ├── saved-views.test.ts                          # NEW — round-trip + key collision (Edge Case)
        ├── secret-guard.ts                              # NEW — useOneTimeSecret hook: stores raw value in component state, drops on close, never logs (FR-108)
        └── secret-guard.test.ts                         # NEW

# --- Kustomize overlay (FR-005, FR-006) ---
deploy/kustomize/dashboard/                              # NEW dir
└── base/
    ├── kustomization.yaml                               # NEW — namespace: agentkeeper; resources: dashboard-api-deployment.yaml, dashboard-api-service.yaml, dashboard-api-configmap.yaml, dashboard-static-deployment.yaml, dashboard-static-service.yaml, networkpolicy-bff.yaml, networkpolicy-static.yaml, ingress.yaml
    ├── dashboard-api-deployment.yaml                    # NEW — single-replica BFF Deployment (FR-009); image: dashboard-api:latest; readinessProbe → /readyz; pod-template labels role: dashboard-bff + agentkeeper.io/role: internal-service
    ├── dashboard-api-service.yaml                       # NEW — ClusterIP Service on port 8083
    ├── dashboard-api-configmap.yaml                     # NEW — config.yaml literal with backend service URLs + auditor.base_url + identity headers + listen address
    ├── dashboard-static-deployment.yaml                 # NEW — single-replica nginx:alpine Deployment; image: dashboard-static:latest; pod-template labels role: dashboard-static
    ├── dashboard-static-service.yaml                    # NEW — ClusterIP Service on port 80
    ├── networkpolicy-bff.yaml                           # NEW — ingress: from podSelector role: dashboard-static; egress: to client-admin:8081, session-manager:8082, client-auditor:8088 (FR-006)
    ├── networkpolicy-static.yaml                        # NEW — ingress: from Ingress controller; egress: to dashboard-api:8083 only
    └── ingress.yaml                                     # NEW — Ingress for the static-asset Service (host: dashboard.agentkeeper.local in v1; production overlays override)

# --- Dockerfile (root — extended with two new build stages) ---
Dockerfile                                               # EDIT — add `dashboard-api` Go build stage (mirrors `client-admin` stage); add `dashboard-static` stage that delegates to web/dashboard/Dockerfile (or imports it); preserves the existing four stages
.dockerignore                                            # EDIT — add web/dashboard/node_modules + web/dashboard/dist patterns

# --- Makefile (extended; existing targets preserved) ---
Makefile                                                 # EDIT — add DASHBOARD_API_BINARY/CMD vars; build-dashboard-api / docker-build-dashboard-api / docker-build-dashboard-static targets; extend `build` to depend on build-dashboard-api; add the three FR-156 targets (dashboard-build, dashboard-lint, dashboard-test) that delegate to web/dashboard scripts

# --- System tests (FR-153) ---
tests/system/operator_dashboard/                         # NEW dir
├── shared_test.go                                       # NEW — Testcontainers harness: postgres + 4 backends + dashboard-api binary + (optional) static-container; helpers for spawning operator identity headers
├── us1_onboarding_test.go                               # NEW — register → assign role → grant path rule → create credentials → create API key → revoke API key (AC-07) → assert paired audit events with shared correlation_id for every step including `operator.apikey.revoke` (FR-153, SC-004) AND assert raw API-key never appears in any captured log line / span attribute / audit-event metadata (FR-108, SC-005)
├── us2_session_revoke_test.go                           # NEW — list sessions, single revoke, revoke-all-for-client, assert audit verbs operator.session.revoke + operator.sessions.revoke_all + metadata.revoked_count
├── us3_audit_query_test.go                              # NEW — seed deterministic event stream, exercise GET /v1/events with every filter, exercise GET /v1/events/export csv + jsonl, assert 7-day cap rejection (FR-071, FR-123), assert no audit-of-audit (FR-106)
├── us4_delete_client_test.go                            # NEW — delete client via BFF, assert paired operator.client.delete + client-admin primitive event with shared correlation_id, assert cascading invariants per existing client-admin semantics (AC-14)
├── us5_identity_propagation_test.go                     # NEW — request without identity header → 401, request with header → success + downstream audit attribution = operator.<name>; --dev-operator=alice mode → success without header + startup-log line (FR-010..FR-014)
└── us6_retention_test.go                                # NEW — synthetic 120-day partition fixture + 12 GB total; one retention pass MUST delete partitions > 90 days AND get total under 10 GB; failure-on-unlink continues on next pass (FR-140..FR-145)

# --- Cross-reference note (FR-128) ---
specs/001-client-auditor/spec.md                          # EDIT — add a top-level §201 cross-reference note: "(superseded by 011-operator-dashboard FR-128 — audit log querying is in scope as of 2026-05-06)"
```

**Structure Decision**: Multi-service Go repository with a co-located frontend
project. The BFF lives under `cmd/dashboard-api/` and `internal/dashboard/`,
mirroring the existing four-binary pattern (`cmd/<service>/{main.go,
config.go,otel.go}` + `internal/<service>/{transport,service,postgres}/`).
The frontend lives at the new top-level `web/dashboard/` directory (not under
`cmd/` because it is not a Go binary; not under `internal/` because it is not
a Go package; the `web/` top-level cleanly signals "frontend project root"
to contributors and to `golangci-lint`'s default exclusions). The Kustomize
overlay lives at `deploy/kustomize/dashboard/base/` mirroring the existing
four service overlays. System tests are clustered under
`tests/system/operator_dashboard/` so the six US-* tests share a single
harness file. The agent-context update from `update-agent-context.sh codex`
will land in `AGENTS.md` and `.cursor/rules/specify-rules.mdc` per the
project's existing convention.

## Phase 0: Outline & Research

**Output**: `specs/011-operator-dashboard/research.md` (separate file in this
directory). research.md resolves every Technical Context decision listed
above, with Decision / Rationale / Alternatives Considered for each. Major
research topics:

- **R1**: BFF placement — `cmd/dashboard-api/` + `internal/dashboard/` vs. embed
  in an existing service. Decision: new fifth binary (FR-001).
- **R2**: BFF → backend HTTP client design — stdlib `net/http` + `otelhttp.Transport`
  + per-request deadline; no third-party retry library; no circuit breaker
  in v1 (the underlying `client-admin`/`session-manager`/`client-auditor`
  surfaces are co-located in-cluster).
- **R3**: Operator identity middleware — header trust + dev-operator opt-in
  + downstream propagation. The OperatorExtractor interface is the only seam.
- **R4**: Two-event audit pattern + correlation-id propagation. The BFF
  reuses the `pkg/audit.Auditor` interface and constructs the auditor via
  `pkg/audit.NewHTTPAuditor` directly (HTTP-only, no file sink — BFF is
  stateless per §Storage); `pkg/audit.MultiAuditor` is NOT used because
  its constructor requires a `*FileWriter` primary. Operator-intent
  emission is best-effort per FR-104; correlation_id = the request-id
  middleware value (FR-101) propagated as `X-Agentkeeper-Correlation-Id`
  to backends.
- **R5**: Frontend stack pinning per FR-020..FR-022 (every dependency named).
- **R6**: Static-asset container — `nginx:alpine`, runtime config injection
  via `envsubst` on `nginx.conf.template`, `X-Forwarded-*` preservation.
- **R7**: `client-admin` `GET /v1/clients` — cursor pagination on
  `(created_at DESC, id DESC)`, `status` multi-value, `name` ILIKE substring,
  `page_size` default 50 / max 200.
- **R8**: `session-manager` `GET /v1/sessions` and `DELETE /v1/sessions/{id}` —
  `client_id` filter, `status` multi-value, required `time_range` (max 7
  days), `order_by` default `(client_id ASC, created_at DESC)`. Per-session
  revoke emits `actor.type=operator` audit event when operator headers are
  present.
- **R9**: `client-auditor` `GET /v1/events` query engine — file-scan over
  date-partitioned JSONL, 11 filters, 7-day cap, cursor on
  `(timestamp DESC, id DESC)`, `after_id` cursor for live tail
  (chronological ascending).
- **R10**: `client-auditor` `GET /v1/events/export` streaming + CSV/JSONL
  encoding. CSV columns per FR-126 contract; JSONL byte-identical to on-disk.
- **R11**: Audit retention worker — file-walk + age + size + interval +
  failure containment. `os.Remove` only; no fsync of the directory; the
  read-side query iterator MUST tolerate partition disappearance mid-scan
  (decision recorded in research.md).
- **R12**: Kustomize layout — `dashboard/base/` only in v1 (single replica,
  trusted-network posture, no production overlay yet); NetworkPolicy ingress
  ↔ static, egress → three Service names by label.
- **R13**: System-test strategy — six stored Testcontainers tests under
  `tests/system/operator_dashboard/`, all `//go:build system`. Justification
  for default-gate placement: the BFF is a Go binary inside the existing
  Testcontainers shape, not a Kind-resident toolchain.
- **R14**: Frontend test strategy — Vitest + jsdom + RTL + user-event for
  unit + component tests; no end-to-end (Playwright/Cypress) test surface in
  v1 (the BFF E2E coverage in tests/system/operator_dashboard/ is the
  end-to-end signal; SPA E2E is a v2 follow-up). FR-154 surface scope
  matches this.

## Phase 1: Design & Contracts

**Prerequisites**: research.md complete (Phase 0 output above).

**Outputs** in `specs/011-operator-dashboard/`:

- **`data-model.md`** — entities, validation rules, state transitions:
  - **Operator** (transient, per-request) — `Name`, `Email?`, `Source ∈
    {header,dev-operator}`. Constructed by `identity.OperatorExtractor`;
    propagated through `context.Context`; serialised to downstream backends
    via `X-Agentkeeper-Operator-Name` / `-Email`.
  - **OperatorIntent** — `Action ∈ FR-102 namespace`, `Actor (=Operator)`,
    `Target`, `Result.Status ∈ {success,error,denied}`, `CorrelationID`,
    `Metadata`. Constructed inside `internal/dashboard/service/<feature>.go`
    after the downstream call returns (or fails); emitted by
    `operatorintent.Emitter`.
  - **ClientListResponse** — `{items: []ClientSummary, next_cursor: string}`
    with the cursor encoding `(created_at, id)` base64.
  - **SessionGroupRow** — UI-side aggregate; the BFF returns flat `[]Session`
    and the SPA groups in-memory by `client_id`.
  - **AuditQueryFilter** — 11 filters per FR-070; `Validate()` enforces
    7-day cap (FR-071, FR-123); cursor encoding `(timestamp, id)` ↔ `after_id`
    for live tail.
  - **SavedView** — `{name, filter, createdAt, updatedAt}`; `localStorage`
    key shape `agentkeeper.dashboard.savedViews.<operator-name-hash>` (FR-087)
    — `<operator-name-hash>` is the canonical SHA-256 hex of `Operator.Name`
    truncated to the first 16 hex chars per `data-model.md` §3.1, mirrored by
    the UI preferences key `agentkeeper.dashboard.prefs.<operator-name-hash>`
    in `data-model.md` §3.2 so a single hash value namespaces both per-operator-per-browser surfaces.
- **`contracts/dashboard-api.md`** — every BFF `/api/*` endpoint, request
  + response schema (Zod-mappable JSON), error model, redacted-endpoint list,
  CORS posture (none — same-origin via nginx reverse-proxy).
- **`contracts/client-admin-additions.md`** — `GET /v1/clients` request +
  response schema, cursor encoding, `status` enum, `name` substring match
  semantics, page_size cap. Includes the FR-107 operator-identity-header
  read on existing mutations (the change is small but the contract documents
  the post-change behaviour explicitly).
- **`contracts/session-manager-additions.md`** — `GET /v1/sessions` and
  `DELETE /v1/sessions/{sessionId}` request + response schemas, audit-emit
  semantics on revoke, `time_range` cap, `order_by` shape.
- **`contracts/client-auditor-additions.md`** — `GET /v1/events` (filter
  shape, cursor, `after_id`, page_size cap) + `GET /v1/events/export` (format
  query param, headers, streaming chunk shape, CSV column header sequence,
  JSONL byte-identical guarantee) + the FR-127 query-engine seam.
- **`contracts/audit-retention.md`** — Worker contract: configuration shape
  (`auditor.retention.{max_age_days, max_total_size_bytes, interval}`),
  scheduling loop, per-deletion log line shape (key set documented),
  `auditor_retention_files_deleted_total{reason}` metric label values, the
  failure-containment invariant (one ERROR + continue, never crash).
- **`contracts/operator-identity.md`** — `X-Forwarded-User` / `-Email`
  trust contract, `X-Agentkeeper-Operator-Name` / `-Email` propagation
  contract, `--dev-operator=<name>` CLI flag, 401 contract (status code,
  body shape, `WWW-Authenticate` header shape — `Bearer` is wrong here; we
  return a stable JSON body and no `WWW-Authenticate` because the proxy is
  upstream of us), nginx `proxy_set_header` rules.
- **`contracts/operator-intent-events.md`** — Two-event pattern, correlation_id
  propagation rules, FR-102 action verb table, FR-104 failure-path emission
  contract, FR-108 redaction discipline (the four allowlists named — log
  redaction allowlist, OTel `forbidigo` rule, operator-intent metadata
  whitelist, frontend notification text guardrail).
- **`contracts/frontend-stack.md`** — Pinned dependency table (every package
  + version), Mantine-vs-Tailwind boundary (FR-024 normative wording reused
  from `web/dashboard/docs/style-conventions.md`), SWR + Zod fetcher pattern
  (the `apiClient(schema, url, init)` shape), URL filter sync hook contract,
  scripts table (FR-029).
- **`quickstart.md`** — Operator + contributor run sheet:
  - § 1 Prerequisites (Node 22 LTS, npm, Go 1.26+, Docker, Kind, kubectl)
  - § 2 Local dev (`make dashboard-build && make build && cmd/dashboard-api/dashboard-api --dev-operator=alice` + `cd web/dashboard && npm run dev`)
  - § 3 Smoke tests on Kind via the existing 010-kind-up-dev `make kind-up`,
    plus `kubectl apply -k deploy/kustomize/dashboard/base/`
  - § 4 Hitting each tab manually + the export endpoint via curl
  - § 5 Running the system tests (`make test-system` exercises every story
    by default)

**Agent context update**: run
`bash .specify/scripts/bash/update-agent-context.sh codex` after data-model
+ contracts land. The script appends the new technologies (React 19,
Vite 7, Mantine v8, Tailwind v4, Vitest 4, ESLint 9, Prettier 3, SWR, Zod
v4, `nginx:alpine` static-asset container) to `AGENTS.md` and
`.cursor/rules/specify-rules.mdc` between the existing markers.

## Complexity Tracking

> Filled because Constitution Check identified one design choice that warrants
> explicit justification: adding a fifth Go service binary (`dashboard-api`).

| Violation | Why Needed | Simpler Alternative Rejected Because |
|-----------|------------|-------------------------------------|
| New fifth Go service binary `dashboard-api` (vs. embedding the BFF inside an existing service binary, e.g. `client-admin`) | FR-001 mandates a separate BFF. FR-004 forbids the BFF from accessing backend databases directly. The BFF owns three cross-cutting concerns that no existing service should own: (a) operator-identity extraction from upstream-proxy headers (no other service interacts with upstream-proxy headers), (b) correlation-id minting and propagation across three downstream backends (FR-101), (c) two-event operator-intent audit emission with FR-108 secret-redaction discipline (the BFF's only writers of `actor.type=operator` events). | (1) **Embed in `client-admin`** — rejected because (i) it would cause `client-admin` to depend on `session-manager` and `client-auditor` HTTP clients, breaking the current "each service owns one bounded context" pattern; (ii) the secret-redaction discipline (FR-108) would have to be re-asserted on `client-admin`'s primitive endpoints, which would cause a wide blast radius for any future redaction bug. (2) **Drop the BFF and call backends directly from the SPA** — rejected because the SPA cannot be trusted to mint operator-intent events (a malicious browser extension could suppress them) and cannot enforce the secret-redaction discipline (the SPA literally renders the raw secret in the one-time modal). The trust boundary at the BFF is the structural compensating control for FR-017's "no in-product authZ" stance. (3) **Add the BFF as a chi sub-router on `client-auditor`** (so the operator-intent audit emission is co-located with the auditor) — rejected because it would entangle the auditor's append-only durability surface with the BFF's request/response surface and break the auditor's ingress NetworkPolicy posture (auditor today admits only `agentkeeper.io/role: internal-service` peers; the BFF must admit the static-asset container only). |

No other complexity justifications are required. The remaining design moves
(`dashboard/base/` overlay, `web/dashboard/` SPA, `internal/auditor/{query,
retention}/` packages, the six system tests) all fall out of explicit FRs
that the spec already justified.

## Post-Design Constitution Re-evaluation

After Phase 1 design (research.md + data-model.md + 8 contract files +
quickstart.md), the Constitution Check is re-evaluated below. No principle
has regressed; one principle has strengthened (Principle V — additional
catching tests pinned in the contracts).

| Principle | Pre-design | Post-design | Notes |
|-----------|-----------|-------------|-------|
| I — Test-First | PASS | PASS | Each user story (US-1..US-6) now has a named system test in `quickstart.md` §2.4 + `contracts/dashboard-api.md` §5; six tests in total. Coverage gate for SPA pinned at 70%/70%/60%/70% in `frontend-stack.md` §6.1. |
| II — Simple Design | PASS | PASS | Zero new external Go deps confirmed (research.md §R2). Zero new persistent stores confirmed (data-model.md §preamble). Single new binary; single new SPA project. No premature retry / circuit-breaker layers. |
| III — Explicit Layer Boundaries | PASS | PASS | BFF has its own binary + own internal package tree. Backend additions are physically scoped to existing service trees. SPA layout (`api/`, `lib/`, `features/`, `components/`, `types/`) per `frontend-stack.md` §2 keeps cross-feature imports out. |
| IV — Interface-Driven | PASS | PASS | All cross-cutting types are interfaces: `OperatorExtractor`, `Emitter`, `ClientAdmin`, `SessionManager`, `ClientAuditor`, `query.Engine`. Concrete impls are unit-test-replaceable. |
| V — Security, Errors, Observability | PASS | **STRENGTHENED** | FR-108 redaction allowlist locked at `data-model.md` §1.2 with a per-action enumeration. Catching tests pinned at three layers: type boundary (`operatorintent/redaction_test.go`), HTTP boundary (`users_handler_test.go`), end-to-end (`us1_onboarding_test.go`). Identity rejection metric named (`dashboard_identity_rejections_total`). Audit-of-audit guard (FR-106) structurally enforced via dedicated `*http.Client` for the audit-emit path (no audit middleware on it). |
| Technical Standards | PASS | PASS | Go 1.26+ confirmed (research.md §R2). All new code paths have testify + Testcontainers-go test coverage. `Makefile` targets named in `frontend-stack.md` §3 are the FR-156 canonical surface (`dashboard-build`, `dashboard-lint`, `dashboard-test`) plus a non-FR-156 helper `dashboard-install` chained as a prerequisite; `make lint` and `make test` umbrella targets gain `dashboard-lint` / `dashboard-test` deps. No `web-*` aliases. |

**Net result**: Constitution gate remains PASS; no remediation required;
no new Complexity Tracking entries beyond the one already justified
(fifth Go service binary).

## Artefacts produced (Phase 0 + Phase 1)

The following files are the deliverables of `/speckit-plan` for this branch
and are committed alongside this `plan.md`:

| Path | Phase | Purpose |
|------|-------|---------|
| `specs/011-operator-dashboard/plan.md` | 0+1 (this file) | LLD master |
| `specs/011-operator-dashboard/research.md` | 0 | 14 research items resolving every NEEDS CLARIFICATION |
| `specs/011-operator-dashboard/data-model.md` | 1 | Server + client + browser-local types |
| `specs/011-operator-dashboard/contracts/dashboard-api.md` | 1 | BFF HTTP API |
| `specs/011-operator-dashboard/contracts/client-admin-additions.md` | 1 | `GET /v1/clients` + operator attribution |
| `specs/011-operator-dashboard/contracts/session-manager-additions.md` | 1 | `GET /v1/sessions` + `DELETE /v1/sessions/{id}` |
| `specs/011-operator-dashboard/contracts/client-auditor-additions.md` | 1 | `GET /v1/events` + `GET /v1/events/export` + retention worker |
| `specs/011-operator-dashboard/contracts/operator-identity.md` | 1 | Header trust + dev mode + propagation |
| `specs/011-operator-dashboard/contracts/operator-intent-events.md` | 1 | Two-event pattern + FR-108 redaction |
| `specs/011-operator-dashboard/contracts/audit-retention.md` | 1 | Retention algorithm + metrics + edge cases |
| `specs/011-operator-dashboard/contracts/frontend-stack.md` | 1 | Pinned SPA deps + layout + tests |
| `specs/011-operator-dashboard/quickstart.md` | 1 | Operator + developer runbook |

Agent context files (`AGENTS.md`, `.cursor/rules/specify-rules.mdc`) updated
via `.specify/scripts/bash/update-agent-context.sh`.
