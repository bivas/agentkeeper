# Contract: Components & Globals

**Feature**: `021-html-prototype` | **Date**: 2026-06-21

The prototype's "interface contract" is the set of **global names** the entry page wires together via ordered `<script>` tags, plus the **props** each page/component receives. New files MUST satisfy these names exactly or `app.jsx` throws at render (research D2). Names below are taken verbatim from the existing `app.jsx` `/* global … */` header and JSX usage.

## Load order contract (`AgentKeeper Console.html`)

```text
react / react-dom / @babel-standalone (CDN)   → React, ReactDOM globals
data.js                                        → window.AK_DATA
tweaks-panel.jsx                               → TweaksPanel, useTweaks, TweakSection, TweakRadio, TweakColor, TweakToggle
components.jsx                                  → I, SystemHealth, (+ shared UI primitives)
pages/overview.jsx                             → OverviewPage
pages/clients.jsx                              → ClientsPage
pages/sessions.jsx                             → SessionsPage
pages/environments.jsx                         → EnvironmentsPage
pages/roles.jsx                                → RolesPage
pages/secrets.jsx                              → SecretsPage
pages/provider.jsx                             → ProviderPage
pages/audit.jsx                                → AuditPage
app.jsx                                         → App (mounts to #root)
```

A consumer file MUST appear **after** every global it references. Any new shared helper used by a page MUST be defined in `components.jsx` (or `tweaks-panel.jsx`) since those load first.

## Router contract (provided by `app.jsx`)

- `route`: `{ page, clientId?, tab?, correlationId?, targetId? }` — current view + params.
- `goto(page, extra = {})`: navigate; merges `extra` into the route. Pages MUST use `goto(...)` for all navigation so no link dead-ends (FR-002).
- `pageLabel(page)`: maps page id → human label (breadcrumbs).

## Shared globals — `tweaks-panel.jsx`

| Global | Kind | Contract |
|---|---|---|
| `useTweaks(defaults)` | hook | returns `[tweaks, setTweak]`; `setTweak(key, value)` updates one key. |
| `TweaksPanel` | component | props: `{ title, children }`; floating settings panel. |
| `TweakSection` | component | props: `{ label, children }`. |
| `TweakRadio` | component | props: `{ label, value, onChange, options: string[] }`. |
| `TweakColor` | component | props: `{ label, value, onChange, options: string[] }`. |
| `TweakToggle` | component | props: `{ label, value, onChange }`. |

## Shared globals — `components.jsx`

| Global | Kind | Contract |
|---|---|---|
| `I` | object | icon map; MUST include at least the keys used in `app.jsx`: `dashboard, users, bolt, globe, shield, key, database, scroll, caret, cog, search, bell, external`. Values are inline SVG/JSX. |
| `SystemHealth` | component | no required props; renders provider health summary from `AK_DATA.PROVIDERS`. |
| Shared UI primitives | components | Provide the reusable pieces the pages rely on, e.g. status `Badge`, `Drawer` (side panel used by sessions §2 + audit §3), `Modal`/`ConfirmDialog`, `TypedConfirm` input, table primitives. Exact set is an implementation detail, but the drawer + typed-confirm primitives are REQUIRED because styles.css already ships their CSS and FR-004/FR-005/FR-006 depend on them. |

## Page component contracts

Every page is a global function component. Props it may receive from `app.jsx`:

| Page (global) | Props | Contract |
|---|---|---|
| `OverviewPage` | `{ goto }` | Render dashboard summary from mock data; links use `goto`. |
| `ClientsPage` | `{ goto, route }` | List + client detail (via `route.clientId`); §1 interactions (see interaction-contracts.md). |
| `SessionsPage` | `{ goto, route }` | Grouped sessions + §2 interactions; drawer; drill-down via `goto("audit", {...})`. |
| `EnvironmentsPage` | `{ goto }` | Render `AK_DATA.ENVIRONMENTS`. |
| `RolesPage` | `{ goto }` | Render `AK_DATA.ROLES`. |
| `SecretsPage` | `{ goto }` | Render `AK_DATA.SECRETS` + per-role allow matrix. |
| `ProviderPage` | `{ goto }` | Render `AK_DATA.PROVIDERS`. |
| `AuditPage` | `{ goto, route }` | Audit log + §3 interactions; honors `route.correlationId`/`route.targetId` when arriving from a drill-down. |

## Acceptance (this contract)

- [ ] All 14 globals above resolve at load (no `ReferenceError`) — covers FR-002, FR-003.
- [ ] Opening `AgentKeeper Console.html` produces no missing-file (404) for any `<script src>` — covers FR-003, SC-001.
- [ ] Every sidebar item in `app.jsx` routes to a rendering page (no dead-end) — covers FR-002, SC-001.
