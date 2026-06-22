# Quickstart: Operator Dashboard Frontend Scaffold

**Feature**: 020-frontend-scaffold
**Audience**: reviewers validating the empty-but-shippable SPA foundation.

This guide proves the scaffold satisfies SC-001…SC-005. It references the contracts in `contracts/` rather than restating implementation detail.

## Prerequisites

- Node.js 22 LTS + npm (research R10).
- Docker (for the US4 container check).
- All commands run from `web/dashboard/` unless noted.

---

## 1. Empty-shell build/lint/test gate (US1 · SC-001)

```bash
cd web/dashboard
npm ci
npm run lint        # → exit 0, no errors
npm run test        # → all scaffold tests pass
npm run build       # → tsc -b && vite build → dist/, exit 0
```

**Expected**: every command exits 0 on the empty shell. See `contracts/dev-scripts.md`.

Confirm all eight scripts exist (US1 AC#3):

```bash
npm run            # lists dev, build, lint, format, preview, test, test:watch, test:coverage
```

---

## 2. Shell + navigation (US1 · SC-002)

```bash
npm run dev         # open the printed localhost URL
```

**Expected**: the Mantine `AppShell` renders with a header (breadcrumb + operator-identity widget) and a navbar (Users / Sessions / Audit). Click each NavLink → the route loads **within** the shell; the breadcrumb + active link update; no full page reload. `/` redirects to `/users`. See `contracts/app-shell.md`.

---

## 3. Validated fetch boundary (US2 · SC-003)

Covered by the automated boundary test:

```bash
npm run test -- fetcher
```

**Expected**: a schema-matching response returns typed data to the component; a schema-violating response triggers a Mantine notification + a `console.error` of the raw payload and surfaces as an SWR error (no unvalidated data rendered). Window-focus/reconnect revalidation is on; `refreshInterval` is available per hook. See `contracts/fetch-boundary.md`.

---

## 4. URL filter-state + preference helpers (US3 · SC-004)

```bash
npm run test -- filterState preferences
```

**Expected**: `serialize → parse` round-trips filter state (so a shared/reloaded URL restores filters); `setPreference → getPreference` round-trips a preference (so it survives a revisit); a throwing `localStorage` is handled gracefully without breaking the app. See `contracts/lib-helpers.md`.

---

## 5. Container with runtime API targeting (US4 · SC-005)

```bash
# from repo root
docker build -t agentkeeper-dashboard web/dashboard

# default upstream (DASHBOARD_API_URL unset → http://dashboard-api:8084)
docker run --rm -d -p 8080:8080 --name akdash agentkeeper-dashboard
curl -fsS localhost:8080/ | head    # static SPA served (index.html)
docker rm -f akdash

# custom upstream at runtime (no rebuild)
docker run --rm -d -p 8080:8080 -e DASHBOARD_API_URL=http://my-bff:8084 --name akdash agentkeeper-dashboard
# requests to /api/* proxy to my-bff:8084, preserving inbound X-Forwarded-* headers
docker rm -f akdash
```

**Expected**: the static app is served; `/api/*` proxies to the configured upstream; changing `DASHBOARD_API_URL` needs no rebuild; the default applies when unset; forwarded-identity headers are preserved (not fabricated). See `contracts/container-runtime.md`.

---

## 6. Styling convention (FR-013/FR-024)

```bash
sed -n '1,40p' web/dashboard/CONTRIBUTING-styling.md
```

**Expected**: the doc states "Mantine for components, Tailwind for layout only" and the preflight-disabled note. See `contracts/styling-convention.md`.

---

## Success criteria mapping

| Check | Success criterion |
|---|---|
| §1 | SC-001 — clone/install/build-lint-test clean on the empty shell |
| §2 | SC-002 — three routes load within the shell; navigation works first run |
| §3 | SC-003 — validated fetch returns valid data; 100% of failures notify + log |
| §4 | SC-004 — filter state survives URL round-trip; preferences survive revisit |
| §5 | SC-005 — container runs with deploy-time API base, no rebuild, headers preserved |

> The full-stack Testcontainers system suite (dashboard against the live BFF + backends) is owned by epic sub-issue **#38** and is out of scope for this scaffold.
