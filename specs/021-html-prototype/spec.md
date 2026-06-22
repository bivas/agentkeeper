# Feature Specification: HTML Design-Reference Prototype

**Feature Branch**: `021-html-prototype`

**Created**: 2026-06-21

**Status**: Draft

**Input**: GitHub issue #39 — `[web/dashboard prototype] Complete HTML design-reference prototype (§1–3)` (Parent epic #16, PRD ref §1–3 of the implementation plan; informs #34/#35/#36)

## Clarifications

### Session 2026-06-21

Decisions recorded while applying `/speckit-analyze` review findings for #39:

- **FR-008 had no measurable success criterion** → Added **SC-006**: the entry page and each tab visibly label the prototype a non-shipping design reference, confirmed by the T006 and T031 checks.
- **FR-001 vs FR-009 read as near-duplicates** → Kept both, distinguished by scope: FR-001 governs the self-contained **load/packaging** (the artifact opens with no real backend); FR-009 governs **runtime interactions** (every in-app action runs on mock data). Added a distinguishing note; numbering left unchanged to avoid churn across plan.md/tasks.md/contracts.
- **US1's final walkthrough (T008) depends on US2/US3 pages** (a P1 acceptance depending on P2 deliverables) → Kept the current structure; made the dependency explicit as an intentional **integration gate** in tasks.md and documented it in plan.md. No priority reshuffle (single-mount app makes the integration pass naturally last).
- **T029 polish task spanned >3 files** (8 pages + styles.css) → Split into per-group consistency-check tasks (T029/T029a/T029b cover page groups, T029c owns styles.css) so no single task spans >3 files; DAG kept acyclic.
- **components.jsx bundled many primitives in one task (T004)** → File stays single for script load-order simplicity; documented that the task may be reviewed/verified per-primitive. No file split.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Review the full dashboard UX before building the real SPA (Priority: P1)

A reviewer (designer, product owner, or engineer) wants to open a single self-contained prototype in a browser and walk through every tab of the Operator Dashboard, using mock data, to validate the look, layout, and interactions before the production SPA is built.

**Why this priority**: The prototype is the agreed design reference that de-risks the production tabs (#34–#36). Being able to navigate the whole experience end-to-end on mock data is the core value; everything else is detail within it.

**Independent Test**: Open the prototype's entry page in a browser and navigate to every tab, confirming each renders with mock data and no broken navigation.

**Acceptance Scenarios**:

1. **Given** the prototype entry page, **When** the reviewer opens it in a browser, **Then** the dashboard loads using mock data with no external service required.
2. **Given** the loaded prototype, **When** the reviewer navigates between all tabs, **Then** each tab renders its intended content and navigation never dead-ends.
3. **Given** the prototype, **When** it is reviewed as a deliverable, **Then** it is clearly a visual/interaction reference and is not wired to real services.

---

### User Story 2 - Exercise the Clients, Sessions, and Audit interactions (Priority: P1)

A reviewer wants the three key tabs to demonstrate their signature interactions — client management safeguards, the grouped sessions view with revoke flows, and the audit drawer/live-tail/export — so the intended UX can be evaluated concretely.

**Why this priority**: These interactions are exactly what the production tabs must replicate; demonstrating them in the prototype is the reason the prototype exists.

**Independent Test**: On each of the three tabs, perform the signature interactions against mock data and confirm they behave as designed.

**Acceptance Scenarios**:

1. **Given** the Clients tab, **When** the reviewer uses it, **Then** it demonstrates the key-saved confirmation, a credentials sub-section, and typed-confirmation safeguards for revoke-all-sessions and delete-client.
2. **Given** the Sessions tab, **When** the reviewer uses it, **Then** it demonstrates grouped session rows, a polling selector, a session detail drawer, per-session and per-client revoke, and a drill-down to related audit events.
3. **Given** the Audit tab, **When** the reviewer uses it, **Then** it demonstrates a side drawer, group-by-correlation, a live tail with an auto-off timeout, CSV/JSONL export produced client-side, and saved views.

---

### User Story 3 - Complete the remaining shared and page files (Priority: P2)

A reviewer/contributor needs the prototype to include all its shared components and the remaining pages so the experience is complete rather than partial.

**Why this priority**: Some shared components and pages are still missing; the prototype is only a usable reference once all tabs and shared pieces are present. It supports the first two stories.

**Independent Test**: Confirm every referenced shared file and page is present and reachable from the entry page without missing-file errors.

**Acceptance Scenarios**:

1. **Given** the prototype, **When** it loads, **Then** all shared component files and the supporting pages (overview, roles, secrets, environments, provider) are present and render.
2. **Given** the entry page, **When** the reviewer opens any linked page, **Then** it loads without errors.

---

### Edge Cases

- What happens when a reviewer opens the prototype without internet access? It should still load and operate on mock data (acknowledging any externally referenced libraries are a known prototype constraint, not a production concern).
- What happens when a typed-confirmation safeguard receives an incorrect confirmation value? The destructive action remains blocked.
- What happens when the audit live-tail reaches its auto-off timeout? Live updates stop automatically and the reviewer can restart them.
- What happens to exported files in the prototype? They are generated client-side from mock data and downloadable, with no backend involvement.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: The prototype MUST be a self-contained artifact that loads in a browser from its entry page using mock data, with no real backend service required.
- **FR-002**: The prototype MUST make every tab navigable from the entry page with no broken links or dead-ends.
- **FR-003**: The prototype MUST include all shared component files and the supporting copy-from-design pages (overview, roles, secrets, environments, provider).
- **FR-004**: The Clients tab MUST demonstrate the "I have saved this key" confirmation, a credentials sub-section, and typed-confirmation safeguards for revoke-all-sessions and delete-client.
- **FR-005**: The Sessions tab MUST demonstrate grouped session rows, a polling selector, a session detail drawer, per-session and per-client revoke actions, and a drill-down to view related audit events.
- **FR-006**: The Audit tab MUST demonstrate a side drawer, group-by-correlation, a live tail that auto-disables after a timeout, client-side CSV/JSONL export, and saved views.
- **FR-007**: Destructive actions guarded by typed confirmation MUST remain blocked until the correct confirmation value is entered.
- **FR-008**: The prototype MUST be clearly identified as a visual/interaction design reference and MUST NOT be wired to real services or treated as the shipping artifact.
- **FR-009**: All interactions MUST operate against mock data so the full experience can be reviewed offline from real dependencies.

> **Note — FR-001 vs FR-009 (intentionally distinct, not duplicates)**: FR-001 governs the artifact's **load/packaging** (opening the entry page renders the prototype self-contained, with no real backend required). FR-009 governs **runtime interactions** (once loaded, every in-app action — revoke, export, live-tail, etc. — runs on mock data with no real dependency). One is about how it loads; the other is about how it behaves while in use.

### Key Entities *(include if feature involves data)*

- **Prototype Entry Point**: The single page from which the whole prototype is launched and navigated.
- **Mock Data Set**: The in-prototype data powering all tabs (clients, sessions, audit events, etc.).
- **Tab View**: Each dashboard tab (Clients, Sessions, Audit, plus supporting pages) demonstrating its intended layout and interactions.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: A reviewer can open the prototype and reach every tab from the entry page with zero broken links.
- **SC-002**: All three key tabs demonstrate their full set of signature interactions on mock data.
- **SC-003**: Typed-confirmation safeguards block destructive actions 100% of the time unless the exact confirmation is provided.
- **SC-004**: The audit live tail updates on its interval and stops automatically at the auto-off timeout.
- **SC-005**: CSV and JSONL exports are produced client-side and download successfully from mock data.
- **SC-006**: The prototype's entry page and each tab visibly label it a non-shipping design reference (mock-data only, not wired to real services), confirmed by the T006 and T031 checks.

## Assumptions

- The audience is internal reviewers and contributors evaluating UX, not end users in production.
- The prototype reuses the existing standalone HTML/JS approach already started in the dashboard prototype directory (browser-rendered, mock-data driven), and externally referenced libraries via CDN are an accepted prototype-only constraint.
- The prototype's interactions mirror the intended production behavior of features #34 (Users), #35 (Sessions), and #36 (Audit) so it can serve as their design reference.
- Export, live-tail, and confirmation behaviors are simulated client-side; no real services, persistence, or audit emission occur.
- This feature completes work in the existing dashboard prototype directory and does not modify backend services or the production SPA scaffold.
