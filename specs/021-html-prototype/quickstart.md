# Quickstart & Verification: HTML Design-Reference Prototype

**Feature**: `021-html-prototype` | **Date**: 2026-06-21

This is the **manual, browser-based** validation guide for the prototype (research D8 — no automated test harness). Each user story has an independently runnable verification mapped to acceptance scenarios and success criteria. Run these after the JSX files are added.

## Prerequisites

- A modern desktop browser (Chrome/Firefox/Safari, current).
- Network access on first load (CDN libraries: React/ReactDOM/Babel + Google Fonts — an accepted prototype-only constraint, spec Assumptions).
- No backend, no build, no install.

## Launch

From the repo root in this worktree:

```bash
# Option A — open directly
open "web/dashboard/AgentKeeper Console.html"

# Option B — serve locally (recommended; avoids any file:// fetch quirks)
cd web/dashboard && python3 -m http.server 8080
# then visit http://localhost:8080/AgentKeeper%20Console.html
```

Open the browser devtools Console and Network tabs while verifying.

---

## US1 — Walk the full dashboard on mock data (P1)

**Maps to**: FR-001, FR-002, FR-008, FR-009 · SC-001

1. Launch the prototype. **Expect**: dashboard renders immediately on mock data; **no** request to any AgentKeeper backend; **no** 404 for any `<script src>` in the Network tab.
2. Click every sidebar item — Overview, Clients, Sessions, Environments, Roles, Secrets, Providers, Audit log. **Expect**: each tab renders its mock content; the Console shows **no `ReferenceError`** and no uncaught errors; navigation never dead-ends.
3. Confirm the artifact reads as a visual/interaction reference (mock data, masked token hashes, no live service indicators).

**Pass when**: every tab reachable from the entry page with zero broken links/errors (SC-001).

---

## US2 — Exercise Clients, Sessions, Audit signature interactions (P1)

**Maps to**: FR-004, FR-005, FR-006, FR-007 · SC-002, SC-003, SC-004, SC-005
(See `contracts/interaction-contracts.md` for the per-interaction contract.)

### Clients (§1)
1. Open a client's detail. Confirm the **Credentials** sub-section lists its API keys (and path rules where present). *(C2)*
2. Trigger a key reveal; confirm the **"I have saved this key"** checkbox gates continue/dismiss. *(C1)*
3. Trigger **Revoke all sessions**: type an **incorrect** value → button stays disabled; type the exact client `displayName` → button enables; confirm → sessions show as revoked. *(C3 / SC-003)*
4. Trigger **Delete client**: repeat the wrong-then-correct typed-confirm check. *(C4 / SC-003)*

### Sessions (§2)
5. Confirm sessions render **grouped** (by client, status sub-groups). *(S1)*
6. Change the **polling selector**; confirm the UI reflects the selection. *(S2)*
7. Open a session row → **drawer** shows detail; close → back to list. *(S3)*
8. Use **per-session revoke** and **per-client revoke**; confirm rows flip to revoked. *(S4)*
9. Use **View audit events**; confirm it lands on a populated Audit view scoped to the session/client. *(S5)*

### Audit (§3)
10. Open an audit row → **side drawer** detail; close → back. *(A1)*
11. Toggle **Group by correlation ID**; confirm rows cluster by `cid`; toggle off → flat list. *(A2)*
12. Toggle **Live tail**; confirm new rows appear ~every 2s. Confirm it **auto-disables** at the ~10-min timeout and can be restarted. *(A3 / SC-004)* — for a quick check, verify the interval ticks and that toggling off stops it (full 10-min wait optional).
13. Click **Export CSV** and **Export JSONL**; confirm both files **download** with correct content from the visible rows, no backend call. *(A4 / SC-005)*
14. Save a **named view** from the current filter/grouping and re-apply it. *(A5)*

**Pass when**: all three tabs demonstrate their full signature interaction set (SC-002); typed-confirm blocks 100% unless exact value (SC-003); live tail ticks + auto-offs (SC-004); CSV+JSONL download client-side (SC-005).

---

## US3 — Completeness of shared + supporting pages (P2)

**Maps to**: FR-003 · SC-001

1. In the Network tab, confirm all referenced files load 200: `tweaks-panel.jsx`, `components.jsx`, and `pages/{overview,clients,sessions,environments,roles,secrets,provider,audit}.jsx`.
2. Visit `overview`, `roles`, `secrets`, `environments`, `provider`; **expect** each renders its mock data with no error.
3. From the entry page, open every linked page; **expect** no missing-file errors.

**Pass when**: every shared component file and supporting page is present and renders without errors (SC-001).

---

## Done / exit criteria

- [ ] US1, US2, US3 verifications all pass.
- [ ] Console shows no uncaught errors during the full walkthrough.
- [ ] Network shows no 404 for prototype assets and no calls to AgentKeeper services.
- [ ] Prototype is clearly a design reference (FR-008): mock data only, not wired to real services.
