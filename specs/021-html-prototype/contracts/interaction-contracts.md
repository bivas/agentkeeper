# Contract: Signature Interactions (§1 Clients, §2 Sessions, §3 Audit)

**Feature**: `021-html-prototype` | **Date**: 2026-06-21

Behavioral contracts for the three signature tabs (US2). Each contract is what the manual verification in `quickstart.md` checks, and what the production tabs (#34/#35/#36) must replicate. All behavior runs on mock data, simulated in component state (research D3).

---

## §1 — Clients tab (`pages/clients.jsx`, ENHANCE) → FR-004, FR-007

### C1. "I have saved this key" confirmation
- **Given** a newly created/rotated API key is shown (one-time reveal),
- **When** the reviewer views the key,
- **Then** a "I have saved this key" checkbox MUST gate dismissal/continue; the acknowledge/continue control is disabled until checked.

### C2. Credentials sub-section
- The client detail MUST show a **Credentials** sub-section listing the client's API keys (from `API_KEYS[clientId]`: prefix, createdAt, lastUsed, createdBy, status) and, where applicable, path/access rules (from `PATH_RULES[clientId]`).

### C3. Revoke-all-sessions — typed confirm
- **Given** the revoke-all-sessions action,
- **When** invoked,
- **Then** a typed-confirmation dialog MUST require the exact expected value (client `displayName`); the destructive button stays **disabled** until `input === expected` (FR-007, SC-003). On confirm, the client's sessions visibly flip to revoked in local state (simulated; not persisted).

### C4. Delete-client — typed confirm
- Same typed-confirm contract as C3 with its own dialog; destructive action blocked 100% until exact value entered (SC-003).

**Inputs**: selected client (`route.clientId`), `AK_DATA.CLIENTS/API_KEYS/PATH_RULES/SESSIONS`.
**Outputs**: simulated state changes (sessions→revoked, client→deleted) in component state; no navigation dead-ends.

---

## §2 — Sessions tab (`pages/sessions.jsx`, NEW) → FR-005

### S1. Grouped session rows
- Sessions MUST be presented **grouped** (by client, with status sub-grouping active/expired/revoked) using the existing session-group CSS in `styles.css`.

### S2. Polling selector
- A control MUST let the reviewer choose a polling/refresh cadence for the grouped view (e.g. off / 2s / 5s / 10s). Selection is reflected in the UI (no real backend poll).

### S3. Session detail drawer
- **When** a session row is opened,
- **Then** a side **drawer** MUST show that session's detail (id, masked tokenHash, apiKeyPrefix, source, timestamps, status). Closing the drawer returns to the grouped list (no dead-end).

### S4. Per-session and per-client revoke
- The drawer/row MUST offer **per-session revoke**; the group header MUST offer **per-client revoke** (revoke all of that client's sessions). Both update local state to `revoked` (simulated).

### S5. Drill-down to related audit events
- A **View audit events** action MUST navigate to the Audit tab scoped to the related session/client, via `goto("audit", { correlationId | targetId | clientId })`. Arrival MUST land on a populated Audit view (no dead-end).

**Inputs**: `AK_DATA.SESSIONS`, `AK_DATA.CLIENTS`, `AK_DATA.AUDIT`.
**Outputs**: drawer open/close state, simulated revokes, navigation to audit.

---

## §3 — Audit tab (`pages/audit.jsx`, ENHANCE) → FR-006

### A1. Side drawer
- Opening an audit row MUST show its full detail in a side **drawer** (all `AuditEvent` fields incl. `reason` when present). Closing returns to the list.

### A2. Group-by-correlation-ID
- A toggle MUST group rows by `cid` (correlation id) so a request's related events cluster together. Toggling off returns to the flat, time-ordered list.

### A3. Live tail with auto-off
- A live-tail toggle MUST prepend synthetic rows on an interval (~2s).
- After ~10 minutes it MUST **auto-disable** (timer cleared, toggle off); the reviewer can restart it (FR-006, SC-004). Timers MUST be cleared on unmount/toggle-off (no leak).

### A4. Client-side CSV + JSONL export
- Export MUST serialize the current (filtered/visible) rows **client-side** and download via `Blob` — CSV (quoted, comma-separated) and JSONL (one JSON object per line). No backend involvement (FR-006, SC-005).

### A5. Saved views
- The reviewer MUST be able to save the current filter/grouping as a named **saved view** and re-apply it (stored in component state).

### A6. Drill-down arrival
- When reached via §2 (`route.correlationId`/`route.targetId`/`route.clientId`), the Audit view MUST open pre-filtered to the related events.

**Inputs**: `AK_DATA.AUDIT`, `route` params from drill-down.
**Outputs**: drawer state, grouping/filter/saved-view state, downloaded export files, live-tail buffer.

---

## Cross-cutting acceptance

- [ ] FR-007/SC-003: every typed-confirm-guarded action is blocked unless the exact value is entered (verify with wrong + correct input).
- [ ] FR-006/SC-004: live tail ticks on its interval and stops at auto-off; restartable.
- [ ] SC-005: CSV and JSONL both download with correct content from mock data.
- [ ] FR-002: every drill-down/drawer flow returns to a valid view (no dead-end).
