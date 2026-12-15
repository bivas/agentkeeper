# AgentKeeper Dashboard — Mockup Parity: Gaps & Milestones

**Goal:** make the real dashboard at `web/dashboard/` look and behave **exactly** like the
static mockup in `examples/mockup/`, with **all data wired to real backends**.

This roadmap consolidates four parallel analyses. Read the detailed reports for evidence:

- [`A-target-spec.md`](./A-target-spec.md) — authoritative target spec of the mockup (+ 35 screenshots in [`screenshots/`](./screenshots/))
- [`B-current-frontend.md`](./B-current-frontend.md) — inventory of the current `web/dashboard/` app
- [`C-backend-data.md`](./C-backend-data.md) — backend/API data-availability matrix
- [`D-design-build.md`](./D-design-build.md) — design-system, theming & build/deploy parity

**GitHub tracking:** meta epic [#45](https://github.com/bivas/agentkeeper/issues/45) → 7 milestone
epics [#46–#52](https://github.com/bivas/agentkeeper/issues/45) → 34 child issues (#53–#86), all
labelled `dashboard-parity`. See §7 for the epic/child map and the parallel-track plan.

---

## 1. Executive summary

The mockup is a **7-page admin console** (Overview, Clients, Environments, Roles, Secrets,
Providers, Audit) with a bespoke oklch design system (light/dark, comfy/compact density,
4 accent presets), a live-streaming audit tail, sparkline KPIs, and a per-secret role
permission matrix.

The real app today ships **3 routes** (`/users` ≈ Clients, `/sessions`, `/audit`) on a
**completely default Mantine theme** (no dark mode, no density, no accent, no custom fonts).

Two independent workstreams drive the effort, and **the backend is the critical path**:

- **Frontend** — 5 of 7 pages missing, and the design system is effectively a from-scratch
  build. Large but well-bounded; no build/deploy/K8s changes needed (§6).
- **Backend/data** — several entities the mockup shows **do not exist anywhere** (Providers
  API, Environments, secrets listing/versioning, per-secret role ACL matrix), and **there is
  no metrics/time-series backend at all**, which blocks every sparkline and every
  "most-accessed / top-by-rate" leaderboard. This is the dominant risk and long pole.

A realistic path is to **ship visual parity + real data on the cheap slices first**, and
sequence the expensive backend concepts (metrics, secrets ACL, providers/environments) into
their own milestones.

---

## 2. Page-level status matrix

| Mockup page | Current status | Current route/module | Primary gap |
|---|---|---|---|
| **Overview** | ❌ Missing | — | Whole page + aggregate metrics + sparklines + leaderboards backend |
| **Clients** | 🟡 Partial | `/users` (`features/users`) | List + tabbed detail exist; needs restyle, `env` field, per-client aggregates, mockup layout |
| **Environments** | ❌ Missing | — | Whole page **and** a net-new backend domain concept |
| **Roles** | ❌ Missing (page) | only a per-client tab | Global page; list exists in BFF, create/delete exist upstream (unwired); description/builtin/scope missing |
| **Secrets** | ❌ Missing (page) | only a "Credentials" create-flow tab | Whole page + secrets listing/versioning + per-secret role ACL matrix (hard) |
| **Providers** | ❌ Missing | — | Whole page + net-new Providers API (only static per-process config exists) |
| **Audit log** | ✅ Present | `/audit` (`features/audit`) | Most mature module (filters, saved views, live tail, export); restyle + field parity |
| _Sessions_ (not one of the mockup's 7) | ✅ Present | `/sessions` | Mockup folds sessions into client-detail; decide keep-as-route vs. relocate |

> Legend: ✅ present · 🟡 partial · ❌ missing

---

## 3. Frontend gaps

**Stack (already in place):** React 19 + TypeScript, Vite 7, `react-router-dom` v7 data
router, SWR v2 + Zod-validated fetch boundary (`useValidatedSWR` / `apiMutate`), **Mantine v8**
for components + **Tailwind v4** (layout utilities only, preflight disabled), Vitest + Testing
Library. `recharts`, `@xyflow/react`, `dagre`, `framer-motion`, `react-markdown` are installed
but currently unused (recharts is useful for sparklines).

**Reusable building blocks** to leverage for every new page:
`lib/url/filterState.ts` (URL-synced filters), `lib/api/fetcher.ts` + `useValidatedSWR`,
`lib/api/mutate.ts` (`apiMutate`/`runMutation` — the current pattern; avoid the legacy
duplicate `lib/api/mutation.ts`), `lib/storage/preferences.ts`, and shared dialogs
`ConfirmDialog` / `TypedConfirmationDialog` / `OneTimeSecretDialog` / `CopyableId`.
The **`audit` feature is the best reference implementation** to copy from.

**Missing UI (page-level):** Overview, Environments, Roles (page), Secrets (page), Providers.

**Missing UI (shell & primitives):** bespoke Sidebar (nav + live counts + env pill),
Topbar (breadcrumbs + SystemHealth pill + search + notifications), and an "Appearance"
surface for theme/density/accent (the mockup's dev-only "Tweaks" panel concept, productized).

**Notes:**
- `web/dashboard/prototype/` is reference-only (excluded from lint/build) and is an **earlier,
  non-identical** iteration. Treat `examples/mockup/` as authoritative.
- Testing convention: mirrored `tests/` tree, integration-style (`render()` + memory router +
  real `MantineProvider`), `fetch`-level mocking, `data-testid` = `<feature>-<state>-state`,
  70%/50% coverage gate.

---

## 4. Design-system gaps

**Target (mockup):** a ~35-variable **oklch** CSS custom-property token set on `:root`
(surface/text/border ladders, semantic ok/warn/danger/info each with a "soft" pair, swappable
accent). Theming is attribute-driven — `data-theme="light|dark"` and
`data-density="comfy|compact"` on `<html>` re-derive everything in CSS; a 4-preset accent
(teal/blue/violet/amber) is applied at runtime via `style.setProperty`. Typography is
**Inter** (400–700) + **JetBrains Mono** (pervasive for IDs/timestamps/numerics), base
13px / 1.45. ~20 component-style families (cards, stat tiles w/ sparklines, `.t` tables,
badges/chips, buttons, sidebar/topbar, event rows, provider banners, permission matrix,
modals, tree view, live-pulse indicators).

**Current:** `createTheme({})` is fully default — **zero custom tokens, no oklch, no dark
mode, no density, no accent, no custom fonts (Inter/JetBrains Mono not loaded), no CSS
Modules.** `index.css` is ~7 lines. This is a from-scratch design-system build, but Mantine v8's
CSS-variable / `cssVariablesResolver` + built-in color-scheme mechanism is well-suited to
receive the mockup's spec.

**Design-system checklist:**
1. Token layer: port the oklch variables into a Mantine `cssVariablesResolver` (+ raw CSS vars).
2. Theme/density/accent runtime switching + persistence (via `lib/storage/preferences.ts`).
3. Load fonts (Inter + JetBrains Mono; self-hosted npm package preferred over Google Fonts CDN).
4. Build/restyle ~18 primitives: Card, Stat+Spark, Table styling pass, Badge/Chip tone system,
   Button variants, Sidebar, Topbar, EventRow/LiveTail, ProviderBanner, PermissionMatrix,
   Tree view, Drawer/Modal/Tabs/Switch restyle, live-pulse indicators. Most Mantine primitives
   exist and just need styling; several (stat tiles, sparklines, event rows, provider banner,
   permission matrix, tree view) are net-new.

---

## 5. Backend / data gaps (critical path)

**Current dashboard-api surface:** `GET/POST /api/users`, `GET/DELETE /api/users/{id}`,
`POST/DELETE /api/users/{id}/roles[/{roleId}]`, `POST/DELETE /api/users/{id}/path-rules[/{ruleId}]`,
`POST/DELETE /api/users/{id}/api-keys[/{keyId}]`, `POST /api/users/{id}/credentials`,
`POST /api/users/{id}/sessions/revoke-all`, `GET /api/sessions` (grouped/flat),
`DELETE /api/sessions/{id}`, `GET /api/roles`, `GET /api/me`, `GET /api/audit/events`
(+`after_id` live-tail), `GET /api/audit/events/export` (CSV/JSONL), `/healthz`, `/readyz`.
**No routes exist for providers, environments, secrets, or role create/delete.**

### Data-availability matrix

| Entity / metric | Status | Source / notes |
|---|---|---|
| Clients core fields, status, sessions count | ✅ Available | dashboard-api |
| Client `roles[]`, `apiKeys` count, `lastSeen` (in list) | 🟠 Upstream-only | needs bounded fan-out on list (pattern already used for session counts) |
| Client `env` | 🔴 Missing | no environment concept exists |
| Roles list | ✅ Available | `GET /api/roles` |
| Role create / delete | 🟠 Upstream-only | client-admin supports it; never proxied |
| Role `description` / `builtin` / `scope` | 🔴 Missing | not modeled |
| Providers (all fields, health) | 🔴 Missing | only static per-process config; no API |
| Environments (all fields) | 🔴 Missing | net-new domain concept everywhere |
| Secrets listing / metadata / version / rotation | 🔴 Missing | providers only support point `Get(path)`; KV v2 versioning never called |
| Per-secret role permission matrix (`allow`) | 🔴 Missing | authz is client-scoped, not role-scoped; **no reverse index** |
| Path rules pattern/type/grantedAt, grant/revoke | ✅ Available | `grantedBy` 🟠 persisted but not serialized |
| Sessions core fields, revoke | ✅ Available | `source` 🔴 missing · `tokenHash` 🟡 persisted (SHA-256), not exposed |
| API keys core fields, create/revoke | ✅ Available | `createdBy` 🔴 missing; "rotate" = compose revoke+create |
| Audit event fields | ✅ Available | `actor.role` singular is a mapping nuance (schema has `roles[]`) |
| Overview counts (active clients, live sessions, denied/error 24h) | 🟡 Derivable | client-side counting today; no aggregate endpoint |
| Secrets-under-management count | 🔴 Missing | depends on secrets listing |
| Sparkline time series (all 4 KPIs) | 🔴 Missing | **no metrics/time-series backend anywhere** |
| Most-accessed secrets (reads, last access) | 🔴 Missing | raw `secret.access` events exist; no group-by/aggregation |
| Top clients by req/min | 🔴 Missing | same — needs aggregation over audit stream |

> ✅ available · 🟡 derivable client-side · 🟠 exists upstream, unwired · 🔴 net-new backend work

### The five hardest backend problems
1. **No metrics/time-series backend** — all 5 services default OpenTelemetry to stdout/none.
   Blocks every sparkline. Needs a metrics store (e.g. Prometheus) + query endpoint, or a
   new rollup table.
2. **No aggregation/group-by in client-auditor** — blocks most-accessed-secrets and
   top-clients-by-rate even though raw events carry path/actor/provider.
3. **Providers & Environments are entirely new domain concepts** — no tables, no structs
   beyond static broker config, no endpoints.
4. **Per-secret role ACL matrix has no reverse index** — today's model answers "can client X
   read path Y", not "which roles may read path Y". May need a data-model rethink.
5. **Secrets listing/versioning/rotation don't exist** — providers only do point `Get(path)`;
   OpenBao KV v2 versioning is never invoked.

**Cheap, well-bounded backend wins:** proxy client-admin's existing role create/delete;
serialize the already-persisted `grantedBy`; add `createdBy` to API keys; extend the
bounded-fan-out to populate roles/apiKeys/lastSeen on the client list; add aggregate count
endpoints for the Overview KPIs.

---

## 6. Build / deploy / runtime config

The frontend/nginx build needs no changes for parity work, but the **backend-facing deployment does**: the new provider-health and test-connection relays (#77, #79, #198) require explicit network wiring that the current manifests do not provide:
- `deploy/kustomize/dashboard/base/networkpolicy.yaml` allows `dashboard-api` egress only to client-admin (8081), session-manager (8082), client-auditor (8088) and DNS. Add egress to `secret-broker` on TCP 8080.
- `deploy/kustomize/secret-broker/base/networkpolicy.yaml` admits ingress only from pods labelled `role: broker-client`. The `dashboard-api` Deployment lacks that label (client-admin, secret-broker and session-manager carry it), so add `role: broker-client` to the `dashboard-api` pod template.
- Kind/e2e overlays inherit both base policies; verify with the render gate and an e2e smoke call to the broker from `dashboard-api`.

Vite 7 + Node 22 → multi-stage Docker → **nginx** serves
the SPA and reverse-proxies `/api/` to `DASHBOARD_API_URL` (templated at container start via
`envsubst`, not build-time), so one image works across environments. The frontend calls a
hardcoded same-origin `/api` (`src/config/runtime.ts`). K8s has separate `dashboard-web` /
`dashboard-api` (BFF) Deployments/Services + Ingress + NetworkPolicy. **New BFF endpoints slot
into the existing `/api/` proxy automatically**; the only possible build change is adding a
self-hosted-fonts npm package.

---

## 7. Milestones

Sequenced by dependency and value. Each milestone is independently shippable. FE = frontend,
BE = backend. Effort is relative (S/M/L/XL), not calendar time.

### M0 — Design-system + app-shell foundation `[FE · L]` — epic #46
`#53` tokens · `#54` theme/density/accent · `#55` fonts · `#56` sidebar · `#57` topbar · `#58` appearance · `#59` primitives
Unblocks visual parity for **every** page.
- Port oklch tokens into Mantine `cssVariablesResolver`; add light/dark, comfy/compact density,
  4 accent presets; persist via preferences; load Inter + JetBrains Mono.
- Build the shell: Sidebar (nav + live counts + env pill), Topbar (breadcrumbs + SystemHealth +
  search + notifications), and an "Appearance" settings surface.
- Build shared styled primitives (Card, Stat, Table pass, Badge/Chip, Button variants, Drawer/Modal).
- **Exit:** existing 3 routes render inside the new shell and pass the theme/density/accent toggles.

### M1 — Restyle existing pages to pixel-parity `[FE · M]` — epic #47
`#61` audit · `#70` clients list · `#63` client-detail tabs · `#66` LiveTail/EventRow · `#68` relocate sessions
- Restyle **Audit log** (closest to done) and **Clients/Users** list + tabbed detail to match
  the mockup layouts (§A-target-spec). Add the `LiveTail`/`EventRow` and audit event-detail modal styling.
- Decide **Sessions** placement: mockup folds sessions into the client-detail "Sessions" tab —
  relocate accordingly (keep `/sessions` as an optional power-user route if desired).
- **Depends on:** M0. **Data:** already available.

### M2 — Cheap backend wins + Roles page `[FE+BE · M]` — epic #48
BE: `#60` proxy role create/delete · `#62` role description/builtin/scope · `#69` grantedBy/createdBy · `#65` client-list fan-out — FE: `#64` Roles page
- BE: proxy role create/delete; add role `description`/`builtin`/`scope` (or stub if not modeled);
  serialize `grantedBy`; add `createdBy` on API keys; extend client-list fan-out
  (roles/apiKeys/lastSeen).
- FE: build the global **Roles** page (list + create/edit modal). Fill in client-detail parity
  gaps enabled by the new fields.
- **Depends on:** M0.

### M3 — Overview page (counts first, then metrics) `[FE+BE · L]` — epic #49
M3a: `#67` count endpoints · `#71` KPI tiles + providers card + live tail — M3b: `#72` metrics/time-series backend · `#73` audit aggregation · `#75` sparklines + leaderboards
- **M3a `[S]`:** aggregate-count endpoints (active clients, live sessions, denied/error 24h,
  secrets-under-management once M4 lands) → Overview KPI tiles **without** sparklines; static
  Providers card (from M5) or placeholder; live audit tail (reuse M1 `LiveTail`).
- **M3b `[XL]`:** stand up a **metrics/time-series backend** (wire OTel → Prometheus or a rollup
  table) + query endpoints for the 4 sparkline series; add an **audit aggregation** endpoint
  (group-by) to power "most-accessed secrets" and "top clients by req/min".
- **Depends on:** M0; M3b is the single biggest backend investment.

### M4 — Secrets page + per-secret role ACL matrix `[FE+BE · XL]` — epic #50
BE: `#74` secrets listing/metadata · `#76` reverse role→path ACL index · `#78` value reveal/rotate (opt) — FE: `#80` Secrets page · `#81` permission matrix + effective-access
- BE: secrets **listing** per provider + metadata (version, updatedAt, rotated); a **reverse ACL
  index** to compute "which roles may read path Y" (the mockup's `allow` map) and
  "clients with effective access"; optional value reveal + rotate.
- FE: provider tabs, collapsible path tree, value reveal, **permission matrix**, effective-access table.
- **Depends on:** M2 (roles), M5 (providers) ideally; hardest data-model work (§5, item 4–5).

### M5 — Providers page `[FE+BE · L]` — epic #51
BE: `#77` providers inventory + health API · `#79` test-connection diagnostic — FE: `#82` Providers page
- BE: expose provider inventory + health (OpenBao vs Filesystem config, connection/auth/TLS,
  test-connection diagnostic). Promote static per-process config into a queryable API.
- FE: provider switcher, per-type config panels, health card, test-connection modal.
- **Depends on:** M0. Feeds the Overview Providers card (M3) and Secrets provider tabs (M4).

### M6 — Environments page `[FE+BE · L]` — epic #52
BE: `#83` environment model + storage · `#84` associations + client env field — FE: `#85` Environments page · `#86` sidebar env pill
- BE: introduce the **environment** domain concept (id/name/description/color/providers[]),
  associate clients/roles/providers with environments, add the client `env` field.
- FE: scoping explainer, root-roles card, per-env selector, provider/scoped-role management;
  wire the sidebar env pill.
- **Depends on:** M2 (roles), M5 (providers). Touches the most existing code (adds a scoping
  dimension across clients/roles/providers).

### Implementation order & parallel tracks

Run **two tracks concurrently**. The **frontend (FE) track** is gated on M0; the **backend (BE)
track** is *not* — its hardest, longest-pole items have **no dependency on M0** and should start
on day one so they are ready when the FE pages need them.

**Critical path:** M0 (#46) → then everything else. The single longest pole is the metrics/
time-series backend (#72), so kick it off immediately in parallel with M0.

| Wave | Frontend track (gated on M0 #46) | Backend track (starts immediately, in parallel) |
|---|---|---|
| **0 — Foundation** | **M0** #46 (tokens/theme/fonts/shell/primitives) | Long-pole backends with **no M0 dep**: metrics infra **#72**, audit aggregation **#73**, secrets listing **#74** + reverse ACL **#76**, providers inventory **#77** + test-conn **#79**, env model **#83**; plus cheap wins **#60 #62 #69 #65** |
| **1** | **M1** restyle #61 #70 #63 #66 #68 | continue #72; env associations **#84**; secret value/rotate **#78** |
| **2** | **M2** Roles page #64 · **M5** Providers page #82 · **M3a** Overview shell #71 (needs #67) | #67 count endpoints; finish #77/#79 so #82 unblocks |
| **3** | **M4** Secrets page #80 #81 · **M3b** sparklines+leaderboards #75 | finish #74/#76 (→ #80/#81) and #72/#73 (→ #75) |
| **4** | **M6** Environments page #85 #86 | finish #83/#84 (→ #85/#86) |

**Shippable-increment order (FE-visible):** M0 → M1 → M2 → M5 → M4 → M3 → M6.

**Can be done fully in parallel from day one** (no dependency on M0 or each other):
`#60`, `#62`, `#69`, `#65` (M2 BFF wiring) · `#72` (metrics infra — start ASAP) · `#73` (audit
aggregation) · `#74` + `#76` (secrets listing + reverse ACL) · `#77` + `#79` (providers backend) ·
`#83` (env model). These are the backend long poles; front-loading them removes the risk that FE
pages finish first and sit blocked on missing data.

**Hard dependency edges to respect:**
- Every FE page/component → **M0 #46**.
- Roles page `#64` → `#60`/`#62`. Overview shell `#71` → `#67` + LiveTail `#66`.
- Overview sparklines/leaderboards `#75` → `#72` + `#73`.
- Providers page `#82` → `#77` (+`#79` for the test-connection modal).
- Secrets page `#80`/matrix `#81` → `#74` + `#76`; provider tabs also want `#77` (M5).
- Environments page `#85`/pill `#86` → `#83` + `#84`, and lean on roles (M2) + providers (M5).

---

## 8. Prototype-only shortcuts — do NOT copy verbatim

Per §7 of [`A-target-spec.md`](./A-target-spec.md), several mockup behaviors are demo shortcuts,
not product requirements:
- Hardcoded "most-accessed secrets" / "top clients by req/min" / sparkline arrays.
- Fake, always-identical revealed secret values.
- The live tail streams **synthetic** random events on a 2.6s timer (real version = poll
  `GET /api/audit/events?after_id=` as the existing `useLiveTail` already does).
- Non-persisting mutations and dead "create API key" path.
- The "Tweaks" panel is dev tooling; productize the concept as an Appearance settings section.
- `actor.role` (singular) in mock audit vs `roles[]` in the real schema — mapping nuance.

---

## 9. Reference

- Target screenshots: [`screenshots/`](./screenshots/) (light+dark for all 7 pages, client-detail
  tabs, modals, permission matrix, live tail, compact density).
- Authoritative field-by-field data model: §5 of [`A-target-spec.md`](./A-target-spec.md).
- Endpoint-by-endpoint availability: [`C-backend-data.md`](./C-backend-data.md).
