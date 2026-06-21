# Implementation Plan: HTML Design-Reference Prototype

**Branch**: `021-html-prototype` | **Date**: 2026-06-21 | **Spec**: [spec.md](./spec.md)

**Input**: Feature specification from `/specs/021-html-prototype/spec.md`

**Note**: This file is the `/speckit-plan` output. Execution workflow lives in `.specify/templates/plan-template.md`.

## Summary

Complete the standalone, self-contained AgentKeeper Admin Console **design-reference prototype** under `web/dashboard/`. The prototype is a browser-rendered single-page app driven entirely by in-memory mock data (`window.AK_DATA`), built with React 18 + Babel via CDN and vanilla CSS. It exists to let reviewers walk the full Operator Dashboard UX — every tab, plus the three signature interaction sets (Clients safeguards §1, grouped Sessions + revoke/drawer §2, Audit drawer/live-tail/export/saved-views §3) — before the production Vite SPA (#33–#36) is built.

The scaffold already exists: `AgentKeeper Console.html` (entry + script loader), `app.jsx` (router/sidebar/topbar with Sessions wired), `data.js` (mock data for 6 client session groups + `operator.*` audit verbs), and `styles.css` (drawer + session-group CSS). What remains is the JSX the entry page already references but which is **missing on disk**: the two shared files (`components.jsx`, `tweaks-panel.jsx`) and all eight page files under `pages/`. Three pages need real interaction logic (`clients.jsx` enhance §1, `sessions.jsx` new §2, `audit.jsx` enhance §3); the other five are copy-from-design as-is.

This is explicitly **not** the shipping artifact and **not** wired to real services.

## Technical Context

**Language/Version**: JavaScript (ES2020+) authored as JSX, transpiled in-browser by `@babel/standalone` 7.29.0. No build step, no bundler.

**Primary Dependencies**: React 18.3.1 (UMD `react.development.js`), ReactDOM 18.3.1 (UMD), `@babel/standalone` 7.29.0 — all loaded from the `unpkg.com` CDN with SRI integrity hashes (see `AgentKeeper Console.html`). Fonts (Inter, JetBrains Mono) from Google Fonts. No npm/package.json, no `node_modules`.

**Storage**: None. All state is in-memory React state seeded from `window.AK_DATA` (defined in `web/dashboard/data.js`). No persistence, no localStorage requirement, no backend.

**Testing**: Manual, browser-based verification against the acceptance scenarios and `quickstart.md`. No automated test framework (no Go `testing`/`testify`, no Testcontainers, no headless browser harness) — justified in Constitution Check + Complexity Tracking as appropriate for a throwaway design-reference prototype.

**Target Platform**: Modern desktop browsers (Chrome/Firefox/Safari, current). Fixed `viewport width=1280` (desktop-only by design; the production SPA owns responsive concerns).

**Project Type**: Standalone single-page browser prototype (design/interaction reference). It is a sibling of, not part of, the Go microservices or the future production SPA scaffold.

**Performance Goals**: N/A as a product metric. Reviewer-perceptible goal only: prototype renders immediately on local file open with no spinner/blocking network call to a backend. (CDN script fetch on first load is an accepted prototype constraint.)

**Constraints**:
- Self-contained: opening `AgentKeeper Console.html` must load and operate the whole experience on mock data with no real backend (FR-001, FR-009).
- Offline w.r.t. *services*: no calls to AgentKeeper services; externally referenced CDN libraries are a known, accepted prototype-only constraint, not a production concern (spec Edge Cases + Assumptions).
- Every referenced file must exist and load without 404/missing-file errors (FR-002, FR-003).
- Destructive actions guarded by typed-confirmation must stay blocked until the exact value is entered (FR-007).
- Export (CSV/JSONL) must be produced client-side via `Blob`/download, no backend (FR-006, SC-005).

**Scale/Scope**: ~10 JSX files to add (2 shared + 8 pages) wiring 8 navigable tabs/pages. Mock dataset: 10 clients, 6 client session-groups, 14 secrets, 6 roles, 3 providers, 3 environments, 16 audit events. Single reviewer at a time; no concurrency, multi-tenant, or load concerns.

## Constitution Check

*GATE: Evaluated before Phase 0 and re-checked after Phase 1 design.*

The project constitution (v1.0.0) is written for the **Go security-sensitive microservices** that ship AgentKeeper. This feature is a **non-shipping, browser-only, mock-data design-reference prototype**. Per Principle II (simplest design that satisfies the requirement) and the constitution's own scoping ("applies to all code, plans, tasks"), the runtime/test/tooling standards are evaluated below with an explicit, documented prototype carve-out rather than silently ignored. Each deviation is tracked in **Complexity Tracking**.

| Constitution element | Applies here? | Disposition |
|---|---|---|
| **I. Test-First Delivery** (TDD unit tests + Testcontainers system test per story) | Adapted | No Go code, no services, no Testcontainers-able runtime. "Tests" are reinterpreted as **manual browser verification scripts** in `quickstart.md`, one independent verification per user story, written/defined before the page logic they validate. Deviation tracked. |
| **II. Simple, Production-Grade Design** | Yes (in spirit) | Honored. Simplest viable approach: copy-as-is for static pages, minimal React state for interactions, no framework/build added. Mock-data layer kept separate from views. |
| **III. Explicit Layer Boundaries** | Yes (adapted) | Honored. `data.js` (mock data) is the single data seam; pages/components are the view layer; no business logic is duplicated into the data layer. There is no transport/domain/infra stack to separate — N/A for a static prototype. |
| **IV. Interface-Driven Composition** | Adapted | The single meaningful seam is `window.AK_DATA` consumed read-only by pages, plus the `goto(page, params)` router contract. No speculative interfaces introduced (YAGNI), consistent with the principle. |
| **V. Security, Errors, and Observability** | Adapted | No real auth/secrets/audit emission exist to secure. The prototype instead **demonstrates** security UX (typed-confirmation safeguards FR-004/FR-007, "I saved this key" gate, masked token hashes). No structured logs/metrics/traces — there is no production runtime. Deviation tracked. |
| **Technical Standards** (Go latest, `make`, cobra, viper, zap, OTel, golangci-lint, gofmt) | No | Entirely Go-toolchain specific. Not applicable to a CDN React/JSX/CSS browser artifact. Deviation tracked. |
| **Required Make targets / `make all`** (build, test, lint, vulncheck) | No | No Go module, no compile/lint/vuln surface for this artifact. Validation is the `quickstart.md` manual walkthrough. Deviation tracked. |
| **K8s deployability** | No | The artifact is opened from the filesystem in a browser; it is never deployed. The production SPA (#33) owns deployment. Deviation tracked. |
| **Spec Kit workflow** (specify → plan → tasks → implement → gates) | Yes | Followed. This plan + forthcoming tasks.md keep the artifact inside the governed workflow. |

**Gate result**: PASS with documented deviations. No constitution MUST is violated in a way that affects shipping product code; all deviations are confined to a throwaway prototype and are justified in Complexity Tracking. No blocking violations; no unresolved `NEEDS CLARIFICATION`.

## Project Structure

### Documentation (this feature)

```text
specs/021-html-prototype/
├── plan.md              # This file
├── research.md          # Phase 0 output
├── data-model.md        # Phase 1 output (mock-data entity shapes)
├── quickstart.md        # Phase 1 output (manual browser verification guide)
├── contracts/
│   ├── component-contracts.md   # Page/shared component props + globals contract
│   └── interaction-contracts.md # Signature interactions §1/§2/§3 behavior contracts
├── checklists/
│   └── requirements.md  # Pre-existing spec quality checklist
└── tasks.md             # Phase 2 output (/speckit-tasks — NOT created here)
```

### Source Code (repository root)

All work for this feature is confined to the existing `web/dashboard/` prototype directory. No backend service, Go package, or production SPA scaffold is touched.

```text
web/dashboard/
├── AgentKeeper Console.html   # ✅ entry point + ordered <script> loader (exists)
├── app.jsx                    # ✅ App router, Sidebar, Topbar (exists; Sessions wired)
├── data.js                    # ✅ window.AK_DATA mock data + trailFor() (exists)
├── styles.css                 # ✅ all styling incl. drawer + session-group (exists)
├── components.jsx             # ⬜ ADD — shared: I (icons), SystemHealth, badges,
│                              #         drawer, modal, typed-confirm, table primitives
├── tweaks-panel.jsx           # ⬜ ADD — TweaksPanel/useTweaks/TweakSection/Radio/Color/Toggle
└── pages/
    ├── overview.jsx           # ⬜ ADD — copy-from-design as-is (US3)
    ├── roles.jsx              # ⬜ ADD — copy-from-design as-is (US3)
    ├── secrets.jsx            # ⬜ ADD — copy-from-design as-is (US3)
    ├── environments.jsx       # ⬜ ADD — copy-from-design as-is (US3)
    ├── provider.jsx           # ⬜ ADD — copy-from-design as-is (US3)
    ├── clients.jsx            # ⬜ ADD — ENHANCE §1 (US2): saved-key gate, credentials
    │                          #         sub-section, typed-confirm revoke-all + delete
    ├── sessions.jsx           # ⬜ ADD — NEW §2 (US2): grouped rows, polling selector,
    │                          #         session drawer, per-session/per-client revoke,
    │                          #         view-audit-events drill-down
    └── audit.jsx              # ⬜ ADD — ENHANCE §3 (US2): side drawer, group-by-cid,
                               #         live tail (2s / 10-min auto-off), CSV+JSONL
                               #         export via Blob, saved views
```

**Structure Decision**: Single standalone prototype directory (`web/dashboard/`). This is neither the "single project" nor "web app frontend+backend" template option — it is a self-contained, build-free browser artifact, so a flat `web/dashboard/` tree with a `pages/` subdir (already assumed by the entry page's script loader) is the correct and simplest layout. The script load order in `AgentKeeper Console.html` (globals defined before consumers) is the de-facto module system; new files must be authored to match the globals already referenced in `app.jsx` (`I`, `SystemHealth`, `OverviewPage`, `ClientsPage`, `SessionsPage`, `EnvironmentsPage`, `RolesPage`, `SecretsPage`, `ProviderPage`, `AuditPage`, `TweaksPanel`, `useTweaks`, `TweakSection`, `TweakRadio`, `TweakColor`, `TweakToggle`).

## Complexity Tracking

> Deviations from constitution defaults, all confined to this throwaway prototype.

| Violation (vs. constitution default) | Why Needed | Simpler Alternative Rejected Because |
|---|---|---|
| No Go TDD unit tests; "tests" are manual browser steps | There is no Go/compiled code to unit-test; the artifact is JSX rendered in a browser. | A JS unit-test harness (Jest/Vitest) or headless-browser suite would add a build/toolchain the prototype deliberately avoids and outlive the prototype's short life; cost exceeds value for a design reference. |
| No Testcontainers system test per story | The prototype has no runtime services/containers to exercise; all "dependencies" are mock data in-process. | Spinning real services would contradict FR-001/FR-008/FR-009 (must run on mock data, not wired to real services). |
| No Go toolchain (`make build/test/lint/vulncheck`, cobra/viper/zap/OTel) | The artifact is HTML/JSX/CSS with zero Go surface; none of these tools apply. | Forcing a Go module wrapper would add meaningless scaffolding around static files. |
| No structured logs/metrics/traces (Principle V observability) | No production runtime exists to observe; the prototype only renders UI on mock data. | Adding telemetry to a throwaway browser mock has no operational consumer. |
| Not Kubernetes-deployable | Opened directly in a browser as a design reference; the production SPA (#33) owns deployment. | Containerizing/serving the mock would imply it is a shipping artifact, contradicting FR-008. |
| Third-party libraries via public CDN (no vendoring/SRI-pinned local copy beyond existing hashes) | Matches the pre-existing prototype approach and keeps it a single openable file set; SRI hashes already pin versions. | Vendoring a bundler/`node_modules` reintroduces the build step the prototype was created to avoid. |

## Phasing & Dependency Notes

### Intentional priority/dependency inversion (US1 integration gate)

The prototype mounts as a **single React app**: `app.jsx` renders the whole shell and routes to every tab, so the experience cannot be walked end-to-end until *all* tab pages exist. This produces a deliberate inversion that `/speckit-analyze` correctly flags and which is documented here so it reads as intentional, not an oversight:

- **US1 (P1)** owns the *integration* acceptance — "navigate every tab on mock data with no dead-ends" (`tasks.md` **T008**, the **integration gate**).
- That gate can only PASS once the **US2** signature-tab pages (`clients/sessions/audit.jsx`) and the **US3 (P2)** supporting pages (`overview/roles/secrets/environments/provider.jsx`) exist.
- So a **P1** acceptance task (T008) depends on **P2** deliverables (US3 pages). This is the lowest-churn resolution: we keep priorities as-is (US1 = the reviewer's full-walkthrough value; US3 = completeness) rather than reshuffling, because the single-mount architecture makes the integration pass naturally last regardless of label.
- The ordering is a **DAG with no cycle**: `Setup → Foundational → {US2 pages ∥ US3 pages} → T008 (US1 integration gate) → {T029 ∥ T029a ∥ T029b ∥ T030} → T029c → T031`. See `tasks.md` §"Dependencies & Execution Order" for the per-task detail.

### Verification is prototype-appropriate (manual/browser)

Consistent with the Constitution Check above and Complexity Tracking, **all** acceptance and success criteria for this feature — including the new **SC-006** (the artifact visibly labels itself a non-shipping design reference on the entry page and every tab) — are validated by the **manual, browser-based** walkthrough in `quickstart.md`, not by an automated Go/JS test harness. The Go constitution's automated-test, Testcontainers, toolchain, and runtime-observability standards do **not** apply to this build-free, mock-data browser artifact; they are carved out explicitly (not silently ignored) in the Constitution Check table and Complexity Tracking. SC-006 specifically is exercised by tasks **T006** (label present and persists across tabs) and **T031** (final walkthrough confirms it reads clearly as a design reference).
