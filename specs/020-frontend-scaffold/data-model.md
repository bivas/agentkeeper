# Data Model: Operator Dashboard Frontend Scaffold

**Feature**: 020-frontend-scaffold
**Date**: 2026-06-21

This feature introduces **no database, no API resource, and no server-side persistence**. The "data model" is the set of small **client-side type/state shapes** the scaffold defines and that every later tab reuses. All shapes are TypeScript types; persistent state lives only in the **URL query string** (filter state) and **`localStorage`** (operator preferences).

> Domain schemas for `User`, `Session`, and `AuditEvent` are **deliberately deferred** to their tab features (#34/#35/#36). The scaffold ships only the generic plumbing plus a minimal example/health schema used by boundary tests. Defining domain schemas now would be speculative (constitution Principle II / IV).

---

## 1. RuntimeConfig (in-memory, build- and runtime-derived)

Resolves where the SPA sends API calls and the per-view refresh defaults.

| Field | Type | Required | Default | Source |
|---|---|---|---|---|
| `apiBasePath` | string | yes | `/api` | constant in `src/config/runtime.ts` — the SPA always calls same-origin `/api/*` (research R6) |
| `defaultRefreshMs` | number \| null | no | `null` (off) | constant; per-view hooks override via the `refreshInterval` seam |
| `liveRefreshChoicesMs` | number[] | no | `[5000, 15000, 30000, 60000]` | constant seam for Sessions/Audit polling dropdowns (later tabs) |

**Validation**:
- `apiBasePath` MUST start with `/` (same-origin path, never an absolute URL — enforces R6 "no baked URL").

**Note**: The *actual* backend address is **not** part of this in-browser model. It is an **nginx runtime concern** (`DASHBOARD_API_URL`, see §6 and `contracts/container-runtime.md`), resolved at container start, invisible to the bundle.

---

## 2. NavRoute (in-memory, static route registry)

The route table driving both the router and the navbar `NavLink`s (FR-003/FR-004).

| Field | Type | Required | Description |
|---|---|---|---|
| `path` | string | yes | URL path: `/users`, `/sessions`, `/audit` |
| `label` | string | yes | Navbar label: `Users`, `Sessions`, `Audit` |
| `icon` | component | yes | `@tabler/icons-react` icon for the NavLink |
| `element` | React element | yes | The tab route component (empty placeholder for now) |

**Rules**:
- Exactly three primary routes in this scaffold (FR-004).
- `/` redirects to the first route (`/users`).
- An unknown path renders a not-found placeholder within the shell.
- Each `path` is unique.

**State transitions**: None — static registry; navigation is handled by the router.

---

## 3. ValidatedFetchResult<T> & ValidationError (in-memory, transport boundary)

The shapes produced by the SWR + Zod boundary (`src/lib/api/`, FR-005/006/007).

**`ValidatedFetchResult<T>`** mirrors SWR's return, parameterized by the Zod-inferred type:

| Field | Type | Description |
|---|---|---|
| `data` | `T \| undefined` | Present only after a response **passes** `schema.parse` |
| `error` | `Error \| undefined` | Network error or `ValidationError` |
| `isLoading` | boolean | SWR loading state |
| `mutate` | function | SWR revalidation trigger |

**`ValidationError`** (typed error thrown by the fetcher on `ZodError`):

| Field | Type | Description |
|---|---|---|
| `name` | `'ValidationError'` | Discriminator |
| `message` | string | Human summary (e.g. `"Response failed validation for /api/...".`) |
| `url` | string | The request key/URL |
| `issues` | `ZodIssue[]` | Parsed Zod issues (logged, not shown raw to users) |
| `rawPayload` | unknown | The original unparsed body (console-logged for diagnosis) |

**Boundary behavior (validation rules)**:
- Valid response → `data` is the parsed, typed value; `error` undefined (AC US2#1).
- Invalid response → `data` stays `undefined`; a Mantine notification fires; `console.error(rawPayload, issues)`; `error` is a `ValidationError` (AC US2#2; FR-006: never pass unvalidated data).
- `refreshInterval` (ms) is an optional per-call option; window-focus + reconnect revalidation are on globally (AC US2#3; FR-007).

---

## 4. FilterState (URL-synced, per-view)

A view's active filters, mirrored to the page URL query string so links are shareable/bookmarkable (FR-008). The scaffold ships the **generic** helper; each tab supplies its own Zod schema + defaults.

| Aspect | Rule |
|---|---|
| Shape | A flat record `Record<string, string \| string[] \| number \| boolean>` validated by a per-view Zod schema |
| Serialize | `serializeFilters(filters)` → `URLSearchParams`; **default/empty values are omitted** to keep links clean |
| Parse | `parseFilters(searchParams, schema)` → typed filters; absent param → schema default |
| Round-trip | `parse(serialize(x)) === x` for all non-default fields (AC US3#1 / FR-008) |
| Source of truth | The URL (via React Router `useSearchParams`) — never duplicated in component state |

**State transitions**: `setFilters(next)` writes to the URL; a reload/share re-reads the same state from the URL.

---

## 5. OperatorPreference (localStorage-persisted)

Locally persisted operator settings (saved views, polling preference) (FR-009).

| Field | Type | Description |
|---|---|---|
| `key` | string | Namespaced storage key (`ak-*`, e.g. `ak-sess-refresh`, `ak-saved-views`) |
| `value` | JSON-serializable | The preference payload (e.g. a refresh interval, a list of saved filter sets) |

**Access contract (`src/lib/storage/preferences.ts`)**:
- `getPreference<T>(key, fallback)` → parsed value or `fallback` on miss/parse-error.
- `setPreference<T>(key, value)` → JSON-stringify + write; **never throws** on quota/unavailable — caught + logged (FR-009 graceful degradation; edge case "storage unavailable or full").
- `removePreference(key)` → delete; no-op if absent.

**Validation**: Reads that fail JSON parse are treated as a miss and return the fallback (resilient to corrupted/legacy values).

**State transitions**: set → persisted across visits; restored on next load (AC US3#2 / FR-009).

---

## 6. RuntimeApiTarget (container-level env, NOT in the JS bundle)

The deploy-time backend address — owned by nginx, documented here for completeness (FR-011/FR-012). See `contracts/container-runtime.md`.

| Field | Type | Required | Default | Source |
|---|---|---|---|---|
| `DASHBOARD_API_URL` | URL string | no | `http://dashboard-api:8084` | container env, read by `docker-entrypoint.sh` |

**Rules**:
- When unset at container start, the default upstream is used (FR-011 / edge case "no deploy-time API base provided") — the container still runs.
- Set without rebuilding the image (FR-011).
- Inbound `X-Forwarded-*` / operator-identity headers are forwarded unchanged and never fabricated (FR-012).

---

## Relationships

```text
RuntimeConfig.apiBasePath ('/api')
        │  (same-origin request)
        ▼
  useValidatedSWR<T>(key, schema, { refreshInterval? })
        │  fetch → res.json() → schema.parse()
        ├── valid   → ValidatedFetchResult.data : T        → component
        └── invalid → Mantine notification + console.error(rawPayload)
                      → throw ValidationError → ValidatedFetchResult.error

NavRoute[]  ── drives ──>  Router (3 routes) + AppShell.Navbar (NavLinks)

FilterState  ──serialize──>  URL query params  ──parse──>  FilterState   (shareable)

OperatorPreference  ──setPreference──>  localStorage  ──getPreference──>  restored on revisit

(at container start)
DASHBOARD_API_URL env ── docker-entrypoint.sh (envsubst) ──> nginx /api/ proxy_pass
                                                              (preserves X-Forwarded-*)
```

---

## Deferred (out of scope — later tab features)

| Shape | Owner |
|---|---|
| `User` / role / path-rule / api-key / credential schemas | Users tab (#34) |
| `Session` / client-grouped aggregation schemas | Sessions tab (#35) |
| `AuditEvent` / 11-filter / export schemas | Audit tab (#36) |

The scaffold's generic boundary (`useValidatedSWR<T>`), URL-sync, and preference helpers are designed so these add **only their schemas**, not new plumbing.
