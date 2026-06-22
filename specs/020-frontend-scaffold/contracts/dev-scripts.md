# Contract: Developer Scripts (`package.json`)

**Feature**: 020-frontend-scaffold — FR-002, FR-029 · US1 AC#1, AC#3 · SC-001

The `web/dashboard/package.json` MUST expose exactly the following eight scripts. Each MUST run from `web/dashboard/` and exit 0 on the empty shell.

| Script | Command | Purpose | Expected behavior (empty shell) |
|---|---|---|---|
| `dev` | `vite` | Local development server with HMR | Starts a dev server; serves the shell with working navigation |
| `build` | `tsc -b && vite build` | Production build **with type-check** | Type-checks all `src/`, emits `dist/`; exit 0, no TS/build errors |
| `lint` | `eslint .` | Lint TS/TSX | Exit 0, no errors (prototype/ excluded) |
| `format` | `prettier --write .` | Format the project | Rewrites files to Prettier style; exit 0 |
| `preview` | `vite preview` | Serve the built `dist/` locally | Serves the production build for local verification |
| `test` | `vitest run` | One-shot test run | All scaffold tests pass; exit 0 |
| `test:watch` | `vitest` | Watch-mode tests | Re-runs tests on change |
| `test:coverage` | `vitest run --coverage` | Coverage report | Runs tests + emits coverage (v8 provider); exit 0 |

## Acceptance

- **AC-DS1** (FR-002/FR-029): All eight script keys are present in `package.json`.
- **AC-DS2** (SC-001): On a clean checkout, `npm ci` then `npm run lint && npm run test && npm run build` all exit 0.
- **AC-DS3** (US1 AC#3): Listing scripts shows the full set (develop, build, lint, format, preview, test, watch tests, coverage).

## Notes

- `build` MUST include the type-check (`tsc -b`) so type errors fail the production build (FR-002 "with type-check").
- The Prettier and ESLint configs MUST exclude `web/dashboard/prototype/**` (research R1).
- A `format:check` (`prettier --check .`) variant MAY be added for CI but is not part of the required eight.
