# Phase 0 Research: HTML Design-Reference Prototype

**Feature**: `021-html-prototype` | **Date**: 2026-06-21

This phase resolves the technical-context unknowns for completing the standalone browser prototype. There were **no `NEEDS CLARIFICATION` markers** in the spec or Technical Context (the existing scaffold and GitHub issue #39 pin every choice); the items below record the decisions, rationale, and rejected alternatives so the design phase is unambiguous.

## D1. Rendering stack: React 18 + Babel via CDN (no build)

- **Decision**: Keep the established stack — React 18.3.1 UMD + ReactDOM 18.3.1 UMD + `@babel/standalone` 7.29.0, all from `unpkg.com` with SRI integrity hashes, transpiling `type="text/babel"` JSX in-browser. No npm, no bundler, no `package.json`.
- **Rationale**: The scaffold (`AgentKeeper Console.html`, `app.jsx`, `data.js`, `styles.css`) is already built this way and committed. Issue #39 explicitly specifies "React 18 via CDN + Babel standalone + vanilla CSS". The artifact must remain a set of files openable directly in a browser (FR-001).
- **Alternatives considered**: Vite/ESBuild dev build (rejected — that is the *production* SPA #33's job and would defeat the "open in a browser" goal); plain DOM/no framework (rejected — interactions §1–§3 are stateful and React is already wired); Preact (rejected — needless deviation from committed stack).

## D2. Module system: global script load order

- **Decision**: Treat the ordered `<script>` tags in `AgentKeeper Console.html` as the module system. Each new file attaches its exports to the global scope (e.g. `const I = …`, `function ClientsPage(...)`, `function TweaksPanel(...)`), and must be loaded *before* its consumers. `data.js` (plain `<script>`) runs first and sets `window.AK_DATA`; `tweaks-panel.jsx` and `components.jsx` load before pages; `app.jsx` loads last.
- **Rationale**: `app.jsx` already references these globals in its `/* global … */` header and JSX (`I`, `SystemHealth`, `*Page`, `Tweak*`, `useTweaks`). New files must match those exact names or the app throws `ReferenceError` at render.
- **Alternatives considered**: ES modules with `import`/`export` (rejected — `type="text/babel"` + UMD globals is the existing pattern; switching would require rewriting the loader and the working files); a single mega-file (rejected — issue #39 enumerates discrete files; smaller files are more reviewable).

## D3. Mock data source of truth: `window.AK_DATA`

- **Decision**: All pages read from the existing `window.AK_DATA` (`ROLES, CLIENTS, PROVIDERS, ENVIRONMENTS, PATH_RULES, SESSIONS, API_KEYS, SECRETS, AUDIT, trailFor`). Pages hold local React state for view interactions (selection, filters, drawer open, live-tail buffer, saved views) but never mutate `AK_DATA` as a persistence layer — "writes" (revoke, delete, export) are simulated in component state only.
- **Rationale**: FR-009/SC-005 require all interactions to operate on mock data with no real persistence; keeping `AK_DATA` read-only and simulating mutations in component state keeps the data seam clean (Constitution III) and the prototype reloadable to a known baseline.
- **Alternatives considered**: localStorage persistence of simulated changes (rejected — adds state-reset complexity with no reviewer benefit; spec says no persistence); fetching a JSON file (rejected — would break offline/file:// loading on some browsers and add a needless async layer).

## D4. Static "copy-from-design" pages vs. enhanced pages

- **Decision**: Five pages (`overview, roles, secrets, environments, provider`) are **copy-from-design as-is** — present, navigable, render their mock data, no signature interaction logic required. Three pages carry real interaction logic: `clients.jsx` (§1 enhance), `sessions.jsx` (§2 new), `audit.jsx` (§3 enhance).
- **Rationale**: Mirrors issue #39's status breakdown and the spec's US3 (completeness) vs. US2 (signature interactions). Concentrates effort where the UX risk is (the three production tabs #34/#35/#36).
- **Alternatives considered**: Building full interactions into all eight pages (rejected — out of scope; the five supporting pages only need to render so navigation never dead-ends, FR-002/FR-003).

## D5. Client-side export (CSV + JSONL)

- **Decision**: Audit export builds the file contents in-memory from the (filtered) mock audit rows, wraps them in a `Blob`, and triggers download via an object URL + temporary `<a download>` element. CSV (comma-separated, quoted) and JSONL (one JSON object per line) are both produced this way.
- **Rationale**: FR-006/SC-005 require client-side export with no backend. `Blob` + `URL.createObjectURL` is the standard, dependency-free browser approach and works from `file://`.
- **Alternatives considered**: A CSV/JSON library (rejected — needless CDN dependency for trivial serialization); server-generated export (rejected — explicitly prohibited, no backend).

## D6. Live tail with auto-off timeout

- **Decision**: Audit live tail uses `setInterval` (~2s cadence) to prepend synthetic audit rows, with a `setTimeout`-driven auto-off after ~10 minutes that clears the interval and flips the toggle off; the reviewer can restart it. Timers are cleared on unmount and on manual toggle-off to avoid leaks.
- **Rationale**: FR-006/SC-004 and issue #39 specify "live tail (2s/10-min auto-off)". `setInterval`/`setTimeout` inside `useEffect` with cleanup is the idiomatic React approach.
- **Alternatives considered**: WebSocket/SSE stream (rejected — requires a backend, prohibited); no auto-off (rejected — spec/SC-004 require automatic stop).

## D7. Typed-confirmation destructive safeguards

- **Decision**: Revoke-all-sessions and delete-client (Clients §1) require the reviewer to type an exact confirmation value (e.g., the client display name) into an input; the destructive button stays disabled until `input === expected`. Same pattern is reused wherever a guarded destructive action appears.
- **Rationale**: FR-004/FR-007/SC-003 require destructive actions blocked 100% until the exact value is entered. A controlled input compared to the expected string is the simplest correct implementation and is itself the security-UX demonstration (Constitution V, adapted).
- **Alternatives considered**: Plain `window.confirm` (rejected — does not demonstrate the typed-confirm UX the production tabs need); checkbox-only (rejected — weaker than the typed safeguard the spec calls for).

## D8. Verification approach (no automated tests)

- **Decision**: Validation is a **manual browser walkthrough** captured in `quickstart.md`, with one independently runnable verification per user story mapped to acceptance scenarios and success criteria (SC-001…SC-005). No automated JS/Go test harness is introduced.
- **Rationale**: The artifact is a throwaway design reference with no compiled code; an automated harness/build would outlive and outweigh the prototype (see plan Complexity Tracking). The constitution's test-first intent is honored by defining the verification steps before the page logic.
- **Alternatives considered**: Jest/Vitest + Testing Library (rejected — introduces the build toolchain the prototype avoids); Playwright e2e (rejected — heavy for a single-reviewer design reference; can be revived for the production SPA).

## Open questions

- None. All Technical Context items are resolved; the design phase can proceed.
