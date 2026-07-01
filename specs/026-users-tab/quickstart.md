# Quickstart: Operator Dashboard — Users Tab

**Feature**: `026-users-tab` | **Spec**: [spec.md](./spec.md) | **Plan**: [plan.md](./plan.md)

A reviewer-facing guide to validate the Users tab end-to-end. It covers the automated gate (Vitest + build/lint) and a manual walkthrough mapping each user story to its success criteria. This is a **validation/run guide** — implementation detail lives in the contracts, data-model, and (later) `tasks.md`.

All commands run from `web/dashboard/`.

## Prerequisites

- Node.js 22 LTS + npm (scaffold engines pin, `020-frontend-scaffold`).
- Dependencies installed: `npm ci` (no new deps are added by this feature — spec Assumptions).
- For the **manual** walkthrough: the `dashboard-api` BFF (`023-bff-users` + `022-bff-meta-identity`) reachable behind the SPA's `/api/*` proxy, backed by `client-admin` + `session-manager`. The `make kind-example` demo (`012-kind-poc-demo`) provides a full local stack; alternatively run `npm run dev` against a BFF whose upstream is reachable. Automated tests need **no** backend (they stub `fetch`).

## 1. Automated gate (no backend required)

```bash
npm run lint          # ESLint 9 flat config — 0 errors
npm run build         # tsc -b && vite build — type-checks + bundles
npm run test          # Vitest — all unit + per-story integration specs pass
npm run typecheck:tests   # tests type-check under tsconfig.test.json
```

Expected: all four exit `0`. The suite includes (see plan "Validation Gate"):
- `tests/lib/api/mutate.test.ts` — `apiMutate` happy/error-envelope/**secret no-log**.
- `tests/components/*` — `TypedConfirmationDialog`, `OneTimeSecretDialog`, `ConfirmDialog`, `CopyableId`.
- `tests/features/users/*` — one integration spec per user story (US1–US8), driven against a **stubbed `fetch`** returning the documented BFF shapes ([contracts/bff-consumption.md](./contracts/bff-consumption.md)).

## 2. Manual end-to-end walkthrough (maps to Success Criteria)

Open the dashboard and navigate to **Users** (`/users`).

| # | User story | Steps | Expected (SC) |
|---|---|---|---|
| 1 | US1 browse/search/filter | Load `/users` with clients present; page next/prev; sort a column; type a name; pick a status | Table shows name, truncated id (+copy), status, created/updated, session-count column; paging + client-side sort work; search+status narrow (combine); no matches ⇒ empty state, not error. **SC-001**: locate + open a client in < 15 s. |
| 2 | US2 register | Click **Register**, enter a display name (+ optional metadata rows), submit | Lands on the new client's detail page. Invalid input / backend reject ⇒ dialog stays open, shows message, keeps input. **SC-002** (first step of the onboarding flow). |
| 3 | US3 profile | Open a client detail | Header: name, **full id**+copy, status badge, created/updated. Overview, Roles, Path Rules, API Keys, Credentials, Sessions all reachable; empty sub-sections show empty states. **SC-008**. |
| 4 | US4 secrets | Create an API key; then create a credential | Raw value shows **once** in a high-contrast dialog; **Done** is disabled until "I have saved this" is checked; after Done the raw value is **unrecoverable** (list shows metadata only; refresh/cache never reveal it). Revoke a key → row disappears. **SC-003 / SC-004 / SC-007**. |
| 5 | US5 roles & path-rules | Assign a role (from the picker), revoke it (confirm); grant a path-rule (pattern), revoke it (confirm) | Assign/grant appear; revokes require a confirmation and then disappear. |
| 6 | US6 sessions | Open Sessions; click **Revoke All** | Active-session summary shown; confirm stays disabled until the exact word is typed; confirming revokes all and the summary updates. **SC-005**. |
| 7 | US7 delete | Header **Delete** | Confirm disabled until the client's **exact display name** is typed (trailing space / wrong case stay disabled); confirming deletes and returns to the list. **SC-005**. |
| 8 | US8 feedback+freshness | Perform each mutation above; then force a failure (e.g. revoke an already-revoked key) | Every action raises a success **or** failure notification and the affected view refreshes without a manual reload; failures show a meaningful message and no stale success. **SC-006**. |

## 3. Security spot-checks (SC-003 / SC-007)

- After dismissing a one-time key/credential dialog, open DevTools → Application → Local Storage and the SWR cache: the raw `key`/`secret` is **absent**. The Console shows **no** raw secret even if you force a malformed secret response (the `sensitive` no-log path — [contracts/mutation-boundary.md](./contracts/mutation-boundary.md)).
- The API Keys / Credentials lists render **metadata only** (id/prefix/label/timestamps) at all times outside the one-time dialog.

## 3. Security spot-checks (SC-003 / SC-007)

- After dismissing a one-time key/credential dialog, open DevTools → Application → Local Storage and the SWR cache: the raw `key`/`secret` is **absent**. The Console shows **no** raw secret even if you force a malformed secret response (the `sensitive` no-log path — [contracts/mutation-boundary.md](./contracts/mutation-boundary.md)).
- The API Keys / Credentials lists render **metadata only** (id/prefix/label/timestamps) at all times outside the one-time dialog.

### Automated coverage (Phase 11 — T056)

The manual DevTools cross-check above is **fully exercised in CI** by:

| Assertion | Automated spec |
|---|---|
| Raw `key`/`secret` absent from SWR cache after one-time dialog dismiss | `tests/features/users/secrets.test.tsx` (US4 — post-Done cache scan) |
| Raw `key`/`secret` absent from `localStorage` after dismiss | `tests/features/users/secrets.test.tsx` (US4) |
| Raw `key`/`secret` never logged to `console` (incl. malformed secret response) | `tests/lib/api/mutate.test.ts` (`sensitive: true` no-log path, T004) + `tests/features/users/secrets.test.tsx` |
| Ack gate blocks dismissal until checked (SC-004) | `tests/components/one-time-secret.test.tsx` |
| API Keys list shows metadata only (SC-007) | `tests/features/users/secrets.test.tsx` |

**Result (2026-07-01):** all of the above specs pass in `npm run test`. A reviewer may still perform the manual DevTools spot-check when validating against a live backend; it is optional given the automated proof.

## 4. Manual walkthrough status (Phase 11 — T057)

§2 above is a **reviewer-facing** walkthrough against a live `dashboard-api` BFF (or `make kind-example`). The **authoritative automated proof** for each user story is the per-story Vitest integration suite (stubbed `fetch`); full-stack Testcontainers coverage remains epic sub-issue **#38** (plan.md C1).

| SC | Criterion | Automated equivalent (passes in `npm run test`) |
|---|---|---|
| SC-001 | Locate client via search/filter and open detail | `tests/features/users/list.test.tsx` — search, filter, row→detail nav |
| SC-002 | Full onboarding flow (create → role → path-rule → credential → key) | Covered across `register.test.tsx`, `roles-pathrules.test.tsx`, `secrets.test.tsx` (AC-01 chain); authoritative E2E = #38 |
| SC-003 | One-time secret unrecoverable after dismiss | `tests/features/users/secrets.test.tsx` |
| SC-004 | Ack gate blocks dismissal | `tests/components/one-time-secret.test.tsx` |
| SC-005 | Typed gates block until exact match | `tests/components/typed-confirmation.test.tsx`, `sessions.test.tsx`, `delete.test.tsx` |
| SC-006 | Notify + revalidate on every mutation | `tests/features/users/notify-revalidate.test.tsx` |
| SC-007 | Metadata-only key/credential lists | `tests/features/users/secrets.test.tsx` |
| SC-008 | Empty/error states with retry | `list.test.tsx`, `detail.test.tsx`, `roles-pathrules.test.tsx`, `sessions.test.tsx` |

**Live-backend walkthrough (§2):** not executed in the Phase 11 CI agent environment (no pre-running BFF; spinning `make kind-example` deferred as non-blocking per tasks.md T057). Automated per-story specs above collectively exercise SC-001…SC-008 via stubbed fetch.

## 5. Known limitations (see research R7 / R8 — flagged risks)

- **Active-session count column** in the list is a **placeholder** (em-dash) until the BFF list projection is extended to include `activeSessionCount`; the **authoritative** count is on the client detail page. (Recommended follow-up: BFF list enhancement.)
- **Sorting** is **within the loaded page** only (client-side); global cross-page sort awaits a BFF `sort` param (recommended follow-up).

## References

- Consumption contract: [contracts/bff-consumption.md](./contracts/bff-consumption.md)
- Reusable patterns: [contracts/ui-patterns.md](./contracts/ui-patterns.md)
- Mutation boundary: [contracts/mutation-boundary.md](./contracts/mutation-boundary.md)
- Schemas + UI state: [data-model.md](./data-model.md)
- Backend contracts consumed: `specs/023-bff-users/contracts/users-api.md`, `specs/022-bff-meta-identity/contracts/meta-endpoints.md`
