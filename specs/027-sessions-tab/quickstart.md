# Quickstart: Operator Dashboard — Sessions Tab

**Feature**: `027-sessions-tab` | **Route**: `/sessions` | **Project**: `web/dashboard/`

Reviewer-facing walkthrough proving the tab satisfies its success criteria. It
does **not** duplicate implementation detail — see [plan.md](./plan.md),
[data-model.md](./data-model.md), and [contracts/](./contracts/). All commands run
from `web/dashboard/`.

> **Standalone caveat (Risk R2):** the individual-session read
> (`GET /api/sessions?...&group=false`) and per-session `apiKeyPrefix` are an
> **assumed/recommended** BFF surface not yet in the merged Sessions BFF (`#28`).
> Automated tests exercise the tab against **stubbed `fetch`** responses shaped by
> the pinned schemas, so the feature is fully verifiable now. The live end-to-end
> run below requires that BFF surface to exist (or a stub/proxy); until then, only
> the grouped view + single revoke + per-client revoke-all are live-verifiable.

## Prerequisites

- Node.js 22 LTS + npm (scaffold `engines`).
- Dependencies installed: `npm ci` (no new deps are added by this feature).
- For a **live** run: the `dashboard-api` BFF reachable via the nginx proxy
  (`/api/*`) or `npm run dev` with the BFF address configured, seeded with active
  sessions across several clients (and, for the 24h view, some expired/revoked
  within 24h).

## Gate commands (must pass)

```bash
npm run lint            # ESLint 9 flat config — 0 errors
npm run test            # Vitest — all per-story specs green (US1…US8)
npm run test:coverage   # coverage over src/features/sessions/** and src/lib/api/mutation.ts
npm run build           # tsc -b && vite build — clean type-check + bundle
npm run typecheck:tests # test tsconfig type-check
```

## Automated validation (per user story → SC)

Run `npm run test`. Each spec under `tests/features/sessions/` proves a story
against stubbed `fetch` (Research R11):

| Spec | Proves | SC |
|---|---|---|
| `groupTable.test.tsx` | US1 — one summary row per client with the 6 aggregates; rotation iff `sessionCount>1`; empty state (not error) | SC-001, SC-002 |
| `expansion.test.tsx` | US2 — expand → session rows; truncated id + copy; created abs+rel; expires abs + live countdown; **blank** prefix for non-key sessions | SC-009 |
| `revoke.test.tsx` | US3/US8 — explicit confirm for single revoke; typed-word gate for revoke-all (disabled until exact client name; whitespace/case mismatch stays disabled); "Revoked N sessions"; failure → notification + no stale state + revalidate | SC-003, SC-004 |
| `viewToggle.test.tsx` | US4 — active-only default; 24h view adds expired/revoked with visible status; correct query mapping | SC-006 |
| `refreshPreference.test.ts` | US5 — default 15s; changing interval / Manual changes polling; interval restored after reload (localStorage `ak-sess-refresh`) | SC-005 |
| `drawer.test.tsx` | US6 — drawer shows full fields + revoke + "View audit events"; navigates to `/audit?target_id={id}&target_type=session` | SC-007 |
| `filtersUrl.test.tsx` | US7 — client filter narrows; status multi-select only in 24h; view+filters round-trip through the URL | SC-008 |

## Manual end-to-end walkthrough (live BFF)

1. **Grouped overview (US1 / SC-001)** — open `/sessions`. Confirm one row per
   client with name+id, active-session count, earliest-created, latest-expires,
   latest-activity; multi-session groups also show latest-rotation. An empty
   backend shows "No active sessions".
2. **Expand (US2 / SC-009)** — expand a client. Confirm per-session rows with a
   truncated id (copy it — the raw id is copied), status, created (abs+rel),
   expires (abs + a ticking countdown), and an API-key prefix that is **blank**
   for non-key sessions. Confirm no raw key value appears anywhere.
3. **Revoke one (US3 / SC-003, SC-004)** — revoke a session; confirm the explicit
   confirmation, then a success notification and the session leaving the active
   view on refresh.
4. **Revoke all (US3 / SC-003)** — choose "Revoke all" on a group; confirm the
   button stays disabled until you type the client's name **exactly** (add a
   trailing space → still disabled); confirm → "Revoked N sessions".
5. **View toggle (US4 / SC-006)** — switch to "Recent (24h)"; confirm expired and
   revoked sessions from the last 24h appear with their status; switch back to
   active-only.
6. **Refresh cadence (US5 / SC-005)** — confirm the default 15s cadence; change to
   5s / Manual; with Manual, confirm data only updates on the explicit Refresh;
   reload the tab and confirm the chosen interval persists.
7. **Drawer + audit (US6 / SC-007)** — click a session; confirm the drawer shows
   all fields plus Revoke and "View audit events"; activate the latter and confirm
   you land on the Audit tab scoped to that session
   (`/audit?target_id=<id>&target_type=session`).
8. **Filters + share (US7 / SC-008)** — pick a client in the searchable filter
   (only its sessions/group show); in 24h view select statuses; copy the address,
   open it fresh, confirm the same view + filters are restored.
9. **Errors (FR-020)** — with the BFF unavailable, confirm a clear error + Retry
   (not a blank), and that auto-refresh does not hide the persistent failure.

## Done when

- All gate commands pass; every per-story spec is green.
- The nine manual steps hold against a seeded BFF (subject to the Risk R2 caveat
  for steps 2 & 7's session-detail data).
- No raw secret is shown or logged anywhere (SC-009).
