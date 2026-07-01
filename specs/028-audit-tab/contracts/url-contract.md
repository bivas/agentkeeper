# Contract (exposed): Audit tab URL / deep-link query parameters

**Feature**: 028-audit-tab | **Direction**: this tab **exposes** this URL contract to bookmarks, shared links, and other tabs (e.g. the Sessions tab's "View audit events"). This is the tab's only cross-tab coupling — a **URL contract, not a code dependency** (spec Assumptions). Implemented via the scaffold `useFilterState`/`serializeFilters`/`parseFilters` (`src/lib/url/filterState.ts`).

**Route**: `/audit` (registered by the scaffold router). All state below lives in the query string of that route.

---

## 1. Parameters

Filter params use the **canonical BFF/auditor names** (data-model §3) so a URL maps 1:1 to an events query.

| Param | Type | Default (omitted when default) | Meaning |
|---|---|---|---|
| `range` | `1h`\|`6h`\|`24h`\|`7d`\|`custom` | `24h` | time-range preset; `custom` requires `start`+`end` |
| `start` | RFC3339 | — | custom-range start (only with `range=custom`) |
| `end` | RFC3339 | — | custom-range end (only with `range=custom`) |
| `actor_type` | string | — | exact `actor.type` |
| `actor_id` | string | — | exact `actor.id` |
| `actor_name` | string | — | exact `actor.name` |
| `action` | string | — | exact `action` |
| `target_type` | string | — | exact `target.type` |
| `target_id` | string | — | exact `target.id` |
| `target_name` | string | — | exact `target.name` |
| `result_status` | string | — | exact `result.status` |
| `correlation_id` | string | — | exact `correlationId` (set by "group by correlation id") |
| `source_service` | string | — | exact `source.service` |

**Not in the URL**: pagination cursors (`cursor`/`after_id`), live-tail on/off, drawer open state, saved-view selection. These are session-local (data-model §6) — opaque/stale-prone or ephemeral, so excluded to keep links clean and reproducible.

---

## 2. Guarantees

| # | Guarantee | Requirement |
|---|---|---|
| G1 | **Round-trip**: applying filters writes them to the URL; loading that URL reproduces the identical filtered view (for any operator). | FR-004, SC-002 |
| G2 | **Clean links**: default/empty values are omitted (`serializeFilters`); the minimal URL for the default view is just `/audit`. | FR-004 |
| G3 | **Deep-link / cross-tab**: another tab may navigate to `/audit?target_type=session&target_id=<id>` (or `?correlation_id=<cid>`) to pre-apply that filter; because param names are canonical, no translation is needed. | FR-004 (Sessions "View audit events") |
| G4 | **Graceful degradation**: unrecognized params are ignored; a param whose value fails its field schema (`safeParse`) is dropped, not fatal — the tab still renders with the valid remainder. | FR-004, edge case "unknown/invalid filter values" |
| G5 | **7-day cap on load**: a `custom` range with `end - start > 7d` arriving via URL is rejected with a clear message and not queried (same gate as interactive input). | FR-003 |
| G6 | **No free-text**: there is no free-text/search param — every param maps to a specific event field. | FR-002 |

---

## 3. Examples

| Intent | URL |
|---|---|
| Default view (last 24h) | `/audit` |
| Denied agent actions, last 7 days | `/audit?range=7d&actor_type=agent&result_status=denied` |
| Everything for one correlation id (group-by result) | `/audit?correlation_id=req-789` |
| Cross-tab: audit for a session target | `/audit?target_type=session&target_id=sess-abc` |
| Custom absolute window | `/audit?range=custom&start=2026-06-25T00:00:00Z&end=2026-06-27T00:00:00Z` |
| Applying a saved view | (equivalent to setting that view's params, e.g. `/audit?range=7d&source_service=secret-broker`) |

---

## 4. Contract test checklist (drives Vitest specs)

- [ ] Setting each of the 11 filters serializes to the expected param; clearing removes it (G1/G2).
- [ ] `parse(serialize(filters)) === filters` for all non-default combinations (G1, round-trip).
- [ ] Default view URL is `/audit` with no query string (G2).
- [ ] A deep link with `target_type`/`target_id` (and one with `correlation_id`) pre-applies the filter on load (G3, SC-002).
- [ ] An unknown param and a malformed value are ignored/dropped without crashing (G4).
- [ ] A `custom` range > 7 days in the URL is rejected with a message, not queried (G5).
- [ ] No free-text/search param is produced by any control (G6, FR-002).
