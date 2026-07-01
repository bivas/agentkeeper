# Operator Dashboard

React SPA scaffold for the AgentKeeper operator console. This is an empty-but-shippable foundation: shell navigation, validated fetch boundary, URL filter helpers, preference storage, and a container image with runtime API targeting.

## Prerequisites

- **Node.js 22 LTS**
- **npm** (ships with Node)

## Getting started

From this directory (`web/dashboard/`):

```bash
npm ci
npm run dev
```

Open the localhost URL printed by Vite. The app shell loads with Users, Sessions, and Audit routes.

## npm scripts

| Script | Description |
|---|---|
| `dev` | Start the Vite dev server with hot reload |
| `build` | Type-check with `tsc -b`, then produce a production build in `dist/` |
| `lint` | Run ESLint across the project |
| `format` | Format source files with Prettier |
| `preview` | Serve the production build locally for smoke testing |
| `test` | Run the Vitest suite once |
| `test:watch` | Run Vitest in watch mode |
| `test:coverage` | Run tests with v8 coverage reporting |

## Project layout

```
src/
  app/        App shell, routing table, shared header widgets
  config/     Runtime constants (API base path, refresh intervals)
  features/   Feature modules (e.g. audit/ — log viewer, live tail, export, saved views)
  lib/        Shared helpers (API fetch boundary, URL filters, preferences)
  routes/     Tab route components (AuditRoute renders src/features/audit/)
tests/        Vitest suites (app shell, lib helpers, features/audit, container smoke script)
```

Prototype HTML/JSX files live under `prototype/` for visual reference only — they are not part of the shipping build.

## Styling

Read [CONTRIBUTING-styling.md](./CONTRIBUTING-styling.md) before adding UI. Mantine owns component styling; Tailwind is for layout only.

## Further reading

- Feature quickstart: [`specs/020-frontend-scaffold/quickstart.md`](../../specs/020-frontend-scaffold/quickstart.md)
- Container runtime: build with `docker build -t agentkeeper-dashboard .` from this directory
