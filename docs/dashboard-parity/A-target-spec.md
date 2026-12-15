# AgentKeeper Dashboard — Target Specification (from `examples/mockup/`)

> **Scope of this document.** This is the authoritative "source of truth" for what the
> real dashboard (`web/dashboard/`) must look and behave like, derived **exclusively**
> from the static mockup at `examples/mockup/`. It does not consider the current
> frontend implementation or the backend APIs — those are covered by sibling reports.
> Every screenshot referenced below was captured directly from the running mockup
> (`examples/mockup/AgentKeeper Console.html`, a client-side React 18 SPA loaded via
> Babel-standalone) at viewport 1440×900.

## 0. How the mockup is built (context for parity work)

- **Entry point:** `AgentKeeper Console.html` loads React 18 + ReactDOM 18 (UMD) + Babel
  standalone from unpkg, then loads, in order: `data.js` → `tweaks-panel.jsx` →
  `components.jsx` → `pages/overview.jsx` → `pages/clients.jsx` →
  `pages/environments.jsx` → `pages/roles.jsx` → `pages/secrets.jsx` →
  `pages/provider.jsx` → `pages/audit.jsx` → `app.jsx`. Every page/component file
  attaches its top-level component(s) onto `window` (e.g. `window.OverviewPage =
  OverviewPage`) — there are no ES module imports/exports.
- **Data source:** all data comes from a single global `window.AK_DATA` object built by
  `data.js` (an IIFE). There is no network I/O in the mockup — everything is
  synchronous, in-memory, fake data.
- **Routing:** state-based, not URL-based. `App` holds `route = { page, clientId?, tab? }`
  in `useState` and a `goto(page, extra)` setter passed down through props. There is no
  browser history, no deep-linking, no back button support. **The real dashboard should
  decide whether to keep this pattern or move to real URL routing (e.g. React Router)
  — this is a known gap the other analysis agents should flag.**
- **Styling:** a single `styles.css` using CSS custom properties (design tokens) scoped
  to `:root`, overridden by `[data-theme="dark"]` and `[data-density="compact"]`
  attribute selectors on `<html>`. Fonts: Inter (sans) + JetBrains Mono (mono), loaded
  from Google Fonts.
- **Tweaks panel:** a special floating dev-tool panel (`tweaks-panel.jsx`) is included
  but is **only opened by a `postMessage` protocol** (`__activate_edit_mode`) intended
  for an external host/editor tool — there is no visible in-app button/shortcut that
  opens it. In a real product this control surface should be redesigned as a normal
  in-app "Appearance" settings affordance (see §2.4).

---

## 1. Global technology & design tokens

### 1.1 Design tokens (`styles.css`)

All colors are defined in OKLCH and swapped wholesale between light/dark via
`[data-theme]`:

| Token | Light | Dark | Purpose |
|---|---|---|---|
| `--bg` | `oklch(0.985 0.003 240)` | `oklch(0.17 0.008 250)` | page background |
| `--surface` / `-2` / `-3` | near-white, graduating | near-black, graduating | cards, table headers, chips |
| `--border` / `--border-strong` | light gray | dark gray | dividers, input borders |
| `--text` / `-2` / `-3` / `-faint` | near-black graduating to gray | near-white graduating to gray | text hierarchy |
| `--accent` / `-soft` / `-strong` / `-fg` | teal `oklch(0.58 0.12 200)` (default) | brighter teal | primary actions, active states |
| `--ok` / `--warn` / `--danger` / `--info` (+ `-soft` variants) | green / amber / red / blue | brighter equivalents | status semantics |
| `--row-h` | `40px` (comfy) / `32px` (compact) | table row height |
| `--gap` | `16px` (comfy) / `12px` (compact) | grid/flex gap |
| `--radius` / `--radius-sm` | `8px` / `6px` | border radius |
| `--font-sans` | Inter | body font |
| `--font-mono` | JetBrains Mono | code/uuid/path font |

The **accent color is user-selectable** among 4 presets (teal `#1aa7b3`, blue `#5b8def`,
violet `#9b7dff`, amber/orange `#e8744f`), each mapped to an OKLCH triple
(`accent`/`accent-strong`/`accent-soft`) applied as inline CSS custom properties on
`<html>`.

### 1.2 App shell layout

```
┌─────────────┬──────────────────────────────────────────────┐
│             │  Topbar (52px): crumbs · health · search · 🔔 │
│  Sidebar    ├──────────────────────────────────────────────┤
│  (232px)    │  Content (scrollable, 20/24px pad, max        │
│             │  1240px centered "content-wide")               │
│             │                                                │
└─────────────┴──────────────────────────────────────────────┘
```

- CSS grid `.app { grid-template-columns: 232px 1fr; height: 100vh; overflow: hidden; }`
  — sidebar and topbar are fixed; only `.content` scrolls.
- `data-screen-label` attribute set on the root `.app` div to the current page's label
  (used by external tooling, not visual).

---

## 2. Global shell components

### 2.1 Sidebar (`Sidebar` in `app.jsx`)

Screenshots: [light](screenshots/01-overview-light.png) · [dark](screenshots/02-overview-dark.png)

Top to bottom:
1. **Brand header** — 26×26 gradient-teal rounded-square mark with letter "A", plus
   brand text "AgentKeeper" with small caps subtitle "SECRETS BROKER".
2. **Environment/workspace pill** (`.env-pill`) — clickable row with a small green
   status dot, workspace name **"paperclip-co"**, current-env label **"prod"**
   (uppercase, right-aligned), and a caret icon (▾) implying a dropdown (no dropdown
   behavior implemented in the mockup — visual only).
3. **Nav section "WORKSPACE"** — 5 items, each an icon + label + optional numeric count
   badge (mono, right-aligned pill):
   - **Overview** (dashboard icon) — no count
   - **Clients** (users icon) — count = number of `CLIENTS` with `status === "active"`
   - **Environments** (globe icon) — count = `ENVIRONMENTS.length`
   - **Roles** (shield icon) — count = `ROLES.length`
   - **Secrets** (key icon) — count = `SECRETS.length`
4. **Nav section "ADMINISTRATION"** — 2 items:
   - **Providers** (database icon) — count = `PROVIDERS.length`
   - **Audit log** (scroll icon) — no count
5. **Active state**: the current page's nav `<a>` gets `.active` (soft accent
   background + accent-strong text).
6. **Sidebar footer** — user avatar (gradient circle "NB" initials), name **"Noa
   Ben-David"**, email **"noa@paperclip.co"**, and a settings gear icon-button
   (non-functional in mockup).

Clicking a nav item calls `goto(id)`, replacing the whole route (drops `clientId`/`tab`).

### 2.2 Topbar (`Topbar` in `app.jsx`)

- **Breadcrumbs** (left): single crumb = current page label (e.g. "Overview"), or two
  crumbs when inside client detail: `Clients / <client displayName>`. Only the last
  crumb is styled "here" (bold/dark); no crumb is clickable in the topbar itself (the
  clickable "Clients" breadcrumb lives inside the page body, not the topbar, for the
  client-detail view — see §3.2).
- **Spacer** pushes remaining controls right.
- **`SystemHealth`** pill (see §2.3).
- **Search box** (`.search`, 280px wide) — magnifier icon, placeholder **"Search
  clients, secrets, audit events…"**, and a `⌘K` keyboard-shortcut hint chip. Not wired
  to any behavior in the mockup (no dropdown/results).
- **Notification bell** icon-button (title "Notifications") — non-functional.
- **External/help** icon-button (title "Help") — non-functional.

### 2.3 System health indicator (`SystemHealth` in `components.jsx`)

A quiet pill button in the topbar that aggregates provider health:
- Computes `issues[]` by scanning `PROVIDERS`: any provider with `health === "warn"`
  produces a warn issue ("Provider degraded — auth token nearing expiry, retrying
  renewal."); `health === "error"` produces a danger issue ("Provider unreachable.
  Reads are failing."). In the seed data, **OpenBao — Staging** has `health: "warn"`,
  producing exactly one issue, so the pill reads **"Degraded 1"** with an amber dot
  (visible in every screenshot's topbar).
- Tone/label logic: if any issue has `severity==="danger"` → red pill "System issue"; else
  if any issue exists → amber "Degraded"; else green "All systems healthy".
- Click toggles a popover (`open` state) anchored bottom-right of the pill, closed by
  clicking outside (document mousedown listener):
  - **Healthy case:** "All subsystems reporting healthy." + a static list of 4 services
    (`secret-broker`, `session-manager`, `client-admin`, `client-auditor`) each marked "ok".
  - **Issue case:** one row per issue with colored dot, subject (provider name), and
    message.
  - Header row shows "System status" + "updated just now" (static text, not live).

### 2.4 Tweaks panel (`tweaks-panel.jsx` + wiring in `app.jsx`)

Screenshot: [panel open](screenshots/03-tweaks-panel.png)

A floating, draggable, glassy panel pinned bottom-right (`position: fixed; right/bottom:
16px`), only reachable in the mockup via a `postMessage({type:'__activate_edit_mode'})`
protocol (there is no visible in-app trigger button — this is a prototyping-tool
artifact, **not** intended as final product UI, but the 3 controls it exposes ARE
real product requirements):
- **Appearance** section:
  - **Theme** — segmented control, `light` | `dark`. Toggles `document.documentElement
    .dataset.theme`.
  - **Density** — segmented control, `comfy` | `compact`. Toggles
    `document.documentElement.dataset.density`, which changes `--row-h` (40→32px) and
    `--gap` (16→12px) — i.e. tightens table rows and grid gaps app-wide. See
    [compact example](screenshots/35-overview-compact-density.png).
  - **Accent** — 4 color swatch chips (teal/blue/violet/amber), single-select,
    sets `--accent`/`--accent-strong`/`--accent-soft` CSS vars.
- Defaults: `theme: "light"`, `density: "comfy"`, `accent: "#1aa7b3"` (teal).
- **Product recommendation:** the real dashboard should surface Theme/Density/Accent as
  a normal user-facing "Appearance" preferences affordance (e.g. in the sidebar footer
  gear icon, or a settings page) rather than a hidden dev-tool overlay.

---

## 3. Page-by-page specification

### 3.1 Overview (`pages/overview.jsx`)

Screenshots: [light](screenshots/01-overview-light.png) · [dark](screenshots/02-overview-dark.png) · [compact density](screenshots/35-overview-compact-density.png)

**Purpose:** at-a-glance live state of the secrets broker — headline KPIs, a live
security-event tail, provider health, and two "most active" leaderboards.

**Layout (top→bottom, `content-wide` max-width 1240px):**

1. **Page head** — H1 "Overview" + subtitle "Live state of the secrets broker for
   `prod / paperclip-co`. Last refresh: just now." Actions (right-aligned):
   - **Refresh** button (secondary, refresh icon) — no-op in mockup.
   - **Add client** button (primary, plus icon) — navigates to Clients page
     (`goto("clients")`); does **not** open the add-client modal directly.
2. **Stats row** — 4 equal-width `Stat` tiles (`.stats` grid):
   | Tile | Value formula | Delta text | Trend | Sparkline data |
   |---|---|---|---|---|
   | Active clients | `CLIENTS.filter(status==="active").length` | "+2 this week" | up (green) | 15-point rising series |
   | Live sessions | `sum(CLIENTS[].sessions)` | "+5 vs 1h ago" | up (green) | 15-point noisy series |
   | Secrets under management | `SECRETS.length` | "3 rotated today" | neutral (no color) | 15-point rising series |
   | Denied/error events (24h) | `AUDIT.filter(result in [denied,error]).length + 4` | "−18% vs yesterday" | down (red, even though the metric itself going down is "good" — trend color denotes numeric direction, not sentiment) | 15-point low/spiky series |

   Each `Stat` = label (uppercase, faint) / big number (26px, comma-formatted via
   `toLocaleString`) / delta line / `Spark` sparkline (SVG line+area, 100×30 viewBox,
   auto-scaled to the series' own min/max, colored with `--accent`).
3. **Two-column grid** (`.grid-2`):
   - **Recent audit events** card = `LiveTail` component (see below).
   - **Providers** card — header "Providers" + "`N` configured" + "Manage →" button
     (`goto("provider")`). Body: one row per provider — 36×36 logo badge ("Ob" for
     openbao / "Fs" for file), name (bold) + address (mono, muted), and on the right a
     `"{n} secrets"` badge plus a `StatusBadge` for `health`.
4. **Second two-column grid**:
   - **Most-accessed secrets · last 24h** — table, columns **Path | Provider | Reads
     (right-aligned, comma-formatted) | Last access (right-aligned)**. Hardcoded 6 rows
     (not derived from `SECRETS`), e.g. `ai/anthropic-key` / `openbao-prod` / `4,187` /
     `2s ago` — see exact rows in §4.4.
   - **Top clients by request rate** — table, columns **Client (avatar + name) | Roles
     (chip list) | req/min (right-aligned, mono) | inline sparkline** (120×18px, 7-point
     series synthesized from the req/min value: `[.6,.8,.7,.9,1,.95,1.08] × value`).
     Hardcoded 5 rows, e.g. `claude-agent-eu` / `["reader"]` / `244` — see §4.4.

**`LiveTail` sub-component (streaming audit feed):**
- Card header: "Recent audit events" title + a `LiveBadge` pill (see §5 components)
  showing **"streaming"** (accent tone) while live, or **"paused · N buffered"** (warn
  tone) when paused — click the badge to toggle. Header action: "View all →"
  (`goto("audit")`).
- Body: scrollable list (max-height 360px) of event rows, newest first, each showing
  time / `StatusBadge` (result) / actor name / `action · target [· reason]` / muted
  correlation id (`cid`).
- **Dynamic behavior:** initialized from the first 9 `AUDIT` events. Every **2.6
  seconds**, if streaming: picks a random event from a fixed 10-item `POOL` of
  synthetic events, stamps it with the current wall-clock time and a fresh random
  `req-xxxxx` correlation id, prepends it to the list, and caps the list at 20 items.
  The newly-inserted (index-0) row animates in via the `tailIn` keyframe (slides down
  from -3px, background flashes accent-soft → transparent, over 0.4s).
- **Pause/resume:** clicking the `LiveBadge` toggles `streaming`. While paused, each
  tick increments a `buffered` counter instead of inserting events. On resume, up to 6
  buffered synthetic events are injected at once (backdated by 1s increments) before
  streaming resumes.

### 3.2 Clients (`pages/clients.jsx`)

Two sub-views under one route (`page: "clients"`): the list (no `clientId`) and the
per-client detail (`clientId` set).

#### 3.2.1 Clients — list view

Screenshots: [light](screenshots/04-clients-list-light.png) · [dark](screenshots/05-clients-list-dark.png)

**Purpose:** registry of every client (agent/service/human) that authenticates to the
broker.

**Layout:**
1. **Page head** — H1 "Clients" + subtitle. Actions: **Import CSV** (secondary,
   non-functional), **Register client** (primary, opens `AddClientModal`).
2. **Filter row:**
   - Search box (280px) filtering by `displayName` substring, case-insensitive.
   - Status filter as 4 segmented buttons with live counts: **All** / **Active** /
     **Suspended** / **Deleted** (each shows `CLIENTS.filter(...).length` next to the
     label); selecting one narrows the table (client-side, in-memory).
   - Right-aligned "N of M" count summary.
3. **Table** (`table.t`), columns:
   | Column | Contents |
   |---|---|
   | Client | `Avatar` (initials, deterministic hue from name) + displayName (bold) + "created {created}" (muted, small) |
   | Status | `StatusBadge` (active/suspended/deleted) |
   | Roles | chip per role name, or "—" if none |
   | Sessions | numeric, mono, right-aligned column style (`.num`) |
   | API keys | numeric, mono |
   | Last seen | muted relative-time string |
   | (drill-in) | muted `›` caret |

   Rows are clickable (`cursor:pointer`, hover highlight) → `goto("clients", {
   clientId })`.

**`AddClientModal`** (Register client):
Screenshot: [modal](screenshots/06-clients-add-modal.png)
- Title "Register a new client", sub-copy explaining what a client is.
- **Display name** field (required, hint: "unique among active clients, 1–256 chars").
- **Initial roles** field — multi-select chip picker over all `ROLES` (toggle chips,
  checkmark + accent styling when selected); defaults to `reader` pre-selected.
- **Metadata** field — a single key/value row of two mono inputs (placeholders `team` /
  `payments-platform`) + an add (+) button — only one row rendered, "add more" not
  wired.
- Footer: **Cancel** / **Create client** (disabled until name is non-empty).
- On submit, generates a deterministic-looking client UUID and a fake `agk_live_...`
  32-char API key client-side, then swaps to `ClientCreatedModal`.

**`ClientCreatedModal`** (post-creation, "shown once" flow):
Screenshots: [MCP config tab](screenshots/07-clients-created-modal-mcp.png) · [HTTP/curl tab](screenshots/08-clients-created-modal-http.png) · [Next steps tab](screenshots/09-clients-created-modal-nextsteps.png)
- Title "Client registered", sub = active badge + client name, width 620px.
- Highlighted card containing:
  - **CLIENT UUID** — readonly mono input + copy button + hint "canonical identifier
    across all services."
  - **API KEY · SHOWN ONCE** — readonly mono input + copy button + an amber "copy now"
    badge + hint that the key is hash-only stored and cannot be retrieved again.
- 3-tab sub-navigation:
  1. **MCP config** — explanatory copy + a `CodeBlock` (dark `pre`, copy button in
     top-right) with a ready-to-paste MCP server JSON block (`mcpServers.agentkeeper`
     with `command`, `args`, and `env.AGENTKEEPER_BROKER_URL` /
     `AGENTKEEPER_CALLER_IDENTITY`), plus the target config file path
     (`~/.config/claude/claude_desktop_config.json`).
  2. **HTTP / curl** — explanatory copy + a `CodeBlock` with a two-step curl recipe:
     resolve API key → session token via `POST /v1/api-keys/resolve`, then call
     `GET/POST /v1/secrets/access` with the bearer session token.
  3. **Next steps** — ordered checklist (grant path rules, assign roles — shows current
     role chips, verify connection via first `session.create` audit event).
- Footer: **Close** / **Done** (both just close the modal).

#### 3.2.2 Client detail (`ClientDetail`)

Route: `{ page: "clients", clientId, tab }`. `tab` defaults to `"overview"`.

**Header (shared across all tabs):**
- Breadcrumb: `Clients / {displayName}` (the "Clients" segment is a clickable link back
  to the list — this is the one clickable breadcrumb in the whole app, and it lives in
  the page body, not the topbar).
- 36px `Avatar` + H1 name + row of `StatusBadge` + `RevealUuid` (masked UUID with an
  eye-toggle to reveal + copy button — see §5) + "last seen {lastSeen}" muted text.
- Actions: **Edit**, **Suspend/Reactivate** (label flips based on `status`), **Delete**
  (danger style).
- **Tabs** (`Tabs` component) — 6 tabs, with counts on 4 of them:
  Overview | Roles (`count=client.roles.length`) | Path rules (`count=pathRules.length`)
  | Sessions (`count=sessions.length`) | API keys (`count=apiKeys.length`) | Audit trail.

**Tab: Overview** — Screenshots: [light](screenshots/10-client-detail-overview-light.png) · [dark](screenshots/11-client-detail-overview-dark.png)
Two-column `.detail-grid` (320px + flex):
- Left column:
  - **Identity** card — `dl` key/value: Display name, UUID (`RevealUuid` inline),
    Status (badge), Created, Last activity.
  - **Metadata** card (with an edit icon-button in the header) — `dl`: `team` (derived:
    "payments-platform" if displayName includes "payments" else "core-platform"),
    `owner` (hardcoded `ops@paperclip.co`), `repo` (derived github URL from displayName),
    `pager` (hardcoded `#sev-payments`). **Note:** this is entirely synthetic/derived
    display logic in the mockup, not real per-client metadata storage — flagged for the
    backend-analysis agent.
- Right column:
  - **3-tile stat row** (`.grid-3` of `Tile`): "Authorized secrets" = 5 (hardcoded) with
    hint "across 3 path rules"; "Reads · last 24h" = "1,284" (hardcoded) with hint
    "98.7% allowed"; "Active sessions" = `client.sessions` with hint "ephemeral, 5m TTL".
  - **Recent activity** card — scrollable (max-height 320px) event-row list from
    `trailFor(client)` (7 synthesized entries per client — see §4.9), header action
    "Open full trail →" (non-functional; presumably should switch to Audit trail tab).

**Tab: Roles** — Screenshot: [screenshot](screenshots/12-client-detail-roles.png)
- Card "Assigned roles" with a primary "+ Assign role" header action (non-functional
  beyond local state).
- Table over **all** `ROLES` (not just assigned ones): Role (badge, dimmed to 55%
  opacity when not assigned to this client, "built-in" tag if applicable) | Description
  | Assigned (date, "—" if not assigned) | Granted by ("—" if not assigned) | action
  button **Revoke** (if assigned) / **Assign** (primary, if not) — purely local
  `useState(Set)` toggle, not persisted.

**Tab: Path rules** — Screenshot: [screenshot](screenshots/13-client-detail-paths.png)
- Card "Path rules" with explanatory sub-copy about exact vs. prefix-wildcard (`foo/*`)
  matching.
- **Grant form**: mono text input (placeholder `payments/* or stripe/webhook-secret`) +
  primary "+ Grant" button (Enter key also submits). New rule inferred as
  `prefix_wildcard` if the pattern ends with `/*`, else `exact`; `grantedBy` hardcoded to
  `ops@paperclip.co`, `grantedAt: "just now"`.
- **Table**: Pattern (mono) | Type (badge: "prefix" or "exact") | Granted by | Granted
  at | **Revoke** ghost button (removes the row from local state).
- **Empty state**: centered muted text "No path rules — this client has no authorized
  secrets." (colSpan 5).

**Tab: Sessions** — Screenshot: [screenshot](screenshots/14-client-detail-sessions.png)
- Card header "Sessions" + sub "`N` active · ephemeral 5m TTL" + "Revoke all active"
  button (non-functional).
- List of `session-card` rows (not a table): token hash (mono, truncated) + `StatusBadge`
  (active/expired) on top row; meta line below with `created`, `expires`, `last
  activity`, and `source` (e.g. "MCP / pod-broker-7d8c4", "HTTP / curl-cron-runner").
  Actions per row: **Inspect** (ghost, non-functional) and **Revoke** (only if active,
  non-functional beyond UI).
- **Empty state**: "No sessions on record for this client."

**Tab: API keys** — Screenshot: [screenshot](screenshots/15-client-detail-keys.png)
- Card header "API keys" + sub "Max 5 active. Hash-only storage — plaintext is shown
  once on creation." + primary "+ Create API key" button (non-functional — the
  `reveal` modal wiring exists in code but nothing sets it, so this is a **known dead
  code path** in the mockup worth noting for the FE-analysis agent).
- Table: Prefix (mono, e.g. `agk_live_8N2P…`) | UUID (`Uuid` short-form component) |
  Status (badge: active/revoked) | Created by | Created | Last used | **Revoke** button
  (only if active).
- **Empty state**: "No API keys yet — create one to enable MCP pre-bound identity."

**Tab: Audit trail** — Screenshot: [screenshot](screenshots/16-client-detail-audit.png)
- Card header "Audit trail" + sub "All actions performed by `{name}` or against it." +
  "Export JSONL" ghost button (non-functional).
- Scrollable (max-height 520px) event-row list — same 7 synthesized `trailFor(client)`
  entries as the Overview tab's Recent activity, but the full list and without a
  "correlation id" column (last grid cell is empty).

### 3.3 Environments (`pages/environments.jsx`)

Screenshots: [light](screenshots/17-environments-light.png) · [dark](screenshots/18-environments-dark.png) · [environment selected](screenshots/19-environments-staging-selected.png) · [new environment modal](screenshots/20-environments-new-modal.png)

**Purpose:** explain and manage the environment isolation model — root (cross-env)
roles vs. per-environment scoped roles/providers.

**Layout (top→bottom):**
1. **Page head** — H1 "Environments" + subtitle explaining the isolation-boundary
   concept. Action: primary **"+ New environment"** (opens `NewEnvModal`).
2. **"How scoping works" explainer card** — 3 numbered steps (circular numeral badges):
   1. Scoped roles — example `scope: ["prod"]` is invisible outside prod.
   2. Root roles — `scope: *` applies everywhere; evaluated before scoped roles.
   3. Path rules still apply — scope only gates *which environments*, path rules still
      gate *which secrets*.
3. **Root roles card** — header "🛡 Root roles" + sub "Cross-environment privileges..."
   + primary **"+ New root role"** action. Body: an accent-soft banner reiterating "grant
   sparingly" guidance, then one row per root-scoped role (`ROLES.filter(scope==="*")`
   — in seed data: `admin`, `read-all`), each showing: shield badge + name, description
   + "scope: *" (+ "· built-in" if applicable), and an edit icon-button.
4. **"Per-environment configuration" sub-heading** (smaller H1, 16px) + subtitle "Pick
   an environment to configure its providers and scoped roles."
5. **Environment selector cards** (`.grid-3`, one per `ENVIRONMENTS` entry — Production /
   Staging / Development) — clickable cards, selected state = colored border + soft
   box-shadow ring in the environment's theme color (`danger`=prod/red, `warn`=staging/
   amber, `info`=dev/blue). Each card:
   - Colored header strip: dot + env display name (bold) + env id (mono, e.g. `prod`).
   - Body: description text + a 3-up mini-stat row (Providers / Roles / Secrets counts,
     computed live from `PROVIDERS`/`ROLES`/`SECRETS` filtered by that env).
6. **Selected environment detail** (`EnvDetail`) — 320px + flex two-column layout:
   - Left: **environment info card** — name + id, edit/delete icon-buttons (delete
     hidden for `prod`), `dl` list: Description, Providers (count), "Clients with
     access" (count — computed by checking each client's roles for env-matching scope),
     Secrets (count), Created date.
   - Right, stacked:
     - **Providers card** — sub "Storage backends serving this environment." + "+
       Attach provider" button (opens `AttachProviderModal`). Rows: 32×32 type badge
       (Ob/Fs) + name + address (mono, truncated) + `StatusBadge` + "Configure →"
       (`goto("provider")`). Empty state: "No providers attached...".
     - **Scoped roles card** — sub "Roles that apply within `{env}`. Root roles are
       listed separately." + "+ Scope a role here" (opens `ScopeRolesModal`). Table:
       Role (badge) | Description | Other envs (chips of the role's other scope entries)
       | "Remove from {env}" ghost button. Empty state: "No roles scoped to `{env}`
       yet."
7. Modals (all non-persisting, UI-only in the mockup):
   - **`NewEnvModal`** — ID (mono, hint: "used in path-rule matching and audit logs"),
     Display name, Description (textarea), Accent color picker (5 swatches matching
     the `ENV_COLORS` palette: danger/warn/info/ok/accent).
   - **`NewRootRoleModal`** — warning banner ("will act in every environment and any
     future one"), Name (mono), Description (textarea).
   - **`AttachProviderModal`** — checkbox list of providers not yet attached to the
     selected env (name, address, health badge). Empty state if all attached.
   - **`ScopeRolesModal`** — checkbox list of non-root roles not yet scoped to this env,
     showing name/description/current-scope chips. Empty state if none available.

### 3.4 Roles (`pages/roles.jsx`)

Screenshots: [light](screenshots/21-roles-list-light.png) · [dark](screenshots/22-roles-list-dark.png) · [role detail modal](screenshots/23-roles-detail-modal.png)

**Purpose:** manage named capability sets assigned to clients and used as secret-ACL
keys.

**Layout:**
1. **Page head** — H1 "Roles" + subtitle. Action: primary **"+ New role"** (opens blank
   `RoleModal`).
2. **Table** (single card, full width), columns:
   | Column | Contents |
   |---|---|
   | Name | badge (accent + shield icon if root scope) + name; "built-in" tag if applicable |
   | Description | muted text |
   | Scope | "root · \*" badge if root; else a chip per environment id |
   | Clients (right-aligned, mono) | `CLIENTS.filter(c=>c.roles.includes(r.name)).length` |
   | Secrets allowed (right-aligned, mono) | `SECRETS.filter(s=>s.allow[r.name]).length` |
   | (drill-in) | muted `›` |

   Row click opens `RoleModal` pre-filled (`edit` mode) for that role.

**`RoleModal`** (create or edit, width 640px):
- Title: "Role: `{name}`" (edit) or "Create a role" (new); sub = role description or
  helper copy.
- Fields: Name (mono, disabled if built-in), Created (readonly, "—" for new),
  Description (textarea).
- **Scope field** — a special two-mode control:
  - A clickable "Root role" card (shield icon, highlighted accent when selected) that
    sets scope to `"*"`.
  - Else, a row of environment chips (toggle multi-select) to build a scope array.
- **(Edit mode only)** two additional read-only summary fields:
  - "Clients assigned (`N`)" — chip list of client display names, or "No clients
    assigned."
  - "Secrets ACL grants (`N`)" — mono chip list of secret paths where
    `secret.allow[role.name]` is true, or "No secret ACLs grant access to this role."
- Footer: **Delete role** (danger, left-aligned, only for non-builtin existing roles) /
  spacer / **Close** / **Create role** or **Save changes** (primary) — all non-persisting
  in the mockup.

### 3.5 Secrets (`pages/secrets.jsx`)

Screenshots: [light](screenshots/24-secrets-light.png) · [dark](screenshots/25-secrets-dark.png) · [value revealed](screenshots/26-secrets-value-revealed.png) · [new secret modal](screenshots/27-secrets-new-modal.png)

**Purpose:** browse logical secret paths per provider, inspect/edit metadata, manage
per-role read ACLs, and see which clients have effective access.

**Layout:**
1. **Page head** — H1 "Secrets" + subtitle. Actions: **Import** (secondary,
   non-functional), primary **"+ New secret"** (opens `EditSecretModal` in "new" mode).
2. **Filter row:**
   - Provider selector as segmented buttons — one per `PROVIDERS` entry, showing
     type-badge ("Ob"/"Fs") + provider name + a muted count of secrets in that provider;
     selecting narrows the tree to that provider's secrets.
   - Search box (280px) filtering by path substring ("Filter paths…").
   - Right-aligned "`N` secrets" count.
3. **Two-column `.detail-grid` (320px + flex):**
   - **Left: Paths card** — a collapsible **folder tree** (`Tree`/`TreeNode`) built by
     splitting each secret path on `/` (e.g. `payments/stripe-secret` → folder
     `payments` → file `stripe-secret`). Folders show a chevron (▸/▾) + folder icon +
     name + a count badge of descendant secrets; files show a file icon (colored accent)
     + name, no count. Clicking a file selects it (`selectedPath` state, highlighted row
     with accent-soft background); clicking a folder toggles expand/collapse (all
     folders default **expanded**). Card header shows "Paths" + the active provider id
     (mono, muted).
   - **Right: `SecretDetail`** for the currently selected secret — stacked cards:
     1. **Value card** — header: secret path (mono, 14px) + "version `N` · updated
        `X` · rotated `Y`" sub-line; actions: copy icon, **Edit** (opens
        `EditSecretModal`), primary **Rotate** (non-functional). Body: a `Field`
        labeled "Value" (hint: "Stored AES-GCM encrypted at rest. Backend path is
        hidden from clients.") containing a readonly masked/revealed mono input (fake
        static plaintext value `sk_live_51JxX2hQz9qz0K5pV2Bzl3kAj7mNqQp8wRrYsVtBuCcDdEeFfGgHhIiJjK`
        for every secret — **not per-secret in the mockup**), an eye-toggle
        reveal button, and a copy button.
     2. **Role ACL card** ("Read access — checked roles can `GET` this secret.") — a
        **permission matrix** (`RoleACL` sub-component) rendered as one row per `ROLES`
        entry: role badge (accent if allowed) + description on the left, a single
        checkbox column "Allow read" on the right, toggle-able (local state only, seeded
        from `secret.allow[role.name]`). This is the "secrets permission matrix" called
        out in the task brief — see screenshot for the exact visual (checked = filled
        accent square with check icon; unchecked = empty bordered square).
     3. **Clients with effective access card** — sub "`N` clients via roles + path
        rules". Table: Client name | "Granted via" (chips of the roles that
        grant access, i.e. roles the client has where `secret.allow[role]` is true) |
        "Last read" (= the client's `lastSeen`, reused as a stand-in — **not a real
        secret-level access timestamp** in this mockup). Computed as
        `CLIENTS.filter(c => c.roles.some(r => secret.allow[r]))`. Empty state: "No
        clients can currently read this secret."

**`EditSecretModal`** (create or edit, width 620px):
- Title "New secret" / "Edit `{path}`"; sub explains the flow.
- 2-col row: **Logical path** (mono input) / **Provider** (select over `PROVIDERS`).
- **Secret value** (mono textarea, hint about encryption at rest).
- **Role ACL** — a row of toggle chips (one per role), visually checked/unchecked, no
  matrix here (simpler than the detail view's matrix).
- Footer: **Cancel** / **Create secret** or **Save changes** (primary).

### 3.6 Providers (`pages/provider.jsx`)

Screenshots: [OpenBao config, light](screenshots/28-providers-openbao-light.png) · [dark](screenshots/29-providers-openbao-dark.png) · [test connection modal](screenshots/30-providers-test-connection-modal.png) · [file provider config](screenshots/31-providers-file-config.png)

**Purpose:** configure and monitor the storage backends (secret providers) used by the
broker.

**Layout:**
1. **Page head** — H1 "Providers" + subtitle. Actions: **Test all** (secondary,
   refresh icon, non-functional), primary **"+ Add provider"** (non-functional — no
   modal wired).
2. **Provider selector strip** — one card per `PROVIDERS` entry (flex-wrap row, min
   240px each): 36×36 type badge (Ob/Fs), name (bold) + address (mono, muted), and a
   right-aligned column with `StatusBadge` (health) + an "in use"/"inactive" badge
   (from `provider.active`). Selecting a card swaps the detail panel below.
3. **Type-conditional detail panel** — `FileConfig` for `type==="file"`, `OpenBaoConfig`
   for `type==="openbao"`:

   **`FileConfig`** (2-col grid):
   - **Filesystem provider** card — Provider name, Base directory (mono, hint about
     path-traversal rejection), Encryption toggle (hardcoded ON, labeled "AES-GCM
     encryption at rest", hint: "When disabled, secrets are stored as base64 — encoding,
     not security."), Encryption key file path (mono).
   - **`ProviderHealth`** card (shared, see below).

   **`OpenBaoConfig`** (stacked sections):
   - **Connection card** (2-col grid inside) + **Test connection** header action
     (bolt icon, opens `TestConnModal`): Provider name, Environment (select: prod/stg/
     dev), Address (mono, hint re: HTTPS), Namespace (mono, hint: "Optional enterprise
     namespace"), then a 3-col row: KV mount / KV version (select v2/v1) / Path prefix.
   - `ProviderHealth` card alongside (2-col grid with Connection).
   - **Authentication card** — sub: "How the broker authenticates to OpenBao. All
     credentials are loaded from files — never from environment or config." Three
     selectable method cards (JWT/OIDC, AppRole, Static token), each with a one-line
     description; selected method shows an "active" badge and reveals method-specific
     fields below:
     - **JWT**: Mount path, Algorithm (select RS256/ES256/HS256), Signing key file
       (hint: "PEM file managed by cert-manager"), Issuer (iss), Audience (aud), Role,
       Token TTL.
     - **AppRole**: Mount path, Role-id file, Secret-id file (spans 2 cols).
     - **Static token**: Token file (hint: "Reads the OpenBao token from disk at
       startup.").
   - **TLS card** — "Verify TLS" toggle (default ON) with hint "Disable only when
     testing against a self-signed dev server."; when on, reveals a 3-col row: CA file /
     Client cert file / Client key file (all mono inputs).
   - **Audit correlation headers card** — static reference table of 3 HTTP headers
     forwarded on every OpenBao request in MCP mode: `X-Agentkeeper-Client-ID`,
     `X-Agentkeeper-Session-ID`, `X-Agentkeeper-Correlation-ID`, each with a short
     description.
   - Bottom action row (right-aligned): **Discard** / primary **Save changes**
     (non-functional).

**`ProviderHealth`** (shared card, used by both config types):
- Header "Health" + sub "Live status of the provider as reported by the broker."
- A `provider-banner` mini-header repeating logo/name/address/`StatusBadge`.
- `dl` list: Initialised (badge "true"), Sealed (badge "false"), Token TTL (mono,
  e.g. "4m 12s of 5m"), Last health check (mono, "just now"), Reads (24h) (mono,
  comma-formatted), Failed reads (24h) (mono), Avg latency p95 (mono, "14 ms"). **All
  values are static/hardcoded in the mockup**, not derived from provider data.

**`TestConnModal`** — title "Test provider connection", sub = provider address. Body: a
static 6-step diagnostic checklist, each row = `StatusBadge` (all "ok" in the mockup) +
step label + right-aligned muted detail message:
1. DNS resolution → `openbao.prod.internal → 10.4.18.22`
2. TLS handshake → `x509: agentkeeper-ca, valid 89d`
3. GET sys/health → `initialized=true sealed=false standby=false`
4. Auth login (jwt) → `token issued, ttl=5m, role=broker`
5. KV mount probe (kv) → `kv-v2 detected`
6. LIST kv/agentkeeper/ → `142 entries`

Footer: **Close** / **Re-run** (non-functional).

### 3.7 Audit log (`pages/audit.jsx`)

Screenshots: [light](screenshots/32-audit-log-light.png) · [dark](screenshots/33-audit-log-dark.png) · [event detail modal](screenshots/34-audit-event-modal.png)

**Purpose:** searchable, filterable, append-only security event log.

**Layout:**
1. **Page head** — H1 "Audit log" + subtitle "Every security-relevant action across the
   platform. Append-only · JSONL · forwarded to `client-auditor`." Actions:
   **Export JSONL** (secondary, download icon), **Stream** (secondary, external-link
   icon) — both non-functional.
2. **Filter bar card** (flex-wrap row):
   - Search box (flex, min 280px) — filters by `actor.name + action + target` substring,
     placeholder "Filter by actor, action, target, correlation id…".
   - **RESULT** label + 4 segmented buttons: all / success / denied / error.
   - **SOURCE** label + select dropdown: all / secret-broker / session-manager /
     client-admin / client-auditor.
   - **WINDOW** label + select dropdown (cosmetic only, not wired to filtering): Last 15
     min / Last hour / Last 24h / Last 7d.
3. **Events card:**
   - Header: "Events" + "`N` of `M`" filtered count + a `LiveBadge` reading "streaming ·
     24 / min" (this badge is **not actually wired to an interval** on this page — it's
     static, unlike the Overview page's `LiveTail`, which is a mockup inconsistency
     worth normalizing in the real build) + "Refresh" ghost action.
   - Sticky-style column header row (uppercase, small, muted): Time (UTC) | Result |
     Actor | Action · Target | Correlation.
   - Scrollable list (max-height 540px) of event rows, each clickable → opens
     `EventModal`:
     - Time (mono).
     - `StatusBadge` (result: success/denied/error).
     - Actor — small type badge (agent/client/operator) + name.
     - Action · Target — action in accent mono, target in mono, optional
       `· {reason}` suffix in muted text for denied/error events.
     - Correlation id (muted mono, e.g. `req-3f81a`).

**`EventModal`** (width 680px) — shows a synthesized full JSONL-style payload for the
clicked event (**not the row's real data** beyond a few fields — timestamp/id are
hardcoded constants in the mockup, only `action`/`actor`/`target`/`result`/`source`/
`cid` come from the clicked row):
- 2×2 summary grid: RESULT (`StatusBadge`) | WHEN (mono ISO timestamp, hardcoded
  `2026-05-17T10:42:03Z`) / ACTOR (type badge + name) | TARGET (mono).
- Divider.
- "JSONL PAYLOAD" label + a `pre` block with pretty-printed JSON:
  ```json
  {
    "id": "550e8400-e29b-41d4-a716-446655440000",
    "timestamp": "2026-05-17T10:42:03.114Z",
    "schemaVersion": "1.0",
    "action": "...",
    "actor": { "id": "...-uuid", "type": "...", "name": "...", "roles": ["..."] },
    "target": { "id": "...", "type": "secret|session|client", "name": "..." },
    "result": { "status": "...", "reason": "..." },
    "source": { "service": "...", "instance": "pod-7d8c4-x9j" },
    "correlationId": "...",
    "metadata": { "environment": "production", "region": "eu-west-1" }
  }
  ```
- Footer: primary **Done** (closes modal).

---

## 4. Shared UI component catalog (`components.jsx`)

These primitives recur across every page and should exist as reusable components in
the real dashboard's design system (coordinate with the design-system analysis agent):

| Component | Purpose | Key visual details |
|---|---|---|
| `Ico` / `I` (icon map) | 24 line icons, 16px default | `dashboard, users, shield, key, server, scroll, cog, search, bell, plus, filter, refresh, arrow, caret, caret_r, close, copy, trash, edit, external, eye, eye_off, check, dot, link, folder, file, download, upload, more, flame, bolt, database, globe` |
| `Avatar` | Initials avatar | 2-letter initials from name (split on space/-/_/.), deterministic hue from char-code sum → `oklch(0.65 0.08 {hue})` background |
| `StatusBadge` | Semantic status pill | Maps `active/suspended/deleted/expired/revoked/ok/warn/error/denied/success` → tone (`ok/warn/danger/""`) + human label (`Active/Suspended/Deleted/Expired/Revoked/Healthy/Degraded/Error/Denied/Success`) with a small dot |
| `Spark` | Inline sparkline (line + filled area) | SVG, viewBox 100×30, auto min/max scaled, `--accent` colored |
| `Pill` | Generic badge wrapper | Thin wrapper over the `.badge` class |
| `Tabs` | Horizontal tab bar | Active tab gets bottom accent border; supports optional count badges |
| `Toggle` | On/off switch | Click toggles; sliding thumb animation |
| `Modal` | Dialog shell | Backdrop click-outside + Escape-to-close; header (title + optional sub + close button), scrollable body, optional footer; optional custom `width` |
| `Field` | Labeled form field wrapper | label + children + optional hint text; optional `span` for grid column spanning |
| `CopyButton` | Copy-to-clipboard icon button | Shows check icon for 1.2s after copying |
| `Heartbeat` / `LiveBadge` | Animated "live" indicator | ECG-style SVG heartbeat line that re-animates (`ekg` keyframe) on an interval; `LiveBadge` wraps it in a badge pill with click-to-toggle support |
| `Uuid` | Compact UUID display | Shows first 8 + last 4 chars, full value on hover title |
| `SystemHealth` | Topbar health pill + popover | See §2.3 |

Form-control primitives shared with the Tweaks panel machinery (`tweaks-panel.jsx`) —
`TweakSection`, `TweakRow`, `TweakSlider`, `TweakToggle`, `TweakRadio` (segmented
control that falls back to a `<select>` when option labels are too long), `TweakSelect`,
`TweakText`, `TweakNumber`, `TweakColor`, `TweakButton` — are internal to the
prototyping tool and **not** part of the target product's component set, but the
Theme/Density/Accent *concepts* they expose are in-scope (§2.4).

---

## 5. Complete data model (from `data.js` + inline page data)

`window.AK_DATA = { ROLES, CLIENTS, PROVIDERS, ENVIRONMENTS, PATH_RULES, SESSIONS, API_KEYS, SECRETS, AUDIT, trailFor }`

### 5.1 `ENVIRONMENTS[]`

| Field | Type | Example | Notes |
|---|---|---|---|
| `id` | string (slug) | `"prod"` | used in path-rule/audit matching |
| `name` | string | `"Production"` | display name |
| `description` | string | `"Live customer traffic. Strictly limited access."` | |
| `color` | enum string | `"danger"` | one of `danger\|warn\|info\|ok\|accent` — maps to a theme color pair via `ENV_COLORS` |
| `providers` | string[] | `["openbao-prod"]` | provider ids attached to this env |
| `createdAt` | date string | `"2026-03-01"` | |

Seed data: 3 environments — `prod` (danger/red), `stg` (warn/amber), `dev` (info/blue).

### 5.2 `ROLES[]`

| Field | Type | Example | Notes |
|---|---|---|---|
| `id` | UUID string | `"a1b2c3d4-...-..."` | deterministic hash-based fake UUID |
| `name` | string (slug) | `"payments-svc"` | also used as the ACL key in `SECRETS[].allow` |
| `description` | string | `"Internal payments services; PCI-scoped paths."` | |
| `created` | date string | `"2026-04-28"` | |
| `builtin` | boolean | `true` | drives the "built-in" tag + disables name editing |
| `scope` | `"*"` \| string[] | `"*"` or `["prod","stg"]` | `"*"` = root role (cross-env); array = scoped to those env ids |

Seed data: 6 roles — `admin` (root, builtin), `read-all` (root, builtin), `reader`
(scoped prod/stg/dev, builtin), `writer` (scoped stg/dev, builtin), `ci-deploy` (scoped
prod/stg, not builtin), `payments-svc` (scoped prod, not builtin).

### 5.3 `PROVIDERS[]`

| Field | Type | Example | Notes |
|---|---|---|---|
| `id` | string (slug) | `"openbao-prod"` | |
| `type` | enum | `"openbao"` \| `"file"` | drives which config panel renders |
| `name` | string | `"OpenBao — Production"` | |
| `health` | enum | `"ok"` \| `"warn"` \| `"error"` | feeds `StatusBadge` + `SystemHealth` |
| `address` | string | `"https://openbao.prod.internal:8200"` or a filesystem path | |
| `kvMount` | string | `"kv"` (or `"—"` for file) | |
| `kvVersion` | string | `"v2"` (or `"—"`) | |
| `pathPrefix` | string | `"agentkeeper"` (or `""`) | |
| `authMethod` | enum | `"jwt"` \| `"approle"` \| `"token"` \| `"—"` | |
| `namespace` | string | `"admin/prod/secret-broker"` (or `""`) | OpenBao enterprise namespace |
| `secrets` | number | `142` | secret count for that provider (used in Overview + selector chips) |
| `active` | boolean | `true` | drives "in use"/"inactive" badge |

Seed data: 3 providers — `openbao-prod` (ok, jwt, active), `openbao-stg` (warn, approle,
active — this is the one that trips `SystemHealth`'s "Degraded 1"), `file-local` (ok,
no auth, inactive).

### 5.4 `CLIENTS[]`

| Field | Type | Example | Notes |
|---|---|---|---|
| `id` | UUID string | (hash-based) | |
| `displayName` | string | `"payments-svc"` | |
| `status` | enum | `"active"` \| `"suspended"` \| `"deleted"` | |
| `roles` | string[] | `["payments-svc","reader"]` | role **names**, not ids |
| `sessions` | number | `3` | active session count (also summed for Overview "Live sessions") |
| `apiKeys` | number | `2` | |
| `lastSeen` | relative-time string | `"12s ago"` | free text, not a real timestamp |
| `created` | date string | `"2026-03-14"` | |
| `env` | string | `"prod"` | primary/home environment id (or `"—"` for deleted) |

Seed data: 10 clients spanning active/suspended/deleted statuses and prod/stg envs
(`payments-svc`, `checkout-orchestrator`, `orders-worker`, `claude-agent-eu`,
`github-actions-deploy`, `analytics-etl`, `llm-helpdesk-bot` [suspended],
`onboarding-runner`, `staging-sandbox`, `legacy-importer` [deleted, env `—`]).

### 5.5 `PATH_RULES` (keyed by client id → array)

| Field | Type | Example |
|---|---|---|
| `pattern` | string | `"payments/*"` or `"stripe/webhook-secret"` |
| `type` | enum | `"prefix_wildcard"` \| `"exact"` |
| `grantedBy` | email string | `"ops@paperclip.co"` |
| `grantedAt` | date string | `"2026-03-14"` |

Only 3 of the 10 clients have seeded path rules (`payments-svc`,
`checkout-orchestrator`, `claude-agent-eu`); the rest resolve to an empty array →
empty-state UI.

### 5.6 `SESSIONS` (keyed by client id → array)

| Field | Type | Example |
|---|---|---|
| `id` | UUID string | (hash-based) |
| `tokenHash` | string | `"9f4e2…7b3a"` (pre-truncated display form) |
| `createdAt` | relative-time string | `"12s ago"` |
| `expiresAt` | string | `"in 4m 48s"` or `"expired"` |
| `lastActivity` | relative-time string | `"12s ago"` |
| `source` | string | `"MCP / pod-broker-7d8c4"` or `"HTTP / curl-cron-runner"` |
| `status` | enum | `"active"` \| `"expired"` |

Only 2 clients have seeded sessions (`payments-svc`: 3, `checkout-orchestrator`: 2).

### 5.7 `API_KEYS` (keyed by client id → array)

| Field | Type | Example |
|---|---|---|
| `id` | UUID string | (hash-based) |
| `prefix` | string | `"agk_live_8N2P"` |
| `createdAt` | date string | `"2026-03-14"` |
| `lastUsed` | relative-time string | `"12s ago"` |
| `createdBy` | email string | `"ops@paperclip.co"` |
| `status` | enum | `"active"` \| `"revoked"` |

Only 2 clients have seeded API keys (`payments-svc`: 2, `github-actions-deploy`: 3, one
revoked).

### 5.8 `SECRETS[]` (flat array, not keyed)

| Field | Type | Example |
|---|---|---|
| `path` | string (slash-delimited logical path) | `"payments/stripe-secret"` |
| `provider` | string (provider id) | `"openbao-prod"` |
| `updatedAt` | relative-time string | `"1d ago"` |
| `rotated` | relative-time string | `"1d ago"` |
| `version` | number | `11` |
| `allow` | `Record<roleName, boolean>` | `{ reader:false, writer:false, admin:true, "ci-deploy":false, "payments-svc":true }` | **the per-role read-ACL matrix** — keys are role *names* (only 5 of the 6 roles appear as keys; `read-all` is never listed explicitly, implying it's assumed to always read regardless of this matrix, consistent with its "read every secret" description) |

Seed data: 14 secrets across `openbao-prod` (13) and `openbao-stg` (1;
`analytics/bigquery-sa`) — none on `file-local`. Paths span `payments/*`, `checkout/*`,
`shared/*`, `ai/*`, `datadog/*`, `ops/*`, `stripe/*`, `analytics/*` — this hierarchy is
exactly what the folder tree on the Secrets page renders.

### 5.9 `AUDIT[]` (flat array, most-recent-first, 16 seed entries)

| Field | Type | Example |
|---|---|---|
| `t` | `HH:MM:SS` string | `"10:42:03"` |
| `actor` | `{ name, type, role }` | `{ name: "claude-agent-eu", type: "agent", role: "reader" }` — `type` ∈ `agent\|client\|operator` |
| `action` | dotted-verb string | `"secret.read"`, `"session.validate"`, `"session.create"`, `"client.create"`, `"authz.evaluate"`, `"pathrule.grant"`, `"apikey.create"` |
| `target` | string | `"ai/anthropic-key"`, `"session/9f4e2…7b3a"`, `"client/onboarding-runner"`, `"payments-svc → stripe/webhook-secret"` |
| `result` | enum | `"success"` \| `"denied"` \| `"error"` |
| `source` | enum | `"secret-broker"` \| `"session-manager"` \| `"client-admin"` (`client-auditor` appears only as an audit-log filter option, never as a seeded source) |
| `cid` | string | `"req-3f81a"` — correlation id |
| `reason` | string (optional) | `"no matching path rule"`, `"token not found"` — present only on `denied`/`error` events |

The `LiveTail`/live-audit synthetic event pool (`POOL` in `overview.jsx`) reuses this
same shape for generated events; the `EventModal`'s full JSONL payload (§3.7) shows the
richer schema the real backend audit events should conform to (`id`, `timestamp`
ISO-8601, `schemaVersion`, nested `actor`/`target`/`result`/`source` objects,
`correlationId`, `metadata.environment`/`metadata.region`).

### 5.10 `trailFor(client)` — per-client synthesized activity trail

A function (not data) returning a **fixed 7-entry array** (identical shape/timestamps
for every client except one target path swap based on role) used by both the Client
Detail "Overview" tab's Recent Activity and the "Audit trail" tab. Fields: `t`,
`action`, `target`, `result` (no `actor`/`source`/`cid` — narrower shape than the global
`AUDIT` entries). **This is mock-only logic**; the real dashboard must replace it with
an actual per-client audit query.

### 5.11 Derived / aggregate metrics (computed in page components, not stored data)

| Metric | Where used | Formula (from mockup) |
|---|---|---|
| Active clients count | Overview stat tile, Sidebar Clients count | `CLIENTS.filter(c => c.status === "active").length` |
| Live sessions count | Overview stat tile | `CLIENTS.reduce((a,c) => a + c.sessions, 0)` |
| Secrets under management | Overview stat tile, Sidebar Secrets count | `SECRETS.length` |
| Denied/error events (24h) | Overview stat tile | `AUDIT.filter(a => a.result==="denied" || a.result==="error").length + 4` (the `+4` is an unexplained mockup fudge factor — the real backend should compute this as a true 24h rolling count) |
| Sparkline series (4×) | Overview stat tiles | Hardcoded 15-point number arrays (`sparkA..D`) — **not derived from any real time-series data** in the mockup; the real dashboard needs an actual metrics/timeseries backend for these |
| Most-accessed secrets (24h) | Overview card | **Fully hardcoded** 6-row table (path, provider, reads, last-access) — not computed from `SECRETS`/`AUDIT` at all. Rows (in order): `ai/anthropic-key` (openbao-prod, 4187 reads, "2s ago"); `shared/redis-url` (openbao-prod, 3801, "5s ago"); `payments/stripe-secret` (openbao-prod, 2244, "11s ago"); `ai/openai-key` (openbao-prod, 2102, "1m ago"); `shared/postgres-readonly` (openbao-prod, 988, "3m ago"); `checkout/sendgrid-api` (openbao-prod, 412, "8m ago") |
| Top clients by request rate | Overview card | **Fully hardcoded** 5-row table (client name, roles, req/min) — not derived from `CLIENTS`. Rows: `claude-agent-eu` (["reader"], 244); `payments-svc` (["payments-svc","reader"], 198); `checkout-orchestrator` (["writer","reader"], 132); `analytics-etl` (["reader"], 88); `orders-worker` (["reader"], 41). Each row's inline sparkline is synthesized on the fly as `[.6,.8,.7,.9,1,.95,1.08].map(f => f*reqPerMin)` |
| Clients per status (list filters) | Clients list segmented filters | `CLIENTS.filter(c => c.status === k).length` for `all/active/suspended/deleted` |
| Roles → clients count | Roles table | `CLIENTS.filter(c => c.roles.includes(role.name)).length` |
| Roles → secrets-allowed count | Roles table | `SECRETS.filter(s => s.allow[role.name]).length` |
| Environment → providers/roles/secrets/clients counts | Environments cards | Providers: `PROVIDERS.filter(p => env.providers.includes(p.id))`; Roles: `ROLES.filter(r => Array.isArray(r.scope) && r.scope.includes(env.id))`; Secrets: `SECRETS.filter(s => env.providers.includes(s.provider)).length`; Clients-with-access: clients whose any role resolves (root or scoped-to-env) |
| Secret → clients with effective access | Secret detail page | `CLIENTS.filter(c => c.roles.some(r => secret.allow[r]))` |
| Provider secrets count (selector chips, Secrets page) | Secrets page | `SECRETS.filter(s => s.provider === p.id).length` |
| Client detail static tiles ("Authorized secrets"=5, "Reads·24h"=1284/98.7%, metadata team/owner/repo/pager) | Client Overview tab | Hardcoded/derived-from-name display logic, **not real per-client aggregates** — flagged as needing real backend-computed equivalents |
| Provider health static fields (Initialised/Sealed/Token TTL/Reads(24h)/Failed reads(24h)/Avg latency p95) | Provider Health card | All hardcoded constants in the mockup — the real dashboard needs live values from the provider health-check subsystem |

---

## 6. Cross-cutting dynamic/animated behaviors

| Behavior | Where | Detail |
|---|---|---|
| Live audit tail | Overview → `LiveTail` | New synthetic event every 2.6s while "streaming"; pause/resume with buffered-count catch-up; newest row animates in (`tailIn`, 0.4s) |
| Heartbeat/live pulse | `LiveBadge` (Overview live-tail toggle, Audit log "streaming" badge) | Re-triggering ECG-line SVG animation (`ekg` keyframe, 1.2s) on an internal interval (default 1.2s) whenever `active` |
| Sparklines | Overview stat tiles, Top-clients-by-request-rate rows | Static SVG line+area charts, auto-scaled per-series; not live-updating beyond the parent data changing |
| Theme/density/accent switch | Tweaks panel → whole app | Instant, via CSS custom property + `data-*` attribute swap on `<html>`; no page reload, fully reactive |
| Table row hover | All `.t` tables, event-row lists, tree rows | Background shifts to `--surface-2` on hover (rows with `.no-hover` opt out — used for read-only/summary tables like Roles-in-a-secret, Secrets clients list, path rules) |
| Modal open/close | All modals | Backdrop blur + fade; Escape key and backdrop-click both close; no open/close transition beyond CSS (no explicit enter/exit animation defined) |
| Copy-to-clipboard feedback | `CopyButton` (used throughout: client UUID, API key, secret value, code blocks) | Icon swaps to a checkmark for 1.2s after copy |
| Reveal/hide sensitive values | `RevealUuid` (client UUID), Secret value field, API key created modal | Toggle between masked (bullet-obscured) and plaintext display; only revealed values get a copy button next to them (in `RevealUuid`) |
| Environment/role scoping selection highlight | Environments page env cards, Roles modal scope picker | Border + soft glow ring on the selected item |
| Folder tree expand/collapse | Secrets page path tree | All folders default open; per-node local `open` state |

---

## 7. Notable gaps / inconsistencies to be aware of (mockup-only artifacts)

These are things the mockup does that are **fine for a prototype but should NOT be
copied verbatim into the real product's behavior** — flagging them explicitly so the
implementation doesn't accidentally treat mock shortcuts as spec:

1. **Most-accessed secrets** and **Top clients by request rate** (Overview) are 100%
   hardcoded tables, not computed — the real dashboard needs actual backend aggregation
   endpoints for both.
2. All 4 Overview sparkline series are hardcoded arrays, not real time-series data.
3. The Secrets page always renders the exact same fake plaintext value
   (`sk_live_51JxX2hQz9qz0K5pV2Bzl3kAj7mNqQp8wRrYsVtBuCcDdEeFfGgHhIiJjK`) for whichever
   secret is selected — obviously the real product must fetch the real per-secret value
   on reveal.
4. `EventModal`'s JSON payload uses a hardcoded `id`/`timestamp`
   (`2026-05-17T10:42:03.114Z`) regardless of which row was clicked — only a few fields
   are actually taken from the clicked row.
5. Client Detail "Metadata" card (team/owner/repo/pager) and the "Authorized secrets /
   Reads·24h / Active sessions" tiles mix a couple of real fields with entirely
   made-up/derived-from-name display logic — there is no real per-client metadata or
   per-client read-count aggregate in the data model as-is.
6. `ClientKeys`'s "Create API key" button and its `reveal`-modal state are wired in code
   but never actually triggered (dead code path) — decide the real create-flow from
   scratch (likely mirroring the client-creation "shown once" pattern).
7. Audit log's `LiveBadge` ("streaming · 24 / min") is cosmetic only on that page (no
   interval updates it), unlike Overview's genuinely-animating `LiveTail` — the real
   product should decide whether Audit log also gets a true live tail.
8. Provider `ProviderHealth` card fields (Initialised/Sealed/Token TTL/Reads/Failed
   reads/Avg latency) are static constants for every provider, not read from the
   selected provider's real state.
9. Almost every button that isn't described above as functional ("Refresh", "Test all",
   "Add provider", "Import"/"Import CSV", "Discard"/"Save changes" on Providers,
   "Revoke all active" sessions, "Inspect" session, "Export JSONL", "Stream", role
   assign/revoke, path-rule grant/revoke, secret ACL toggle, environment/role
   create-and-attach modals) only mutates **local React state** or does nothing — none
   of it persists or calls a backend, since the mockup has none. All of these need real
   mutation endpoints in the finished product.
10. Routing is entirely in-memory (`useState` route object) with no URL sync — no deep
    linking, no browser back/forward, no shareable links to a specific client/tab. This
    is a deliberate simplification for a static mockup; the real dashboard should almost
    certainly use real URL-backed routing.

---

## 8. Screenshot index

All captured at 1440×900 from the live mockup (`examples/mockup/AgentKeeper
Console.html` served locally), stored in `docs/dashboard-parity/screenshots/`:

| # | File | Description |
|---|---|---|
| 01 | `01-overview-light.png` | Overview, light theme |
| 02 | `02-overview-dark.png` | Overview, dark theme |
| 03 | `03-tweaks-panel.png` | Tweaks panel open (Theme/Density/Accent controls) |
| 04 | `04-clients-list-light.png` | Clients list, light |
| 05 | `05-clients-list-dark.png` | Clients list, dark |
| 06 | `06-clients-add-modal.png` | Register-client modal |
| 07 | `07-clients-created-modal-mcp.png` | Client-created modal, "MCP config" tab |
| 08 | `08-clients-created-modal-http.png` | Client-created modal, "HTTP / curl" tab |
| 09 | `09-clients-created-modal-nextsteps.png` | Client-created modal, "Next steps" tab |
| 10 | `10-client-detail-overview-light.png` | Client detail, Overview tab, light |
| 11 | `11-client-detail-overview-dark.png` | Client detail, Overview tab, dark |
| 12 | `12-client-detail-roles.png` | Client detail, Roles tab |
| 13 | `13-client-detail-paths.png` | Client detail, Path rules tab |
| 14 | `14-client-detail-sessions.png` | Client detail, Sessions tab |
| 15 | `15-client-detail-keys.png` | Client detail, API keys tab |
| 16 | `16-client-detail-audit.png` | Client detail, Audit trail tab |
| 17 | `17-environments-light.png` | Environments, light |
| 18 | `18-environments-dark.png` | Environments, dark |
| 19 | `19-environments-staging-selected.png` | Environments, Staging card selected |
| 20 | `20-environments-new-modal.png` | New-environment modal |
| 21 | `21-roles-list-light.png` | Roles list, light |
| 22 | `22-roles-list-dark.png` | Roles list, dark |
| 23 | `23-roles-detail-modal.png` | Role detail/edit modal |
| 24 | `24-secrets-light.png` | Secrets page (path tree + detail + ACL matrix), light |
| 25 | `25-secrets-dark.png` | Secrets page, dark |
| 26 | `26-secrets-value-revealed.png` | Secrets page, value field revealed |
| 27 | `27-secrets-new-modal.png` | New-secret modal |
| 28 | `28-providers-openbao-light.png` | Providers, OpenBao config, light |
| 29 | `29-providers-openbao-dark.png` | Providers, OpenBao config, dark |
| 30 | `30-providers-test-connection-modal.png` | Test-connection modal |
| 31 | `31-providers-file-config.png` | Providers, Filesystem config |
| 32 | `32-audit-log-light.png` | Audit log, light |
| 33 | `33-audit-log-dark.png` | Audit log, dark |
| 34 | `34-audit-event-modal.png` | Audit event detail modal (JSONL payload) |
| 35 | `35-overview-compact-density.png` | Overview, compact density mode |
