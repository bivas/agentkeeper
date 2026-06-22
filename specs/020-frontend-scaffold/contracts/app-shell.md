# Contract: Application Shell & Routing

**Feature**: 020-frontend-scaffold — FR-003, FR-004 · US1 AC#2 · SC-002

## Shell regions (Mantine `AppShell`)

The app MUST render a persistent shell hosting all tab content:

| Region | Requirement |
|---|---|
| `AppShell.Header` | MUST contain (a) a **breadcrumb area** reflecting the active route, and (b) an **operator-identity widget** (placeholder component; real identity wired by the BFF `/api/me` later) |
| `AppShell.Navbar` | MUST contain `NavLink`s for **Users**, **Sessions**, **Audit**, each with a `@tabler/icons-react` icon, marking the active route |
| `AppShell.Main` | MUST render the active route's element (router `<Outlet />`) |

## Route table

| Path | Component | State |
|---|---|---|
| `/` | redirect → `/users` | — |
| `/users` | `UsersRoute` | empty placeholder |
| `/sessions` | `SessionsRoute` | empty placeholder |
| `/audit` | `AuditRoute` | empty placeholder |
| `*` | not-found placeholder **inside** the shell | — |

- Routing is **client-side** (React Router v7, `createBrowserRouter`) — no full page reload on navigation (FR-004).
- All three primary routes are present and resolvable from first run (initially empty content) (FR-004).

## Behavior

- **AC-AS1** (US1 AC#2 / SC-002): Navigating between `/users`, `/sessions`, `/audit` loads each route **within** the shell (header + navbar stay mounted); the breadcrumb and active NavLink update.
- **AC-AS2**: Direct navigation to a route URL (e.g. reload on `/audit`) renders that route within the shell (client-side router with browser history; the container serves `index.html` for unknown paths — see `container-runtime.md`).
- **AC-AS3**: `/` redirects to `/users`.

## Test contract (`tests/app/appshell.test.tsx`, US1)

- Renders the shell; asserts header (breadcrumb + operator-identity region) and navbar with three NavLinks are present.
- Uses user-event to click each NavLink; asserts the corresponding route content renders and the active NavLink/breadcrumb updates while the shell persists.
