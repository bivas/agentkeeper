# Agent D — Design System / Theming + Build/Deploy/Runtime-Config Gap Analysis

Scope: `examples/mockup/` (target visual system) vs. `web/dashboard/` (real app), plus build/deploy/runtime wiring. Companion reports from other agents cover the mockup page spec, current frontend feature inventory, and backend APIs.

---

## 1. Mockup design-token & theming system (source of truth for parity)

### 1.1 Token set (`examples/mockup/styles.css`, `:root`)

All colors are defined in **oklch()** color space (perceptually uniform lightness — this is *why* dark mode and accent swapping look correct at a glance; naively converting to hex/rgb will lose that property unless equivalent oklch values are preserved).

| Group | Tokens | Notes |
|---|---|---|
| Neutrals (surfaces) | `--bg`, `--surface`, `--surface-2`, `--surface-3` | 4-step surface elevation ladder, cool-gray hue (`240` in light, `250` in dark) |
| Borders | `--border`, `--border-strong` | two-step border weight |
| Text | `--text`, `--text-2`, `--text-3`, `--text-faint` | 4-step text-emphasis ladder |
| Accent | `--accent`, `--accent-soft`, `--accent-strong`, `--accent-fg` | swappable at runtime (see §1.3) |
| Semantic | `--ok`/`--ok-soft`, `--warn`/`--warn-soft`, `--danger`/`--danger-soft`, `--info`/`--info-soft` | each has a "soft" background pair for badges |
| Density | `--row-h` (40px/32px), `--gap` (16px/12px) | overridden by `[data-density="compact"]` |
| Radius | `--radius` (8px), `--radius-sm` (6px) | not density-dependent |
| Type | `--font-sans` (Inter…), `--font-mono` (JetBrains Mono…) | see §1.4 |

Dark mode (`[data-theme="dark"]`) redefines every color token (not just inverting lightness — hue/chroma also shift slightly for the accent/semantic colors to stay readable on dark surfaces). This is a **full token override block**, not a CSS `filter: invert()` or opacity trick.

Density (`[data-density="compact"]`) only overrides `--row-h` and `--gap` — a very small, surgical override, meaning most spacing in the app is either hard-coded per-component (in px, not tied to `--gap` uniformly) or intentionally left unaffected by density.

### 1.2 Theme mechanism

- Both `data-theme` and `data-density` are **attributes on `<html>`** (`document.documentElement.dataset.theme/.density`), not React context values threaded through components. Any component can be theme-aware purely via CSS attribute selectors (`[data-theme="dark"] .foo { … }`), with zero JS-side theme prop drilling.
- Only a handful of rules need dark-specific overrides beyond the token redefinition (e.g. `.nav a.active` text color, `.badge.accent` text color, `.tree-row.active` text color) — proof that a well-built token layer minimizes the amount of `[data-theme="dark"]`-scoped CSS needed elsewhere.

### 1.3 Accent-color system (`app.jsx`)

```12:18:examples/mockup/app.jsx
const ACCENT_PRESETS = {
  // Map a hex to an oklch accent triple
  "#1aa7b3": { a: "oklch(0.65 0.11 200)", strong: "oklch(0.55 0.13 200)", soft: "oklch(0.94 0.025 200)" }, // teal
  "#5b8def": { a: "oklch(0.66 0.13 250)", strong: "oklch(0.56 0.15 250)", soft: "oklch(0.94 0.03 250)" }, // blue
  "#9b7dff": { a: "oklch(0.66 0.14 290)", strong: "oklch(0.56 0.16 290)", soft: "oklch(0.95 0.03 290)" }, // violet
  "#e8744f": { a: "oklch(0.68 0.15 45)",  strong: "oklch(0.58 0.17 45)",  soft: "oklch(0.96 0.04 45)"  }, // amber/orange
};
```

- Default accent is **teal** (`#1aa7b3` → `oklch(0.65 0.11 200)`), 4 presets total (teal / blue / violet / amber-orange).
- `applyTweaks(t)` sets `data-theme`, `data-density` on `<html>`, and imperatively overrides `--accent`, `--accent-strong`, `--accent-soft` via `style.setProperty` (inline style wins over the stylesheet's `:root` values). **Note**: the same oklch triple is used for both light and dark theme in the mockup's accent presets — only the base neutral/semantic tokens differentiate light vs. dark; the accent presets are theme-agnostic in this implementation (a simplification worth deciding whether to preserve or improve for parity).
- `--accent-fg` (the text/icon color placed *on* an accent-colored surface, e.g. primary buttons, brand mark) is **not** part of the swappable preset — it stays a fixed near-white/near-black per theme. This must be preserved so button/brand-mark text stays legible under any accent color.
- The **Tweaks panel** (`tweaks-panel.jsx`) is prototyping-only tooling (a floating dev-mode overlay for the mockup authoring environment, with `postMessage` protocol to a host app) — **not a shippable dashboard feature**. However, the *concept* it exposes (theme / density / accent as user-configurable, persisted preferences) is a legitimate product feature worth deciding on for the real dashboard (e.g. an "Appearance" section in settings), even if the floating-panel UI chrome itself should not be ported verbatim.

### 1.4 Typography

- Fonts loaded via Google Fonts in `AgentKeeper Console.html`:

```html
<link href="https://fonts.googleapis.com/css2?family=Inter:wght@400;500;600;700&family=JetBrains+Mono:wght@400;500;600&display=swap" rel="stylesheet"/>
```

- `--font-sans: "Inter", ui-sans-serif, system-ui, ...` — used for all body/UI text, weights 400/500/600/700 actually used (600 for headings/labels, 500 for emphasis, 700 for the brand mark glyph).
- `--font-mono: "JetBrains Mono", ui-monospace, ...` — used pervasively for anything ID-like or numeric: UUIDs (`.uuid`), correlation IDs, table numeric columns (`font-variant-numeric: tabular-nums` on `.num`), event-row time/action/target, tree view, code/`<code>`, nav item counts, badge counts, kbd hints, provider-banner logo glyph, matrix cell labels.
- Base body font-size is **13px** (small, information-dense UI), line-height 1.45. `font-feature-settings: "cv11","ss01","ss03"` (Inter's stylistic sets for straighter numerals/alternate glyphs) is set globally; mono text uses `"zero","ss01"` (slashed zero).
- Letter-spacing is used deliberately for hierarchy: tight negative tracking on headings/brand (`-0.02em`/`-0.01em`), wide positive tracking on uppercase micro-labels (`0.04–0.08em` on nav-section headers, stat labels, table headers, badges' uppercase text).

### 1.5 Key component styles to replicate

| Component | Mockup class(es) | Key visual traits |
|---|---|---|
| App shell/layout | `.app` (232px sidebar + 1fr main, 100vh grid) | fixed non-scrolling shell, only `.content` and `.nav` scroll |
| Sidebar | `.sidebar`, `.sidebar-head`, `.brand-mark`, `.env-pill`, `.nav`, `.nav-section`, `.nav a[.active]`, `.sidebar-foot`, `.avatar` | brand mark = gradient accent square w/ initials; env-pill = clickable environment switcher w/ health dot; nav active state = accent-soft bg + accent-strong text |
| Topbar | `.topbar`, `.crumbs`, `.search`, `.kbd`, `.icon-btn` | 52px height; breadcrumbs; search box w/ `⌘K`-style kbd hint; icon buttons |
| Cards | `.card`, `.card-head`, `.card-body[.tight]` | header/body split, optional zero-padding body for tables inside cards |
| Stat tiles | `.stats` (4-col grid), `.stat`, `.stat .label/.val/.delta[.up/.down]/.spark` | uppercase micro-label, large 26px value, delta arrow colored by direction, embedded sparkline |
| Tables | `table.t`, sticky `th`, `td.num`/`td.actions`, `tr.no-hover`, row-hover bg | density-driven row height via `--row-h`; hover highlights whole row |
| Badges | `.badge[.ok/.warn/.danger/.info/.accent]` w/ `.dot` | pill shape, soft-bg + solid-text semantic coloring, small leading dot |
| Chips | `.chip` w/ `.close` | rounded pill with optional dismiss "×" |
| Buttons | `.btn[.primary/.danger/.ghost][.sm]` | bordered default, filled primary (accent bg), ghost = borderless/transparent |
| Code/mono | `code`/`.code`, `.uuid` | mono font on tinted background chip |
| Tabs | `.tabs button[.active]` w/ `.count` | underline-on-active (2px accent bottom border), mono count badge |
| Forms | `.field`, `.input`/`.select`/`.textarea`, focus ring via `box-shadow: 0 0 0 3px var(--accent-soft)` | consistent focus treatment across all form controls |
| Toggle switch | `.toggle[.on] .thumb` | custom (non-native) switch, animated thumb translate |
| Event row (audit/live tail) | `.event-row` (5-col grid: time/actor/action/target/badge) | mono for time/action/target, `tailIn` keyframe animation for newly-arriving live rows |
| Sparkline | `.spark path.line`/`.area` (SVG) | stroke = `--accent`, area fill = `--accent-soft` |
| Provider banner | `.provider-banner`, `.logo`, `.meta/.title/.desc` | 40px mono-glyph logo tile + title/desc |
| Permission/ACL matrix | `.matrix`, `.matrix-row[.head]`, `.matrix-cell`, `.checkbox[.on/.partial]` | grid of custom checkboxes (tri-state: on/partial/off) per role×resource |
| Modal | `.modal-back` (blurred backdrop), `.modal`, `.modal-head/.body/.foot` | 520px width, big soft box-shadow, Escape-to-close |
| Tree view (path rules) | `.tree`, `.tree-row[.active]`, `.indent`, `.count` | mono, indent-per-depth, active state matches nav |
| Live/pulse indicators | `.live .dot` (`pulse` keyframes), `Heartbeat`/`LiveBadge` (ECG SVG, `ekg` keyframes) | small CSS/SVG animations signaling "live" data |
| Detail/two-pane layouts | `.detail-grid` (320px + 1fr), `.two-pane` (1fr/1fr), `.kv-list` (key-value definition list) | consistent detail-page scaffolding |

Shared JS components backing these styles live in `examples/mockup/components.jsx`: `Avatar`, `StatusBadge`, `Spark`, `Pill`, `Tabs`, `Toggle`, `Modal`, `Field`, `CopyButton`, `Heartbeat`/`LiveBadge`, `Uuid`, `SystemHealth`, plus a 24-icon-strong inline SVG icon set (`I`).

---

## 2. Current dashboard styling (`web/dashboard/`)

### 2.1 Stack & convention

- **Mantine v8** for all component styling (buttons, inputs, tables, modals, notifications) + **Tailwind v4** for layout only (flex/grid/spacing), per `web/dashboard/CONTRIBUTING-styling.md` and the backing contract `specs/020-frontend-scaffold/contracts/styling-convention.md`.
- `src/index.css` is minimal — just Tailwind theme/utilities layers (no preflight/base, intentionally, so it doesn't clobber Mantine) plus Mantine's core/notifications stylesheets. **No custom CSS tokens, no `:root` variables, no oklch anywhere.**
- `main.tsx` calls `createTheme({})` — **a completely default, unconfigured Mantine theme**. No custom color palette, no custom accent, no custom font family, no custom radius/spacing scale.
- No CSS Modules anywhere in `src/` (confirmed via repo-wide glob) — styling is 100% Mantine component props (`color`, `variant`, `size`, `fw`, `c`, etc.) plus Tailwind utility classes for layout (e.g. `className="flex flex-col gap-4"`), with occasional inline `style={{ cursor: 'pointer' }}` escapes.
- No light/dark theme switching implemented (Mantine defaults to light `colorScheme`, no toggle wired up).
- No density concept (comfy/compact) exists.
- No accent-color system — Mantine's default blue is used implicitly wherever `color` isn't explicitly passed to a component.
- No custom fonts loaded — `index.html` has no `<link>` to Google Fonts; Mantine's default font stack (system UI) is in effect. No Inter, no JetBrains Mono anywhere in the dashboard.
- Component styling in practice (verified in `AuditTable.tsx`, `ClientTable.tsx`, `AppShell.tsx`): plain Mantine `<Table>`, `<Badge color="...">`, `<Button variant="...">`, `<Text size="sm">`, wrapped in Tailwind flex/gap utility divs. Layout is generic Mantine `AppShell` (header 60px + navbar 240px) rather than the mockup's bespoke 232px sidebar / 52px topbar / brand-mark / env-pill treatment.

### 2.2 Distance from the mockup system

This is effectively a **from-scratch design-system build**, not a refinement:

1. **No token layer exists at all.** The mockup's ~35 CSS custom properties (oklch-based, themeable) have zero counterpart. Mantine's own theme object (`theme.colors`, `theme.other`, `theme.radius`, etc.) is untouched (`createTheme({})`), so there isn't even an intermediate token abstraction to bridge from.
2. **No theme/density/accent runtime switching infrastructure.** Nothing reads/writes a `data-theme`/`data-density` attribute or persists a preference; Mantine's `colorScheme` mechanism (which is the natural place to hook this in v8) is unused.
3. **Typography mismatch.** Wrong (default system) font family entirely; no mono font loaded for IDs/timestamps/code (mockup uses `--font-mono` extensively — current dashboard has no equivalent, e.g. `CopyableId`/correlation-id cells just use `ff="monospace"` as a generic CSS fallback rather than JetBrains Mono).
4. **Component visual language differs structurally**, not just cosmetically: generic `AppShell` layout vs. the mockup's specific sidebar/topbar/env-pill/brand-mark composition; plain Mantine `<Badge>`/`<Table>` defaults vs. the mockup's specific badge dot-indicator/soft-bg semantic system and sticky-header/hover-row table treatment; no stat-tile, sparkline, event-row, provider-banner, permission-matrix, or tree-view primitives exist yet in the codebase at all (confirmed no matches for these concepts in `src/features/*/components/`).
5. One thing that *is* aligned: the "Mantine owns component look, Tailwind owns layout" split is actually a reasonable foundation to build the token layer on — Mantine v8 fully supports theme-level CSS variables (`theme.other`, `cssVariablesResolver`, `theme.colors` per-shade arrays) that can be populated with values derived from (or matching) the mockup's oklch tokens, and Mantine's own dark-mode/`data-mantine-color-scheme` attribute mechanism is directly analogous to the mockup's `data-theme` pattern — so this isn't a fight against the existing architecture, it's populating theme config that was left empty.

---

## 3. Gap analysis — design-system work required for exact parity

### 3.1 Token infrastructure (foundation — do first)
- [ ] Port the full oklch token set from `examples/mockup/styles.css` `:root` (and `[data-theme="dark"]` block) into the app — either as raw CSS custom properties (simplest, most literal-parity route) layered alongside Mantine, or mapped into Mantine's `theme.colors`/`theme.other`/`cssVariablesResolver` (more "Mantine-native", lets Mantine components auto-consume them). **Recommendation: do both** — define the CSS custom properties as the single source of truth (easiest to diff against the mockup 1:1), then feed the same values into Mantine's theme via `cssVariablesResolver` so Mantine primitives (`Button`, `Badge`, etc.) pick them up automatically instead of needing per-component overrides.
- [ ] Wire `data-theme="light"|"dark"` onto `<html>` (or bridge to Mantine's native `data-mantine-color-scheme` + `useMantineColorScheme()` hook) with a persisted user preference (localStorage, matching mockup's implicit "sticky until changed" behavior).
- [ ] Wire `data-density="comfy"|"compact"` onto `<html>`, overriding `--row-h`/`--gap` (or the Mantine spacing scale equivalent), with a persisted preference.
- [ ] Build the 4-preset accent-color system (teal/blue/violet/amber → oklch triples for `--accent`/`--accent-strong`/`--accent-soft`, fixed `--accent-fg`), applied via `style.setProperty` on `<html>` or via Mantine's `primaryColor`/`primaryShade` + custom color array, persisted preference.
- [ ] Decide product placement for theme/density/accent controls (an in-app "Appearance" settings section is the natural real-product equivalent of the mockup's dev-only floating Tweaks panel — the Tweaks panel UI chrome itself should **not** be ported).

### 3.2 Typography
- [ ] Add Google Fonts `<link>` (or self-host) for **Inter** (400/500/600/700) and **JetBrains Mono** (400/500/600) in `index.html`.
- [ ] Set `--font-sans`/`--font-mono` tokens and apply as Mantine `theme.fontFamily`/`theme.fontFamilyMonospace` so `ff="monospace"` call sites (e.g. `CopyableId`, correlation-id cells) resolve to JetBrains Mono instead of the browser default.
- [ ] Set base body font-size to 13px / line-height 1.45 (Mantine default is larger) and add the `font-feature-settings` niceties (`cv11/ss01/ss03` sans, `zero/ss01` mono) globally.
- [ ] Audit all "ID-like" content (UUIDs, correlation IDs, timestamps, action/target strings, table numeric columns) and apply the mono font + `tabular-nums` consistently, matching the mockup's near-universal mono usage for machine-readable values.

### 3.3 Shared styled primitives to build (component checklist)
Currently **none of these exist** as reusable components in `web/dashboard/src`; each mockup page hand-rolls them from the shared CSS classes. To reach parity, build a shared primitive (Mantine-wrapped, token-driven) for each:

- [ ] **Card** (header/body split, `tight` no-padding-body variant) — likely a thin wrapper around Mantine `Paper`/`Card`.
- [ ] **Stat tile** (uppercase label, large value, delta w/ up/down coloring + arrow, embedded sparkline) — net-new, no Mantine equivalent.
- [ ] **Table** styling pass — sticky header, `--row-h`-driven row height, hover-row highlight, numeric-column alignment w/ tabular-nums, non-hover row variant — likely a `Table.classNames`/`styles` override on Mantine's `Table`, not a new component.
- [ ] **Badge** semantic variants (ok/warn/danger/info/accent, each with soft-bg + leading dot) — map onto Mantine `Badge` color/variant props + a small status→tone lookup (mockup's `StatusBadge`).
- [ ] **Chip** (dismissible pill) — Mantine has a `Chip`/`Pill` primitive; needs restyling to match tone.
- [ ] **Button variants** (default/primary/danger/ghost, `sm` size) — map to Mantine `Button` variant/color combinations once accent + danger tokens are wired.
- [ ] **Sidebar** (232px, brand mark, env-pill switcher, nav sections w/ active state + count badges, footer avatar/identity) — bespoke layout component, replacing/restyling the generic `AppShell.Navbar`.
- [ ] **Topbar** (52px, breadcrumbs, search w/ kbd hint, icon buttons, `SystemHealth` pill) — bespoke, replacing/restyling the generic `AppShell.Header`.
- [ ] **EventRow / LiveTail row** (5-col grid, mono time/action/target, `tailIn` animation for newly-arrived rows) — net-new; relevant to the Audit feature's live-tail behavior already present in `AuditTable.tsx`/`useOperator.ts`-adjacent code.
- [ ] **Spark / sparkline** (inline SVG line+area, accent-colored) — net-new (repo already has `recharts` as a dependency; decide whether to use a lightweight hand-rolled SVG like the mockup for visual fidelity + bundle size, or adapt `recharts`).
- [ ] **ProviderBanner** (logo tile + title/desc) — net-new.
- [ ] **PermissionMatrix** (tri-state on/partial/off checkbox grid) — net-new; relevant to `RolesSection.tsx`/path-rules if role×resource permission editing exists or is planned.
- [ ] **Drawer/Modal** — Mantine has native `Modal`/`Drawer` (already used, e.g. `AuditEventDrawer.tsx`); needs a styling pass (520px width, blurred backdrop, header/body/footer structure, Escape-to-close is already native to Mantine) rather than a net-new component.
- [ ] **Tabs** (underline-on-active w/ mono count badge) — Mantine has native `Tabs`; needs restyling pass.
- [ ] **Toggle switch** — Mantine has native `Switch`; needs restyling pass to match custom thumb/track look.
- [ ] **Tree view** (indented rows w/ active state, for path-rules) — net-new; relevant to `PathRulesSection.tsx`.
- [ ] **Kv-list** (definition-list key/value layout for detail panes) — simple layout primitive, Tailwind-grid-based.
- [ ] **CopyButton / Uuid display** — dashboard already has a `CopyableId` component (`src/components/CopyableId.tsx`); needs a styling pass to match `.uuid`/mono treatment rather than being net-new.
- [ ] **Live/pulse indicators** (`LiveBadge`, `Heartbeat` ECG SVG, `pulse` CSS keyframes) — net-new; relevant wherever "live" data is shown (audit live-tail, session activity).
- [ ] Icon set — mockup uses a small hand-rolled 24px-viewBox line-icon set (`components.jsx` `I`); dashboard already uses `@tabler/icons-react`. Decide: keep Tabler (likely fine, similar line-icon aesthetic, much larger selection) vs. porting the mockup's exact icon paths for pixel-exact icons — **recommend keeping Tabler** and just matching size/stroke-width (mockup uses 16px size, 1.6 stroke) unless a specific icon's silhouette diverges too much visually.

### 3.4 Cross-cutting note
Because Mantine v8 ships its own theming system that is structurally similar to what's needed (CSS-variable-driven, dark-mode attribute-driven), the recommended approach is to **treat the mockup's oklch token sheet as the spec and Mantine's `theme` + `cssVariablesResolver` as the implementation mechanism**, rather than fighting Mantine's defaults with heavy per-component overrides. This keeps the existing "Mantine owns components, Tailwind owns layout" convention intact while closing the visual gap.

---

## 4. Build / deploy / runtime-config

### 4.1 Build

- **Toolchain**: Vite 7 + `@vitejs/plugin-react` + `@tailwindcss/vite` (Tailwind v4's native Vite plugin, no PostCSS config file needed). TypeScript build gate: `tsc -b && vite build` (type-checks before bundling).
- **Node version**: pinned to `22` via `.nvmrc`, matching `package.json` `engines: { "node": ">=22 <23" }` and the Dockerfile's `node:22-alpine` builder stage — consistent across all three.
- **Bundle splitting**: manual chunks for `vendor-react`, `vendor-mantine`, `vendor-icons` (`@tabler/icons-react`) configured in `vite.config.ts` to keep vendor code cacheable separately from app code and avoid the default 500 kB single-chunk warning. Any new design-system dependency added for parity work (e.g. a fonts package, animation lib) should be considered for its own chunk if it's large/stable.
- **Testing**: Vitest (jsdom environment), coverage thresholds enforced (70% statements / 50% branches) via `@vitest/coverage-v8`. New shared design-system primitives should include tests to keep these thresholds met.
- **Fonts are currently not part of the build pipeline at all** — adding Inter/JetBrains Mono will require either (a) a Google Fonts `<link>` in `index.html` (simplest, matches mockup exactly, but adds an external network dependency at runtime) or (b) self-hosting font files via `@fontsource/inter` + `@fontsource/jetbrains-mono` (npm packages, bundled/served from the app's own origin — better for offline/air-gapped/k8s environments and avoids a third-party font CDN dependency, which seems more aligned with this project's fully self-hosted deployment model). **Recommend self-hosting** given the project deploys into Kubernetes clusters that may not have unrestricted internet egress (see `kind`/e2e overlays using pinned GHCR images, etc.).

### 4.2 Container image & serving

- **Multi-stage Dockerfile**: `node:22-alpine` builds (`npm ci` + `npm run build`) → static output copied into `nginx:1.27-alpine`, served as a non-root user (`appuser`/`appgroup`, uid 100/gid 102) on port `8080`.
- **nginx** serves the SPA with `try_files $uri $uri/ /index.html` (client-side routing fallback) and reverse-proxies `/api/` to a templated upstream (`${DASHBOARD_API_URL}`).
- **Runtime config templating**: `docker-entrypoint.sh` defaults `DASHBOARD_API_URL` to `http://dashboard-api:8084` if unset, then uses `envsubst` to render `/etc/nginx/templates/nginx.conf.template` → `/etc/nginx/conf.d/default.conf` at **container start** (not build time) — so the same built image can point at different backend hosts per environment purely via the `DASHBOARD_API_URL` env var, without a rebuild.

### 4.3 Frontend → API base URL discovery

- The frontend itself is hardcoded to call a **same-origin** relative path: `apiBasePath = '/api'` (`src/config/runtime.ts`). It does **not** read any runtime-injected config (no `window.__RUNTIME_CONFIG__`, no `import.meta.env.VITE_*` usage found anywhere in `src/`).
- This means all "where's the real backend" logic lives entirely in the **nginx layer**, not in the JS bundle: the browser always calls `/api/...` on whatever origin served the page, and nginx's `/api/` location proxies that to `$DASHBOARD_API_URL` (a `dashboard-api` BFF service, not the client-admin/session-manager services directly — those are further upstream from `dashboard-api`, see `deploy/kustomize/dashboard/base/configmap.yaml`'s `upstream.client_admin`/`upstream.session_manager` blocks).
- **Roadmap implication**: any new API surface added for parity work (e.g. new endpoints backing stat tiles, sparklines, provider status, permission matrices — likely owned by the "backend APIs" agent's report) does **not** need new frontend runtime-config plumbing — it just needs a route under `/api/...` that `dashboard-api` (the BFF) serves, and the existing nginx proxy + `apiBasePath` convention picks it up automatically. No changes to `vite.config.ts`, `Dockerfile`, `nginx.conf`, or `runtime.ts` should be necessary purely for design-system/parity work, only for genuinely new API routes.

### 4.4 Kubernetes deployment shape (`deploy/kustomize/dashboard/`)

- Two separate Deployments/Services: **`dashboard-web`** (the static nginx-served SPA container described above, port 8080) and **`dashboard-api`** (the Go BFF, port 8084, configured via `configmap.yaml` — proxies to `client-admin:8081`, `session-manager:8082`, `client-auditor:8088`, and — once the provider relays land — `secret-broker:8080`).
- `dashboard-web`'s only env var is `DASHBOARD_API_URL` (defaults to the in-cluster `dashboard-api` service DNS name) — this is what the entrypoint script templates into nginx.
- An `Ingress` (`dashboard` host `dashboard.local.invalid`, path `/` → `dashboard-web:8080`) fronts the whole thing; overlays (e.g. `overlays/example/ingress-patch.yaml`) can patch host/path per environment.
- `NetworkPolicy` present (`networkpolicy.yaml`) restricting traffic. Pure frontend/design changes need no policy changes, but the new `dashboard-api` → `secret-broker` relays do: the dashboard policy needs egress to `secret-broker:8080`, and the `dashboard-api` pod needs `role: broker-client` to pass the broker's ingress policy (see ROADMAP §6).
- Non-root, read-only-root-filesystem-**disabled** (`readOnlyRootFilesystem: false` — nginx needs to write its rendered config + pid file), capabilities dropped to `ALL`, resource requests/limits are small (50m/32Mi → 200m/128Mi) — any design-system change that meaningfully grows bundle size (e.g. adding large icon sets, chart libraries, self-hosted font files) should be weighed against these limits, though static assets don't consume runtime memory the way JS execution does, so this is a minor consideration (mostly relevant to image size / cold-start fetch time via the `/` liveness/readiness probes, which just check the SPA shell loads).

### 4.5 Summary for the roadmap

- Design-system/theming work (tokens, fonts, component restyling) is **purely frontend-bundle work** — no Dockerfile, nginx.conf, entrypoint, or Kustomize changes required, other than possibly adding a `@fontsource/*` npm dependency if self-hosting fonts.
- Any new BFF endpoints needed to power new UI (stat tiles, sparklines, live tail, provider banners, permission matrices) flow through the existing `/api/` proxy convention with zero new runtime-config plumbing on the frontend side — the "backend APIs" agent's findings should slot in under `dashboard-api`'s existing `upstream`/`downstreams` config pattern in `configmap.yaml`.
- Build/deploy pipeline (Vite → Docker multi-stage → nginx → K8s) is already sound and needs no structural changes to support pixel-parity work; it's purely additive (new deps, new components, new theme config).
