# Contract: Library Helpers — URL Filter-State Sync & localStorage Preferences

**Feature**: 020-frontend-scaffold — FR-008, FR-009 · US3 · SC-004

## A. URL filter-state sync (`src/lib/url/filterState.ts`)

Mirrors a view's filter state into the page URL query string for shareable/bookmarkable links (FR-008). Built on React Router `useSearchParams` (research R8).

```text
serializeFilters<T extends Record<string, unknown>>(filters: T): URLSearchParams
parseFilters<T>(params: URLSearchParams, schema: ZodType<T>): T
useFilterState<T>(schema: ZodType<T>, defaults: T): [T, (next: Partial<T>) => void]
```

Rules:
- `serializeFilters` **omits** keys whose value equals the default/empty value (clean links).
- Array values serialize as repeated params (or comma-joined — documented in the module); `parseFilters` reverses it.
- `parseFilters` returns the schema default for any absent/invalid param (never throws on a malformed URL).
- `useFilterState` reads from / writes to the URL; the URL is the single source of truth (no duplicate component state).

### Acceptance
- **AC-URL1** (US3 AC#1 / FR-008 / SC-004): For any filter object `f`, `parseFilters(serializeFilters(f), schema)` equals `f` for all non-default fields → reloading/sharing the URL restores the same filter state.
- **AC-URL2**: A URL with no filter params yields `defaults`.

### Test contract (`tests/lib/filterState.test.ts`, US3)
- Round-trip a representative filter object; assert equality after serialize→parse.
- Assert defaults are omitted from the query string and restored on parse.
- **Router context (D1)**: `serializeFilters`/`parseFilters` are pure and need no Router. Tests that render the `useFilterState` hook MUST wrap it in `MemoryRouter` (it builds on `useSearchParams`) so US3 is testable independently of US1's app bootstrap.

## B. localStorage preferences (`src/lib/storage/preferences.ts`)

Persists/restores operator preferences (saved views, polling preference) with graceful degradation (FR-009).

```text
getPreference<T>(key: string, fallback: T): T
setPreference<T>(key: string, value: T): void   // never throws
removePreference(key: string): void
```

Rules:
- Keys are namespaced `ak-*` (e.g. `ak-sess-refresh`, `ak-saved-views`).
- Values are JSON-serialized.
- `getPreference`: returns `fallback` on miss or JSON-parse failure (resilient to corrupted/legacy values).
- `setPreference`: wraps writes in try/catch — a `QuotaExceededError` or unavailable `localStorage` (private mode) is caught + logged, **never thrown** (FR-009 graceful degradation; edge case "storage unavailable or full").

### Acceptance
- **AC-PREF1** (US3 AC#2 / FR-009 / SC-004): `setPreference(k, v)` then `getPreference(k, fallback)` returns `v` (survives a revisit).
- **AC-PREF2** (FR-009 edge case): With `localStorage` throwing on write, `setPreference` does not throw and the app continues; `getPreference` returns the fallback.

### Test contract (`tests/lib/preferences.test.ts`, US3)
- Round-trip a value through set→get.
- Mock `localStorage.setItem` to throw → assert `setPreference` swallows it and the app is unaffected; assert `getPreference` returns the fallback for a missing/corrupt key.
