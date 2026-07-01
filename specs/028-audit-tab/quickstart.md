# Quickstart & Validation: Operator Dashboard — Audit Tab

**Feature**: 028-audit-tab | **Input**: [spec.md](./spec.md) | [plan.md](./plan.md) | [data-model.md](./data-model.md) | [contracts/](./contracts/)

This is a **reviewer/validation runbook**, not an implementation guide. It shows how to run the tab and how each success criterion (SC-001…SC-008) is proven. Implementation details (component bodies, full test suites) belong to `tasks.md` and the implementation phase. All commands run from `web/dashboard/`.

---

## Prerequisites

- Node.js 22 LTS + npm (scaffold `engines`), dependencies installed: `npm ci`. **No new dependencies** are added by this feature.
- Backend for a live walkthrough (optional — most SC are provable with the fetch-stubbed Vitest suite): a running `dashboard-api` BFF (022 + 025) reachable at `/api/*`, backed by a `client-auditor` with some events. Point nginx/dev proxy at it (scaffold `DASHBOARD_API_URL`). For automated checks, the network is stubbed — no backend required.

---

## Developer commands (scaffold scripts — unchanged)

```bash
npm run dev            # Vite dev server; open /audit
npm run test           # Vitest run (includes tests/features/audit/*)
npm run test:coverage  # Vitest + coverage
npm run lint           # ESLint 9
npm run build          # tsc -b && vite build (type-check + bundle)
```

**Gate (feature completion)**: `npm run lint`, `npm run test`, and `npm run build` MUST all exit 0 with the Audit tab present; the per-story specs under `tests/features/audit/` MUST pass. (Frontend equivalents of the constitution's Go `make` gates — see plan Constitution Check / Complexity Tracking.)

---

## Manual walkthrough (against a live BFF)

1. `npm run dev`, open `http://localhost:5173/audit`.
2. Confirm the results table loads the most recent events (default **last 24h**), showing timestamp (with relative-time tooltip), actor (type + name), action, target, a result-status badge, and a truncated correlation id with a copy button.
3. Apply filters (e.g. actor type + result status), watch the table narrow and the URL update; copy the URL into a new tab and confirm the identical view loads.
4. Set a **custom** range > 7 days → confirm it is blocked with a clear message and no query runs.
5. Click a row → drawer opens with every field + metadata; click **Copy JSON** (paste to verify); click **Group by correlation ID** → the log re-queries to that correlation id (URL shows `correlation_id=…`).
6. Toggle **Live tail** → new matching events prepend within ~2s without clearing existing rows; leave it and confirm it auto-disables after 10 minutes (or use the test with fake timers); re-enable works.
7. **Export CSV**, then **JSONL** → downloads named `audit-<YYYYMMDD-HHMMSS>-csv.csv` / `…-jsonl.jsonl` reflecting the active filters; a > 7-day range blocks with an error and no download.
8. **Save current view** under a name; reload; **apply** it (filters + URL restored); **rename**; **delete**. Confirm persistence across reloads and that a different operator identity does not see it.

---

## Success-criteria validation matrix

| SC | What it proves | How it is validated |
|---|---|---|
| **SC-001** | Reach a filtered view via structured filters only (no free-text), < 15s | `filters.test.ts` (no free-text control; 11 filters map to params) + manual step 2–3 |
| **SC-002** | 100% filter round-trip through the URL; cross-tab deep link pre-applies | `filters.test.ts` round-trip + deep-link cases (contracts/url-contract §4) + manual step 3 |
| **SC-003** | Result count + `elapsed_ms` shown; paging advances with no dup/skip | `auditEvents.test.tsx` (columns, count+elapsed, cursor paging accumulation) + contracts/audit-api-consumption §4 |
| **SC-004** | Live tail surfaces new events ~2s, no clearing; auto-off 10 min, re-enable | `liveTail.test.tsx` with fake timers (prepend + dedupe, filters preserved, auto-off + re-enable) |
| **SC-005** | Export reflects filters, correct filename; > 7d blocked, no download | `export.test.ts` (filename pattern per format; 7-day block; anchor-download trigger) |
| **SC-006** | Saved views round-trip (save→apply→rename→delete); persist per operator; not cross-visible | `savedViews.test.tsx` (CRUD, operator scoping via `/api/me`, storage-unavailable degradation) |
| **SC-007** | Group-by-correlation-id surfaces every event of a correlation (incl. the pair) | `eventDrawer.test.tsx` (group-by sets `correlation_id` and re-queries) + manual step 5 |
| **SC-008** | Consistent empty state (no data) and retry-able error state (load failure) across surfaces | `auditEvents.test.tsx` empty/error cases; shared `states.tsx` used by table/pagination/live-tail/drawer |

---

## Test setup notes (conventions inherited from the scaffold)

- Wrap components in `MantineProvider` + a memory router (as `tests/app/appshell.test.tsx` does); `vitest.setup.ts` already polyfills `matchMedia`/`ResizeObserver`.
- Stub the network at `global.fetch`; reset the SWR cache per test via `<SWRConfig value={{ provider: () => new Map() }}>` so pages/live-tail don't leak between tests.
- Use Vitest **fake timers** for the ~2s live-tail interval and the 10-minute auto-off so `liveTail.test.tsx` runs in milliseconds.
- Author each spec **before** its unit (TDD, constitution Principle I).

---

## Out of scope for this runbook

- Full-stack dashboard↔live-BFF↔auditor end-to-end (the constitution's Testcontainers-style suite) — owned by the epic integration effort (#38 / epic #16 wave), per plan Constitution Check (bounded deviation C1).
- Backend behavior (query/export/streaming/window-cap) — covered by 025's Go system tests; this tab only consumes those endpoints.
