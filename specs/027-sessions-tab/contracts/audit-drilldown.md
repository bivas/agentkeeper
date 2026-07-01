# Contract: Audit Drill-Down Navigation (Sessions → Audit tab)

**Feature**: `027-sessions-tab` — FR-016 · US6-AS3 · SC-007

The session drawer's **"View audit events"** control navigates the operator from a
session to the **Audit tab** pre-filtered to that session. This is a **cross-tab
in-app navigation contract**: the Sessions tab produces the target-scoped address;
the Audit tab (`#36`, parallel Wave-3) is expected to honor it. No backend call is
made by this navigation.

## Navigation target

```
/audit?target_id=<sessionId>&target_type=session
```

- `target_id` = the session's `sessionId` (UUID).
- `target_type` = the literal `session`.
- Implemented with React Router `useNavigate()` (or a `Link`) — client-side, no
  full reload (scaffold routing). The address is a normal shareable URL.

## Guarantees

- **One action** from any session (drawer or row action) reaches the Audit tab
  scoped to that session (SC-007).
- The Sessions tab only **emits** these query params; it does not read, validate,
  or render audit data (that is the Audit tab's responsibility). Terminology:
  the target is the **session** (`target_type=session`), consistent with the BFF
  operator-intent audit `Target{Type:"session", ID:sessionId}`
  (`specs/024-bff-sessions`).

## Dependency note (parallel sibling)

The Audit tab (`#36`) is authored concurrently in a separate branch and is
expected to accept `target_id` + `target_type=session` as inbound filter params
(spec Assumptions: "the only interaction is the drill-down navigation … expressed
as a target-scoped address that the Audit tab is expected to honor"). The exact
param names above match issue #35's body (`/audit?target_id=<uuid>&target_type=session`).
If the Audit tab finalizes different param names, reconcile in one place
(`SessionDrawer`'s navigation builder); this contract is the agreed shape.

## Acceptance

- **AC-AUD1** (US6-AS3 / FR-016 / SC-007): activating "View audit events" navigates
  to `/audit?target_id={sessionId}&target_type=session` within the app shell.

## Test contract (`tests/features/sessions/drawer.test.tsx`, US6)

- Render the drawer for a known `sessionId` inside a `MemoryRouter`; click "View
  audit events"; assert the router location becomes
  `/audit?target_id={sessionId}&target_type=session` (e.g. via a location-probe
  route or a spied `useNavigate`).
