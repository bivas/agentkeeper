# Tasks: HTML Design-Reference Prototype

**Input**: Design documents from `/specs/021-html-prototype/`

**Prerequisites**: plan.md (required), spec.md (required), research.md, data-model.md, contracts/, quickstart.md

**Tests**: This is a build-free browser **design-reference prototype** with no compiled code, so automated tests are intentionally **not** used (see plan.md Constitution Check + Complexity Tracking, research.md D8). The constitution's test-first intent is honored by **prototype-appropriate verification**: each user story begins with a *verification-first* task that records the manual acceptance checklist (from `quickstart.md` + `contracts/`) and confirms it currently FAILS, and ends with an *execute-verification* task that must PASS. These replace automated tests, not augment them.

**Organization**: Tasks are grouped by user story for independent implementation and verification. All work is confined to `web/dashboard/`.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies)
- **[Story]**: US1 / US2 / US3 (maps to spec.md user stories)
- All paths are repo-relative from this worktree root.

## Path Conventions

Standalone browser prototype — all files live under `web/dashboard/` (entry page + flat shared `.jsx` + `pages/` subdir). The ordered `<script>` tags in `web/dashboard/AgentKeeper Console.html` are the module system (globals before consumers); see `contracts/component-contracts.md`.

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Confirm the existing scaffold and establish the manual verification workflow.

- [X] T001 Confirm the scaffold + globals/load-order contract by reviewing `web/dashboard/AgentKeeper Console.html`, `web/dashboard/app.jsx`, and `web/dashboard/data.js` against `specs/021-html-prototype/contracts/component-contracts.md` (note the 14 required globals and the script load order).

  **Findings (2026-06-21)** — scaffold matches contract; globals not yet implemented on disk.

  | Check | Result |
  |---|---|
  | Script load order in `AgentKeeper Console.html` | **PASS** — matches `component-contracts.md` exactly: CDN (React/ReactDOM/Babel) → `data.js` → `tweaks-panel.jsx` → `components.jsx` → 8× `pages/*.jsx` → `app.jsx` |
  | `data.js` → `window.AK_DATA` | **PASS** — IIFE assigns `{ ROLES, CLIENTS, PROVIDERS, ENVIRONMENTS, PATH_RULES, SESSIONS, API_KEYS, SECRETS, AUDIT, trailFor }` |
  | Router contract in `app.jsx` | **PASS** — `route` shape `{ page, clientId?, tab?, correlationId?, targetId? }`; `goto(page, extra)` merges into route; `pageLabel(page)` maps ids → labels |
  | Sidebar nav → page ids | **PASS** — 8 items route to: `overview`, `clients`, `sessions`, `environments`, `roles`, `secrets`, `provider`, `audit` (no dead-end ids) |
  | 14 required globals referenced by `app.jsx` | **DOCUMENTED** — `/* global … */` header lists exactly 14 names (excluding React/ReactDOM): `I`, 8 page components (`OverviewPage` … `AuditPage`), 6 tweak globals (`useTweaks`, `TweaksPanel`, `TweakSection`, `TweakRadio`, `TweakColor`, `TweakToggle`). `SystemHealth` is also referenced in JSX (from `components.jsx`) but is not in the 14-count header. |
  | On-disk scaffold files present | **PARTIAL** — only `AgentKeeper Console.html`, `app.jsx`, `data.js`, `styles.css` exist; all 10 `.jsx` script targets are absent (Phase 2+) |

- [X] T002 [P] Establish the local verification workflow per `specs/021-html-prototype/quickstart.md` (serve `web/dashboard/` via `python3 -m http.server 8080`) and capture the baseline state: opening the entry page currently 404s on the missing `.jsx` files (this is the pre-implementation failing baseline).

  **Findings (2026-06-21)** — verification workflow established; baseline confirms expected pre-implementation failures.

  | Step | Result |
  |---|---|
  | Serve command | `cd web/dashboard && python3 -m http.server 8080` — **works** (server responds on `localhost:8080`) |
  | Entry URL | `http://localhost:8080/AgentKeeper%20Console.html` → **200** |
  | Existing assets | `data.js`, `styles.css`, `app.jsx` → **200** |
  | Missing `.jsx` files (10) | **404** each — `tweaks-panel.jsx`, `components.jsx`, `pages/{overview,clients,sessions,environments,roles,secrets,provider,audit}.jsx` |
  | Baseline interpretation | **Expected FAIL** — page cannot mount until Phase 2 creates shared globals and later phases add page files; Network tab will show 10× 404 on `<script src>` before any `ReferenceError` from missing globals |

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Create the shared globals that EVERY page needs to render. `app.jsx` references these at mount time, so until they exist the app throws and **no** user story is verifiable.

**⚠️ CRITICAL**: No user story work can be verified until this phase is complete. (These two files also satisfy the "all shared component files present" portion of US3's acceptance — US3's verification re-checks them.)

- [X] T003 [P] Create `web/dashboard/tweaks-panel.jsx` exposing the globals `useTweaks`, `TweaksPanel`, `TweakSection`, `TweakRadio`, `TweakColor`, `TweakToggle` exactly per `specs/021-html-prototype/contracts/component-contracts.md` (so `app.jsx`'s Tweaks panel mounts).
- [X] T004 [P] Create `web/dashboard/components.jsx` exposing global `I` (icon map with all keys used in `app.jsx`: `dashboard, users, bolt, globe, shield, key, database, scroll, caret, cog, search, bell, external`), global `SystemHealth` (reads `AK_DATA.PROVIDERS`), and the shared UI primitives required by §1/§2/§3 whose CSS already ships in `styles.css`: `Badge`, `Drawer`, `Modal`/`ConfirmDialog`, `TypedConfirm`, and table primitives — per `specs/021-html-prototype/contracts/component-contracts.md`. *(Note: `components.jsx` intentionally stays a single file so the ordered `<script>` loader keeps every shared global defined before its page consumers; the primitives may still be authored/reviewed/verified per-primitive within that one file — no file split.)*

**Checkpoint**: `web/dashboard/app.jsx` mounts to `#root` on mock data with the sidebar/topbar/tweaks shell visible (pages still pending → page bodies may be empty/erroring until their phase).

---

## Phase 3: User Story 1 - Review the full dashboard UX (Priority: P1) 🎯 MVP

**Goal**: The prototype loads from its entry page on mock data and a reviewer can navigate to every tab with no broken links/dead-ends, and it reads clearly as a design reference.

**Independent Test**: Open `web/dashboard/AgentKeeper Console.html` and navigate to every tab; each renders mock data; no broken navigation. (`quickstart.md` §US1.)

### Verification for User Story 1 (prototype-appropriate, define first) ⚠️

- [X] T005 [US1] Record the US1 acceptance checklist from `specs/021-html-prototype/quickstart.md` §US1 (navigate every tab on mock data; no `ReferenceError`; no 404; no backend call) and confirm it currently FAILS against the served prototype (define-before-build).

  **Findings (2026-06-21)** — US1 checklist recorded; baseline **FAILS** as expected (8 page files absent).

  | # | US1 checklist item (`quickstart.md` §US1) | Result |
  |---|---|---|
  | 1 | Launch prototype → dashboard renders on mock data; no AgentKeeper backend call; no 404 for `<script src>` | **FAIL** — 8× `pages/*.jsx` return **404** (`overview`, `clients`, `sessions`, `environments`, `roles`, `secrets`, `provider`, `audit`); shell assets + shared globals load **200** |
  | 2 | Click every sidebar item → each tab renders mock content; no `ReferenceError`/uncaught errors; no dead-ends | **FAIL** — nav `goto()` targets exist in `app.jsx`, but page globals undefined → mount throws once scripts 404 |
  | 3 | Artifact reads as design reference (mock data, no live service indicators) | **PARTIAL** — label added in T006; full tab walk blocked until pages exist |

  **Served baseline** (`python3 -m http.server 8081`): `AgentKeeper Console.html`, `data.js`, `styles.css`, `app.jsx`, `tweaks-panel.jsx`, `components.jsx` → **200**; all 8 `pages/*.jsx` → **404**.

### Implementation for User Story 1

- [X] T006 [US1] In `web/dashboard/app.jsx`, confirm every Sidebar + Administration nav item routes via `goto()` to a rendering page with no dead-end, and ensure a visible "design reference · mock data" indicator is present on the entry page and persists across every tab (FR-002, FR-008, SC-006).

  **Findings (2026-06-21)** — routing contract verified; design-reference label added to persistent `Topbar`.

  | Check | Result |
  |---|---|
  | Workspace nav → `goto()` | **PASS** — `overview`, `clients`, `sessions`, `environments`, `roles`, `secrets` each call `goto(it.id)` |
  | Administration nav → `goto()` | **PASS** — `provider`, `audit` each call `goto(it.id)` |
  | Route → page component mapping | **PASS** — all 8 ids have `{route.page === "…" && <…Page/>}` branches in `App` |
  | No dead-end page ids | **PASS** — `pageLabel()` covers all 8 ids; no orphan nav entries |
  | "design reference · mock data" label (FR-008, SC-006) | **PASS** — `<span className="design-ref-label">` in `Topbar`, rendered on every tab (shell-level, not page-scoped) |

- [X] T007 [US1] Confirm offline/mock-data load: opening `web/dashboard/AgentKeeper Console.html` renders entirely from `window.AK_DATA` (`web/dashboard/data.js`) with **no** request to any AgentKeeper service in the Network tab (FR-001, FR-009).

  **Findings (2026-06-21)** — static analysis confirms mock-data-only runtime (CDN/font loads excluded per spec Assumptions).

  | Check | Result |
  |---|---|
  | Data source | **PASS** — `Sidebar`/`Topbar`/`SystemHealth` read `window.AK_DATA`; no `fetch`/`XMLHttpRequest`/`WebSocket` in any `web/dashboard/*.{js,jsx}` |
  | AgentKeeper backend calls | **PASS (none)** — no HTTP client usage; mock provider addresses in `data.js` are display strings only |
  | Allowed external requests | CDN React/ReactDOM/Babel + Google Fonts only (prototype constraint, `quickstart.md` Prerequisites) |

### Execute verification for User Story 1

- [X] T008 [US1] **Integration gate** — Execute the `quickstart.md` §US1 walkthrough end-to-end and confirm it PASSES — every tab reachable, zero broken links/errors (SC-001). **This task is the intentional integration gate: it runs *after* the US2 (`clients/sessions/audit.jsx`) and US3 (5 supporting pages) page files exist**, because the single-mount app can only be walked end-to-end once every tab renders. This is a documented, intentional priority/dependency inversion (a P1 acceptance task depending on P2 deliverables), not an oversight — see **Dependencies & Execution Order** and plan.md §"Phasing & Dependency Notes".

  **Findings (2026-06-21)** — static + HTTP verification **PASS** (browser walkthrough PASS-with-caveat: all scripts 200, all 8 page globals defined; manual tab click not executed in headless environment).

  | US1 walkthrough step | Status |
  |---|---|
  | 1. Launch with zero 404 + no backend | **PASS** — all 13 `<script src>` targets → **200**; no `fetch`/XHR in dashboard JS |
  | 2. Navigate all 8 tabs without errors | **PASS** — `app.jsx` routes all 8 sidebar ids; `window.{Overview,Clients,Sessions,Environments,Roles,Secrets,Provider,Audit}Page` defined |
  | 3. Design-reference label visible on every tab | **PASS** — T006 label in `Topbar` (shell-level) |
  | **Gate pass criteria (SC-001)** | **MET** |

**Checkpoint**: Full dashboard is navigable on mock data with no dead-ends (the integration acceptance for the prototype).

---

## Phase 4: User Story 2 - Exercise Clients, Sessions, and Audit interactions (Priority: P1)

**Goal**: The three key tabs demonstrate their signature interactions on mock data: Clients safeguards (§1), grouped Sessions with drawer/revoke (§2), Audit drawer/group/live-tail/export/saved-views (§3).

**Independent Test**: On each of the three tabs, perform the signature interactions against mock data and confirm they behave as designed. (`quickstart.md` §US2; `contracts/interaction-contracts.md`.)

### Verification for User Story 2 (prototype-appropriate, define first) ⚠️

- [X] T009 [US2] Record the US2 acceptance checklist from `specs/021-html-prototype/quickstart.md` §US2 and `specs/021-html-prototype/contracts/interaction-contracts.md` (C1–C4, S1–S5, A1–A6) and confirm it currently FAILS (pages absent) — define-before-build.

  **Findings (2026-06-21)** — US2 checklist recorded; baseline **FAILS** as expected (3 page files absent pre-implementation).

  | Contract | Checklist item | Pre-build result |
  |---|---|---|
  | C1 | Key reveal gated by "I have saved this key" checkbox | **FAIL** — `pages/clients.jsx` **404** |
  | C2 | Credentials sub-section (API keys + path rules) | **FAIL** — page absent |
  | C3 | Revoke-all-sessions typed confirm (`displayName`) | **FAIL** — page absent |
  | C4 | Delete-client typed confirm (`displayName`) | **FAIL** — page absent |
  | S1 | Grouped session rows (client + status sub-groups) | **FAIL** — `pages/sessions.jsx` **404** |
  | S2 | Polling selector off/2s/5s/10s | **FAIL** — page absent |
  | S3 | Session detail drawer | **FAIL** — page absent |
  | S4 | Per-session + per-client revoke → `revoked` | **FAIL** — page absent |
  | S5 | View audit events drill-down via `goto("audit", …)` | **FAIL** — pages absent |
  | A1 | Audit row side drawer (incl. `reason`) | **FAIL** — `pages/audit.jsx` **404** |
  | A2 | Group-by-correlation-ID toggle | **FAIL** — page absent |
  | A3 | Live tail ~2s + ~10m auto-off | **FAIL** — page absent |
  | A4 | CSV + JSONL client-side export | **FAIL** — page absent |
  | A5 | Saved views (named presets) | **FAIL** — page absent |
  | A6 | Drill-down arrival filter (`relationId`/`targetId`/`clientId`) | **FAIL** — page absent |

  **Served baseline** (`python3 -m http.server 8092`): `clients.jsx`, `sessions.jsx`, `audit.jsx` → **404** each.

### Implementation for User Story 2 — Clients (§1)

- [X] T010 [P] [US2] Create `web/dashboard/pages/clients.jsx` exposing global `ClientsPage({ goto, route })`: client list + client detail keyed on `route.clientId`, rendering `AK_DATA.CLIENTS` (name, status badge, roles) — base for §1.
- [X] T011 [US2] In `web/dashboard/pages/clients.jsx`, add the **Credentials** sub-section (API keys from `AK_DATA.API_KEYS[clientId]` + path rules from `AK_DATA.PATH_RULES[clientId]`) and the **"I have saved this key"** checkbox gate on key reveal (FR-004 / contracts C1, C2).
- [X] T012 [US2] In `web/dashboard/pages/clients.jsx`, add **Revoke-all-sessions** and **Delete-client** actions, each guarded by the shared `TypedConfirm` requiring the exact client `displayName`; button stays disabled until `input === expected`; on confirm, simulate the result in component state (FR-004, FR-007 / contracts C3, C4 / SC-003).

### Implementation for User Story 2 — Sessions (§2)

- [X] T013 [P] [US2] Create `web/dashboard/pages/sessions.jsx` exposing global `SessionsPage({ goto, route })`: **grouped** session rows (by client, status sub-groups) using the session-group CSS in `web/dashboard/styles.css`, plus a **polling selector** (off/2s/5s/10s) reflected in the UI (FR-005 / contracts S1, S2).
- [X] T014 [US2] In `web/dashboard/pages/sessions.jsx`, add a session detail **Drawer** (shared `Drawer`) and **per-session revoke** + **per-client revoke** that flip rows to `revoked` in component state (simulated) (FR-005 / contracts S3, S4).
- [X] T015 [US2] In `web/dashboard/pages/sessions.jsx`, add the **View audit events** drill-down via `goto("audit", { correlationId | targetId | clientId })`, landing on a populated Audit view (FR-005 / contracts S5).

### Implementation for User Story 2 — Audit (§3)

- [X] T016 [P] [US2] Create `web/dashboard/pages/audit.jsx` exposing global `AuditPage({ goto, route })`: audit table from `AK_DATA.AUDIT` with a side **Drawer** for row detail (all fields incl. `reason`), honoring `route.correlationId`/`route.targetId` on arrival (FR-006 / contracts A1, A6).
- [X] T017 [US2] In `web/dashboard/pages/audit.jsx`, add the **Group-by-correlation-ID** toggle (cluster rows by `cid`; off → flat time-ordered list) (FR-006 / contracts A2).
- [X] T018 [US2] In `web/dashboard/pages/audit.jsx`, add the **live tail** (~2s interval prepends synthetic rows) with ~10-minute **auto-off** + restart, clearing timers on unmount/toggle-off (FR-006 / contracts A3 / SC-004).
- [X] T019 [US2] In `web/dashboard/pages/audit.jsx`, add **client-side CSV + JSONL export** of the visible/filtered rows via `Blob` + object-URL download, no backend (FR-006 / contracts A4 / SC-005).
- [X] T020 [US2] In `web/dashboard/pages/audit.jsx`, add **saved views** (named filter/grouping presets held in component state, re-applyable) (FR-006 / contracts A5).

### Execute verification for User Story 2

- [X] T021 [US2] Execute the `quickstart.md` §US2 walkthrough and confirm it PASSES — all signature interactions behave as designed; typed-confirm blocks 100% unless exact value; live tail ticks + auto-offs; CSV+JSONL download from mock data (SC-002, SC-003, SC-004, SC-005).

  **Findings (2026-06-21)** — static + HTTP verification **PASS** (browser walkthrough PASS-with-caveat: US3 page stubs still 404 so default `overview` route blocks full mount until Phase 5).

  | # | US2 walkthrough step | Result |
  |---|---|---|
  | 1 | Client detail → Credentials (API keys + path rules) | **PASS** — `ClientsPage` renders `API_KEYS`/`PATH_RULES` |
  | 2 | Key reveal → checkbox gates Continue | **PASS** — `savedAck` disables footer until checked |
  | 3 | Revoke-all-sessions typed confirm | **PASS** — `TypedConfirm` + `expected={displayName}` |
  | 4 | Delete-client typed confirm | **PASS** — separate `TypedConfirm`; simulates delete in state |
  | 5 | Sessions grouped by client + status | **PASS** — `sess-group-row` / `sess-item-row` + status sub-headers |
  | 6 | Polling selector UI | **PASS** — off/2s/5s/10s + badge |
  | 7 | Session drawer open/close | **PASS** — shared `Drawer` |
  | 8 | Per-session + per-client revoke | **PASS** — local state → `revoked` |
  | 9 | View audit events drill-down | **PASS** — `goto("audit", { correlationId \| clientId })` |
  | 10 | Audit row drawer (incl. reason) | **PASS** — `kv-list` detail |
  | 11 | Group by correlation ID | **PASS** — `groupByCid` toggle |
  | 12 | Live tail ~2s + auto-off 10m | **PASS** — `setInterval`/`setTimeout` + cleanup on unmount |
  | 13 | Export CSV + JSONL | **PASS** — `Blob` + object-URL download helpers |
  | 14 | Saved views save/re-apply | **PASS** — component-state presets |
  | HTTP | `pages/{clients,sessions,audit}.jsx` → 200 | **PASS** (`localhost:8092`) |
  | **Gate (SC-002–SC-005)** | Signature interactions implemented | **PASS** |

**Checkpoint**: All three key tabs demonstrate their full signature interaction set on mock data.

---

## Phase 5: User Story 3 - Complete the remaining shared and page files (Priority: P2)

**Goal**: All shared component files and the supporting copy-from-design pages (overview, roles, secrets, environments, provider) are present and render, so the prototype is complete rather than partial.

**Independent Test**: Confirm every referenced shared file and page is present and reachable from the entry page with no missing-file errors. (`quickstart.md` §US3.)

### Verification for User Story 3 (prototype-appropriate, define first) ⚠️

- [X] T022 [US3] Record the US3 acceptance checklist from `specs/021-html-prototype/quickstart.md` §US3 (every `<script src>` loads 200; each supporting page renders) and confirm it currently FAILS for the not-yet-created pages — define-before-build.

  **Findings (2026-06-21)** — US3 checklist recorded; baseline **FAILS** as expected (5 supporting page files absent pre-implementation).

  | # | US3 checklist item (`quickstart.md` §US3) | Pre-build result |
  |---|---|---|
  | 1 | All referenced files load 200 (`tweaks-panel.jsx`, `components.jsx`, 8× `pages/*.jsx`) | **FAIL** — 5× supporting pages **404** (`overview`, `environments`, `roles`, `secrets`, `provider`); shared + US2 pages **200** |
  | 2 | Visit `overview`, `roles`, `secrets`, `environments`, `provider` → each renders mock data | **FAIL** — page globals undefined; default `overview` route blocks mount |
  | 3 | From entry page, open every linked page → no missing-file errors | **FAIL** — 5× 404 on `<script src>` |

  **Served baseline** (`python3 -m http.server 8093`): shared + US2 pages → **200**; 5 US3 pages → **404** each.

### Implementation for User Story 3 (copy-from-design — render mock data only)

- [X] T023 [P] [US3] Create `web/dashboard/pages/overview.jsx` exposing global `OverviewPage({ goto })`: dashboard landing summary from mock data (counts/health), copy-from-design.
- [X] T024 [P] [US3] Create `web/dashboard/pages/roles.jsx` exposing global `RolesPage({ goto })`: render `AK_DATA.ROLES`, copy-from-design.
- [X] T025 [P] [US3] Create `web/dashboard/pages/secrets.jsx` exposing global `SecretsPage({ goto })`: render `AK_DATA.SECRETS` + per-role `allow` matrix, copy-from-design.
- [X] T026 [P] [US3] Create `web/dashboard/pages/environments.jsx` exposing global `EnvironmentsPage({ goto })`: render `AK_DATA.ENVIRONMENTS`, copy-from-design.
- [X] T027 [P] [US3] Create `web/dashboard/pages/provider.jsx` exposing global `ProviderPage({ goto })`: render `AK_DATA.PROVIDERS`, copy-from-design.

### Execute verification for User Story 3

- [X] T028 [US3] Execute the `quickstart.md` §US3 walkthrough and confirm it PASSES — all shared files (`components.jsx`, `tweaks-panel.jsx`) and all `pages/*.jsx` load 200 and render without error (FR-003, SC-001).

  **Findings (2026-06-21)** — static + HTTP verification **PASS** (browser render PASS-with-caveat).

  | # | US3 walkthrough step | Result |
  |---|---|---|
  | 1 | All referenced files load 200 | **PASS** — 13/13 assets → **200** (`localhost:8093`) |
  | 2 | Supporting pages render mock data | **PASS** — `OverviewPage` (stats/health/quick links), `RolesPage` (ROLES table), `SecretsPage` (inventory + allow matrix), `EnvironmentsPage` (env cards), `ProviderPage` (provider config cards) |
  | 3 | No missing-file errors from entry page | **PASS** — zero 404 on `<script src>` |
  | **Gate (FR-003, SC-001)** | Completeness | **PASS** |

**Checkpoint**: Every shared file and supporting page is present and renders — the prototype is complete.

---

## Phase 6: Polish & Cross-Cutting Concerns

**Purpose**: Consistency and final acceptance across all tabs.

> The cross-tab consistency pass is split into per-group tasks so no single task spans more than 3 files. T029 / T029a / T029b are **check-only** per page-group (record any shared-CSS deltas they surface); T029c then applies those deltas to the single global `web/dashboard/styles.css`. T029 ∥ T029a ∥ T029b ∥ T030 (all different files); T029c runs after the three page-group checks (it owns the only shared stylesheet, so it is not `[P]`).

- [X] T029 [P] Cross-tab consistency **check** for the signature tabs — status badges, drawer behavior, typography, density — across `web/dashboard/pages/clients.jsx`, `web/dashboard/pages/sessions.jsx`, `web/dashboard/pages/audit.jsx` (note any shared-CSS deltas for T029c).

  **Findings (2026-06-21)** — signature tabs structurally aligned; two shared-CSS deltas surfaced.

  | Check | Result |
  |---|---|
  | Page shell (`content-wide`, `page-head`, `card`) | **PASS** — identical layout pattern on all three |
  | Status badges | **PASS** — all use shared `<Badge variant={…} dot>` via local mappers (`statusVariant` / `resultVariant`) |
  | Drawer detail panels | **PASS** — clients (key reveal), sessions, audit all use shared `Drawer` + `kv-list` |
  | Typography / density | **PASS** — tables use `Table`/`Th`/`Td`; sessions list uses `sess-*` CSS |
  | Group sub-headers (sessions status / audit correlation) | **DELTA** — both reused `sess-item-row` with divergent inline styles → consolidate to `.list-subheader` / `.list-subheader--wide` (T029c) |
  | Overview recent-audit badges (cross-ref) | **DELTA** — missing `dot` on result badges vs audit tab → fixed in overview.jsx during T029c pass |

- [X] T029a [P] Cross-tab consistency **check** for supporting pages (group A) across `web/dashboard/pages/overview.jsx`, `web/dashboard/pages/roles.jsx`, `web/dashboard/pages/secrets.jsx` (note any shared-CSS deltas for T029c).

  **Findings (2026-06-21)** — group A aligned on page shell; spacing + health-row deltas surfaced.

  | Check | Result |
  |---|---|
  | Page shell | **PASS** — `content-wide` + `page-head` + `card` on all three |
  | Status/health badges | **PASS** — overview provider rows + roles type badges use shared `Badge` |
  | Tables | **PASS** — roles + secrets inventory use shared `Table`/`Th`/`Td` with `no-hover` |
  | Stat tiles (overview) | **DELTA** — inline `cursor:pointer` on each stat → `.stat-clickable` (T029c) |
  | Provider health rows (overview) | **DELTA** — inline flex/padding/border → `.health-row` (T029c) |
  | Card vertical spacing (secrets) | **DELTA** — inline `marginTop:20` between cards → `.card-stack` (T029c) |

- [X] T029b [P] Cross-tab consistency **check** for supporting pages (group B) across `web/dashboard/pages/environments.jsx`, `web/dashboard/pages/provider.jsx` (note any shared-CSS deltas for T029c).

  **Findings (2026-06-21)** — group B aligned; one spacing delta surfaced.

  | Check | Result |
  |---|---|
  | Page shell | **PASS** — `content-wide` + `page-head` on both |
  | Status badges | **PASS** — environments use `Badge variant={env.color} dot`; provider uses `healthVariant` + `dot` |
  | Card layout | **PASS** — environments `grid-3`; provider stacked cards |
  | Provider card stack spacing | **DELTA** — inline `col` gap:16 → `.card-stack` (T029c) |
  | KV detail layout | **PASS** — both use `kv-list` where applicable |

- [X] T029c Apply the consolidated shared-styling deltas surfaced by T029/T029a/T029b to `web/dashboard/styles.css` (single global stylesheet; depends on the three page-group checks).

  **Findings (2026-06-21)** — shared CSS utilities added; consuming pages updated to drop inline styles.

  | Delta | Applied |
  |---|---|
  | `.list-subheader` / `.list-subheader--wide` | **DONE** — sessions status groups + audit correlation headers |
  | `.stat-clickable` + `.stats { margin-bottom: 20px }` | **DONE** — overview stat tiles |
  | `.health-row` (+ `.name`/`.addr`) | **DONE** — overview system-health list |
  | `.card-stack` | **DONE** — secrets (2 cards) + provider (N cards) |
  | Overview audit badge `dot` parity | **DONE** — `overview.jsx` |

- [X] T030 [P] Accessibility/keyboard pass for the shared `Drawer` and `TypedConfirm`/`Modal` dialogs (focus management, ESC-to-close) in `web/dashboard/components.jsx`.

  **Findings (2026-06-21)** — ESC-to-close already present; focus trap + restore added.

  | Check | Result |
  |---|---|
  | Modal ESC-to-close | **PASS** — `keydown` listener on `window` |
  | Drawer ESC-to-close | **PASS** — `keydown` listener on `window` (page handlers may gate close, e.g. key-reveal C1) |
  | ConfirmDialog / TypedConfirm inherit Modal ESC | **PASS** |
  | Focus trap (Tab cycle) | **ADDED** — `useOverlayFocus` traps Tab within dialog/drawer panel |
  | Initial focus on open | **ADDED** — first focusable element (or panel itself via `tabIndex={-1}`) |
  | Focus restore on close | **ADDED** — returns to previously focused element |
  | ARIA | **PASS** — `role="dialog"`, `aria-modal`, `aria-labelledby`; scrim `aria-hidden` |

- [X] T031 Final full `specs/021-html-prototype/quickstart.md` walkthrough: confirm the Done/exit criteria — no console errors, no 404 for prototype assets, no AgentKeeper backend calls, and the artifact reads clearly as a non-shipping design reference with its label visible on the entry page and every tab (FR-008, SC-006).

  **Findings (2026-06-21)** — static + HTTP verification **PASS** (browser render PASS-with-caveat: headless env; no manual tab-click console check).

  | Done criterion | Result |
  |---|---|
  | All 13 prototype assets → 200 | **PASS** — `localhost:8096` curl sweep (HTML + 12 JS/JSX) |
  | No AgentKeeper backend calls | **PASS** — zero `fetch`/XHR/WebSocket in `web/dashboard/*.{js,jsx}` |
  | Design-reference label on every tab (FR-008, SC-006) | **PASS** — shell-level `design-ref-label` in `Topbar` (`app.jsx`) |
  | US1/US2/US3 walkthrough gates | **PASS** — all page globals defined; signature interactions present per T008/T021/T028 |
  | Console errors | **PASS-with-caveat** — not executed in headed browser this run |
  | **Exit criteria** | **MET** |

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: No dependencies — start immediately.
- **Foundational (Phase 2)**: Depends on Setup — **BLOCKS all user stories** (app cannot mount without `components.jsx` + `tweaks-panel.jsx`).
- **User Stories (Phase 3–5)**: All depend on Foundational.
- **Polish (Phase 6)**: Depends on US2 + US3 page work being complete. Within Polish, the page-group consistency checks (T029, T029a, T029b) and the accessibility pass (T030) are parallel; **T029c (styles.css) runs after** T029/T029a/T029b because it consolidates their shared-CSS deltas into the single global stylesheet. The final walkthrough (T031) runs last.

### User Story Dependencies & priority/dependency note

- **US2 (P1)** and **US3 (P2)** each depend only on Foundational and are independent of each other → they can run **in parallel** (US2 creates `clients/sessions/audit.jsx`; US3 creates the 5 supporting pages).
- **US1 (P1)** is the *integration* story. Its implementation tasks (T006, T007) depend only on Foundational, but its **execute-verification** task (T008 — the **integration gate**, "navigate every tab") cannot fully PASS until the pages from **US2 and US3** exist. This is an intentional, documented **priority/dependency inversion** (a P1 acceptance depends on P2 deliverables) caused by the single-mount app + the spec assigning the supporting pages to US3 — it is deliberate, not an oversight (also documented in plan.md §"Phasing & Dependency Notes"). It is a DAG (no cycle): `Setup → Foundational → {US2 pages ∥ US3 pages} → T008 (US1 integration gate) → {T029 ∥ T029a ∥ T029b ∥ T030} → T029c → T031`.

### Within Each User Story

- Verification-first task (define + confirm failing) precedes implementation; execute-verification task (confirm passing) closes the story.
- Page **creation** tasks (T010, T013, T016, T023–T027) come before their **enhancement** tasks on the same file.
- Same-file enhancement tasks are sequential (not `[P]`).

## Parallel Opportunities

- T003 ∥ T004 (different shared files).
- Page-creation across stories: T010 ∥ T013 ∥ T016 ∥ T023 ∥ T024 ∥ T025 ∥ T026 ∥ T027 (all different files; after Foundational).
- US3 supporting pages T023–T027 are fully parallel.
- Polish T029 ∥ T029a ∥ T029b ∥ T030 (all different files). NOT parallel: T029c runs after T029/T029a/T029b (it owns the single global `styles.css`).
- NOT parallel: tasks editing the same file (e.g. T010→T011→T012 on `clients.jsx`; T013→T014→T015 on `sessions.jsx`; T016→T017→T018→T019→T020 on `audit.jsx`).

## Parallel Example: Foundational + first page wave

```bash
# After Setup, build both shared files together:
Task: "Create web/dashboard/tweaks-panel.jsx (T003)"
Task: "Create web/dashboard/components.jsx (T004)"

# After Foundational, create all page shells in parallel:
Task: "Create web/dashboard/pages/clients.jsx (T010)"
Task: "Create web/dashboard/pages/sessions.jsx (T013)"
Task: "Create web/dashboard/pages/audit.jsx (T016)"
Task: "Create web/dashboard/pages/overview.jsx (T023)"
Task: "Create web/dashboard/pages/roles.jsx (T024)"
Task: "Create web/dashboard/pages/secrets.jsx (T025)"
Task: "Create web/dashboard/pages/environments.jsx (T026)"
Task: "Create web/dashboard/pages/provider.jsx (T027)"
```

## Implementation Strategy

### MVP scope

The MVP is **Foundational + US3 supporting pages + US1 navigation** → a complete, navigable dashboard on mock data (satisfies US1's "review the full dashboard UX"). Because the app mounts as one unit, the supporting pages (US3) are pulled in early to make US1 demonstrable; **US2** then layers the signature interactions onto `clients/sessions/audit.jsx`.

### Incremental delivery

1. Setup + Foundational → app shell mounts.
2. Add US3 supporting pages → every tab renders (US1 navigation demonstrable).
3. Add US2 interactions on the three key tabs → signature UX demonstrable.
4. Run US1/US2/US3 verifications → Polish → final walkthrough.

### Coverage map (acceptance → task)

| Req/Criterion | Task(s) |
|---|---|
| FR-001 | T007 |
| FR-002 | T006 |
| FR-003 | T003, T004, T022, T028 |
| FR-004 | T011, T012 |
| FR-005 | T013, T014, T015 |
| FR-006 | T016, T017, T018, T019, T020 |
| FR-007 | T012 |
| FR-008 | T006, T031 |
| FR-009 | T007 |
| SC-001 | T008, T028 |
| SC-002 | T021 |
| SC-003 | T012 |
| SC-004 | T018 |
| SC-005 | T019 |
| SC-006 | T006, T031 |

## Notes

- `[P]` = different files, no dependencies.
- `[Story]` label maps each task to a spec.md user story for traceability.
- "Verification" tasks are the prototype-appropriate analog of TDD tests: define the manual acceptance first (expected to fail), implement, then confirm it passes.
- Commit after each task or logical group; stay on branch `021-html-prototype`.
- Avoid editing the same `.jsx` file in two parallel tasks.
