# Feature Specification: Operator Dashboard Frontend Scaffold

**Feature Branch**: `020-frontend-scaffold`

**Created**: 2026-06-21

**Status**: Draft

**Input**: GitHub issue #33 — `[web/dashboard] Frontend scaffold — Vite + React 19 + Mantine + Tailwind + tooling` (Parent epic #16, PRD ref FR-002/003/013/020–029, chunk 7.4)

## Clarifications

### Session 2026-06-21 (analyze/review remediation)

Decisions recorded while applying `/speckit-analyze` and review findings for issue #33. Each keeps spec.md, plan.md, tasks.md, and contracts internally consistent.

- **C1 — Constitution §I Testcontainers system test & `make` gates (MEDIUM)**: The constitution is Go-microservice-centric. Its Principle I "system test with Testcontainers using realistic runtime dependencies" clause and the Go `make` gate set do **not** literally apply to this TypeScript/React SPA. Decision: keep the frontend approach and treat this as a **justified, bounded deviation** documented in plan.md's Constitution Check + Complexity Tracking. The frontend equivalents are: per-story Vitest/Testing-Library tests, and a container build + `docker run` + `curl` smoke test that covers the US4 container story end-to-end. The repo-level full-stack Testcontainers integration suite (dashboard against the live BFF + backends) is **deferred to epic sub-issue #38** and is out of scope for this scaffold.
- **D1 — US3 Router context for `useFilterState` (LOW)**: `useFilterState` (T023) builds on React Router `useSearchParams`, which needs Router context that US1 mounts at runtime. Decision: US3 tests wrap the unit under test with `MemoryRouter` so US3 stays **independently testable** without depending on US1's app bootstrap. Noted on T021 and in the US3 phase.
- **F1/U1 — Terminology vs. concrete names (LOW)**: The spec deliberately uses abstract terms ("forwarded-identity headers", "runtime-configurable backend API base address"). Decision: these are realized by concrete names pinned by parent epic #16 — `X-Forwarded-*` for the forwarded-identity header family, and `DASHBOARD_API_URL` (default upstream `dashboard-api:8084`) for the runtime API base. These concrete names derive from epic #16, not from this spec; a reconciling note is recorded in Assumptions.
- **T002 — Scaffold task scope (optional)**: T002 creates the conventional Vite config-file set (`package.json`, `index.html`, three `tsconfig*.json`, `vite.config.ts`, `src/main.tsx`). Decision: keep T002 as a **single atomic one-shot scaffold step** (lower churn than splitting) and annotate it as such; splitting was rejected to avoid task renumbering and keep the dependency DAG acyclic.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - A buildable, navigable SPA shell (Priority: P1)

A frontend developer needs a working single-page-application project for the Operator Dashboard that builds, lints, and tests cleanly and presents the app's overall shell (header, navigation, and the three primary tab routes) — even before any tab has real content.

**Why this priority**: Every later tab (Users, Sessions, Audit) is built inside this shell. Without a buildable, navigable foundation, no feature work can begin. This is the foundational deliverable.

**Independent Test**: Install dependencies, run the build/lint/test scripts on the empty project, and load the app to confirm the shell renders with working navigation between the three empty tab routes.

**Acceptance Scenarios**:

1. **Given** a clean checkout, **When** the developer runs the build, lint, and test scripts, **Then** all complete successfully on the empty shell with no errors.
2. **Given** the running app, **When** the developer navigates between the Users, Sessions, and Audit routes, **Then** each route loads within the application shell (header with breadcrumb and operator-identity area, and a navigation sidebar).
3. **Given** the project, **When** its scripts are listed, **Then** the full set of expected scripts (develop, build, lint, format, preview, test, watch tests, coverage) is present.

---

### User Story 2 - A validated data-fetching boundary (Priority: P1)

A frontend developer needs a single, reusable way to fetch backend data that validates every response and surfaces validation failures clearly, plus refresh behavior suitable for live data, so every tab consumes data consistently.

**Why this priority**: The data-fetch + validation boundary is reused by all tabs; defining it once prevents divergent, unsafe data handling later. It is as critical as the shell.

**Independent Test**: Point a fetch hook at a stubbed endpoint returning both valid and invalid payloads; confirm valid data is returned to the component and invalid data triggers a visible notification plus a logged raw payload.

**Acceptance Scenarios**:

1. **Given** a backend response that matches the expected shape, **When** a component fetches it, **Then** the validated data is provided to the component.
2. **Given** a backend response that violates the expected shape, **When** a component fetches it, **Then** a user-visible notification is shown and the raw payload is logged for diagnosis.
3. **Given** the app regains focus or reconnects, **When** data is being shown, **Then** it revalidates automatically, and individual views can opt into periodic refresh for live data.

---

### User Story 3 - Shareable filter state and operator preferences (Priority: P2)

A frontend developer needs reusable helpers to mirror a view's filter state into the page URL (so links are shareable/bookmarkable) and to persist operator preferences (such as saved views and polling settings) locally.

**Why this priority**: URL-synced filters and persisted preferences are cross-cutting behaviors every tab relies on; providing them in the scaffold avoids inconsistent reimplementation.

**Independent Test**: Use the helpers to push filter state to the URL and read it back, and to store/retrieve a preference, confirming round-trip fidelity.

**Acceptance Scenarios**:

1. **Given** a set of active filters, **When** they are synced to the URL, **Then** reloading or sharing that URL restores the same filter state.
2. **Given** an operator preference, **When** it is saved locally, **Then** it is restored on the next visit.

---

### User Story 4 - Container-deployable with runtime API targeting (Priority: P2)

A platform operator needs to run the dashboard as a container that serves the built app and routes its API calls to the backend, with the backend's address configurable at deploy time rather than baked into the build.

**Why this priority**: The dashboard ships as a container in Kubernetes; runtime configurability of the API target is required for portability across environments. It builds on the buildable app.

**Independent Test**: Build the container image, run it with a provided API base address, and confirm the app is served and its API calls are routed to the configured backend while forwarded-identity headers are preserved.

**Acceptance Scenarios**:

1. **Given** the container image, **When** it runs, **Then** the built static app is served and requests to the app's API path are forwarded to the configured backend service.
2. **Given** a deploy-time API base address, **When** the container starts, **Then** the app targets that address without requiring a rebuild.
3. **Given** forwarded-identity request headers, **When** requests pass through, **Then** those headers are preserved (not stripped or fabricated).

---

### Edge Cases

- What happens when a backend response fails validation repeatedly? Each failure notifies the operator and logs the payload; the app does not silently render unvalidated data.
- What happens when no deploy-time API base address is provided? A sensible default target is used so the container still runs.
- What happens when local preference storage is unavailable or full? Preference persistence degrades gracefully without breaking the app.
- How are component styling responsibilities kept consistent? A documented convention governs which concerns use the component library versus utility layout styling.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: The project MUST build, lint, type-check, and test successfully as an empty shell.
- **FR-002**: The project MUST provide the full set of developer scripts: local development, production build (with type-check), lint, format, preview, test, watch tests, and coverage.
- **FR-003**: The app MUST present an application shell with a header (breadcrumb area and an operator-identity widget) and a navigation sidebar linking to the Users, Sessions, and Audit areas.
- **FR-004**: The app MUST provide client-side routing with the three primary tab routes present (initially empty).
- **FR-005**: The app MUST provide a single reusable data-fetching boundary that validates every backend response against an expected shape before use.
- **FR-006**: When a response fails validation, the system MUST show a user-visible notification and log the raw payload, and MUST NOT pass unvalidated data to components.
- **FR-007**: The data layer MUST revalidate on window focus and on reconnect, and MUST expose a per-view option for periodic refresh to support live data (Sessions and Audit).
- **FR-008**: The project MUST provide reusable helpers to synchronize view filter state with the page URL (query parameters), enabling shareable/bookmarkable links.
- **FR-009**: The project MUST provide reusable helpers to persist and restore operator preferences (e.g., saved views, polling preference) in local storage.
- **FR-010**: The project MUST be packaged as a container that serves the built static app and reverse-proxies the app's API path to the backend dashboard service.
- **FR-011**: The container MUST allow the backend API base address to be set at startup (runtime) without rebuilding the image, with a sensible default when unset.
- **FR-012**: The container MUST preserve forwarded-identity request headers passing through it (and MUST NOT fabricate them).
- **FR-013**: The repository MUST include a short convention document defining the component-styling-vs-layout-styling rule for contributors.
- **FR-014**: This scaffold is the shipping SPA foundation; the existing CDN-based files in the dashboard directory are the visual reference prototype and MUST NOT be treated as the shipping artifact.

### Key Entities *(include if feature involves data)*

- **Application Shell**: The persistent header + navigation frame that hosts all tab content.
- **Data-Fetch Boundary**: The single validated fetch mechanism shared by all tabs, including refresh behavior and validation-failure handling.
- **Filter State**: A view's active filters, mirrored to the URL and restorable from it.
- **Operator Preference**: Locally persisted settings such as saved views and polling preferences.
- **Deployable Container**: The packaged artifact that serves the app and proxies API calls to a runtime-configurable backend address.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: A new contributor can clone, install, and run build/lint/test on the empty shell with zero errors.
- **SC-002**: All three tab routes load within the shell and navigation works on first run.
- **SC-003**: The validated fetch boundary returns valid data to components and surfaces 100% of validation failures via notification + logged payload.
- **SC-004**: Filter state survives a URL share/reload round-trip, and operator preferences survive a revisit.
- **SC-005**: The container runs with a deploy-time API base address and correctly proxies API calls without a rebuild, preserving forwarded-identity headers.

## Assumptions

- The primary users are frontend developers (building the tabs) and platform operators (deploying the container); end operators interact via the later tab features.
- The technology stack for the SPA is pinned by the parent epic (a modern React + TypeScript build toolchain with the platform's chosen component library, utility CSS, data-fetch/validation, charting, and routing libraries); selecting alternatives is out of scope. Specific package choices are an implementation detail captured during planning.
- The dashboard's backend-for-frontend service is the API the container proxies to; that service is delivered by separate features and is not built here.
- This feature delivers an empty, production-ready foundation only; tab content (Users/Sessions/Audit) is delivered by later features and is explicitly out of scope.
- Runtime deployment targets Kubernetes, consistent with the platform's deployment model.
- This feature creates a new frontend project in the repository's web/dashboard area and does not modify backend services.
- **Terminology ↔ concrete names (from epic #16, not this spec)**: This spec uses abstract terms that are realized by concrete identifiers pinned by parent epic #16. "Forwarded-identity headers" (FR-012, US4, SC-005) are realized as the `X-Forwarded-*` request-header family. The "runtime-configurable backend API base address" (FR-011, US4) is realized as the `DASHBOARD_API_URL` environment variable, defaulting to the `dashboard-api:8084` service. plan.md and tasks.md use these concrete names; they derive from epic #16 and do not change the spec's intent.
