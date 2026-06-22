# Product Stability Validation Guide

This guide is the canonical, repeatable way to validate that a change to
Agentkeeper is **stable** before you push, open a PR, or cut a release. It
mirrors what a CI pipeline should run and is intended to be runnable end to
end from a clean checkout.

The flow has four ordered stages:

1. **Static gates (parallel)** — a fresh `lint`, `build`, `vulncheck`, and the
   UI `ui-lint`, all run concurrently.
2. **Images** — build the container images for all services.
3. **Tests** — the Go unit gate plus the UI unit gate, then the
   Testcontainers system suite.
4. **End-to-end on a fresh kind cluster** — tear down any existing cluster,
   bring the full stack up clean, and run the kind e2e suite against it.

> **TL;DR — the whole flow in one block.** Copy-paste this from the repo root.
> See the per-stage sections below for what each command does and why.
>
> ```bash
> # Stage 0 — one-time / "fresh" warm-up (pinned Go tools + UI node_modules).
> make tools ui-deps
>
> # Stage 1 — parallel static gates: lint + build + vulncheck + UI lint.
> make -j4 lint build vulncheck ui-lint
>
> # Stage 2 — build all five container images.
> make docker-build
>
> # Stage 3 — unit gates (Go + UI) then the system suite.
> make -j2 test-unit ui-test
> make test-system
>
> # Stage 4 — end-to-end on a FRESH kind cluster (heavy; needs Docker + kind).
> make kind-down                                 # discard any existing cluster
> make kind-up                                   # fresh bring-up (build+load+deploy+wait)
> make kind-port-forward-bg                       # background forwards (wait for /healthz 2xx)
> make test-kind                                  # //go:build kind e2e suite (40m timeout)
> make kind-port-forward-stop && make kind-down   # tear everything down
> ```

---

## 1. Prerequisites

| Tool | Minimum version | Used by | Install reference |
|------|-----------------|---------|-------------------|
| Go | 1.26+ (`go.mod` pins `go 1.26.2`) | `build`, `lint`, `vulncheck`, `test-*` | <https://go.dev/dl/> |
| Docker (daemon running) | Engine ≥ 20.10 | `docker-build`, `test-system` (Testcontainers) | <https://docs.docker.com/get-docker/> |
| Node.js + npm | Node ≥ 20 (developed against Node 26 / npm 11) | `ui-lint`, `ui-test` | <https://nodejs.org/> |
| GNU `make` | any | the whole flow | preinstalled on macOS / most Linux |

The Go lint / vulncheck tools are **self-bootstrapping**: `make tools` installs
pinned `goimports`, `golangci-lint`, `govulncheck`, and `kustomize` into the
workspace-local `.cache/tools/bin/` (gitignored). The UI tools are installed by
`make ui-deps` into `web/dashboard/node_modules/` from the committed
`package-lock.json`. Nothing needs to be on `$PATH` beyond `go`, `docker`, and
`npm`.

### What "fresh" means

For a genuinely fresh validation run (no cached tools, no cached test results,
no stale build output):

```bash
make clean              # removes ./bin, coverage.out, .cache/ (incl. pinned tools)
rm -rf web/dashboard/node_modules web/dashboard/coverage
make tools ui-deps      # reinstall pinned Go tools + UI deps
```

All Go test targets already pass `-count=1`, which disables the Go test result
cache, so every `make test-*` invocation re-executes the tests from scratch.

---

## 2. Stage 1 — Parallel static gates

Run a fresh **lint**, **build**, and **vulncheck** for the Go services plus
**ui-lint** for the admin console, concurrently:

```bash
# Warm the shared tool caches first so parallel jobs don't race installing them.
make tools ui-deps

# -j4 fans the four independent goals out across cores.
make -j4 lint build vulncheck ui-lint
```

| Gate | Target | What it checks |
|------|--------|----------------|
| Lint (Go) | `make lint` | `golangci-lint run ./...` — vet, staticcheck, formatting, and the rest of the pinned linter set. |
| Build (Go) | `make build` | Compiles all five binaries (`client-auditor`, `client-admin`, `session-manager`, `secret-broker`, `secret-seeder`) into `./bin/` with `CGO_ENABLED=0`. A clean compile is the cheapest stability signal. |
| Vulncheck (Go) | `make vulncheck` | `govulncheck ./...` — flags known CVEs reachable from the call graph. |
| Lint (UI) | `make ui-lint` | ESLint (flat config) over `web/dashboard/{app.jsx,data.js}`. See §5. |

> **Why warm the caches first?** `lint` and `vulncheck` share the
> `.cache/tools/bin/.tools-ok` sentinel as a prerequisite, and `ui-lint`
> depends on `ui-deps`. GNU `make -j` will build a shared prerequisite only
> once, but running `make tools ui-deps` up front keeps the parallel stage
> from spending time on installs and avoids any chance of two jobs racing to
> populate the same cache.

If any gate fails, fix it before proceeding — a failing static gate means the
later stages are validating something that should not ship.

---

## 3. Stage 2 — Build the images

```bash
make docker-build
```

This builds one image per service from the multi-stage `Dockerfile`
(`client-auditor`, `client-admin`, `session-manager`, `secret-broker`,
`secret-seeder`), each tagged `:latest`. Requires a running Docker daemon.

Building the images before the test stage validates that the production
artifact assembles cleanly (correct build target, non-root runtime layer,
etc.) and produces the images the kind-based end-to-end suite consumes (§7).

---

## 4. Stage 3 — Tests

### 4.1 Unit gates (fast)

```bash
make -j2 test-unit ui-test
```

| Gate | Target | Scope |
|------|--------|-------|
| Go unit | `make test-unit` | `go test -race -count=1 -coverprofile=coverage.out ./pkg/... ./internal/... ./cmd/...` — race-detector-enabled unit coverage across libraries, service internals, and command config. |
| UI unit | `make ui-test` | `vitest run` over `web/dashboard/test/**` (jsdom). See §5. |

`test-unit` does **not** require Docker; `ui-test` requires only Node. The two
are independent and safe to run in parallel.

### 4.2 System suite (Testcontainers)

```bash
make test-system
```

`make test-system` first runs `kustomize-check` (guards the OpenBao overlay
against its golden manifest), then:

```text
go test -race -count=1 -tags=system -timeout=20m ./tests/system/... ./internal/...
```

- **Requires Docker** — the suite spins up real PostgreSQL (and, for the
  OpenBao paths, OpenBao) containers via Testcontainers-go.
- **It is large.** Expect a multi-minute run; the per-package timeout is raised
  to `20m`. If a constrained sandbox terminates the run early, `make test-unit`
  is the documented partial-coverage fallback — it is **not** a substitute for
  a full `make test-system` pass.

### 4.3 Convenience aggregate

`make test` runs `test-unit` + `test-system` (Go only). The UI unit gate
(`ui-test`) is intentionally separate, so include it explicitly as shown in
§4.1 when validating the full product.

---

## 5. UI gates (`web/dashboard`)

The admin console under `web/dashboard/` is a **static, build-less mockup**
(React UMD + in-browser Babel, driven by a mock data layer). It still carries
first-class lint and unit-test coverage so UI regressions are caught by the
same validation flow as the Go services.

| Gate | Command | Tooling |
|------|---------|---------|
| `make ui-lint` | `npm run lint` → `eslint .` | ESLint 9 (flat config) + `eslint-plugin-react` |
| `make ui-test` | `npm test` → `vitest run` | Vitest 4 + jsdom + `@testing-library/react` |

Coverage is also available:

```bash
cd web/dashboard && npm run coverage   # vitest run --coverage (v8)
```

### What is covered

- **`data.js`** — the mock data layer is fully exercised: `uuid()` shape and
  uniqueness, presence of every published collection on `window.AK_DATA`,
  referential integrity (path-rule / session / API-key maps point at real
  clients, client roles resolve to defined roles, secrets resolve to defined
  providers), and the `trailFor()` branch logic.
- **`app.jsx`** — a jsdom smoke test mounts the application shell (`App`,
  `Sidebar`, `Topbar`, `pageLabel`, `applyTweaks`) with minimal stubs for the
  runtime globals and asserts the console boots, renders the AgentKeeper
  chrome, defaults to the overview route, and applies the tweak defaults to
  `<html>`.

### Documented scope / gap

The console's `AgentKeeper Console.html` loads several sibling modules —
`components.jsx`, `tweaks-panel.jsx`, and `pages/*.jsx`
(`OverviewPage`, `ClientsPage`, …) — that **are not committed to the repo**
(`web/dashboard/pages/` is empty). Lint and unit coverage are therefore scoped
to the committed sources (`app.jsx`, `data.js`):

- ESLint declares those runtime modules as readonly globals (and `SystemHealth`
  is added in `eslint.config.js`) so `no-undef` does not flag the intentional
  global wiring.
- The `app.jsx` unit test stubs them so the shell can mount.

When the missing modules are committed, extend `eslint.config.js`,
`vitest.config.js` `coverage.include`, and the test suite to cover them.

---

## 6. Stage 4 — End-to-end on a fresh kind cluster

**Is there an e2e suite that installs the system and validates it? Yes** —
`make test-kind`, and it has its own dedicated Make target.
**Does it validate the UI? No** (see the subsection at the end).

`make test-kind` runs the kind-based end-to-end suite
(`tests/system/kind/*_test.go`, gated by `//go:build kind`). It validates the
complete **HTTP API** flow against a real, installed stack on a
[kind](https://kind.sigs.k8s.io/) cluster (Postgres + all four services + the
secret-seeder Job):

```text
register-client → create-role → assign-role → grant-path-rule →
mint-credentials → open-session → read-secret → ping-audit
```

To get a trustworthy stability signal, run this stage against a **fresh**
cluster — never one left over from a previous run, which could mask a broken
bring-up or carry stale images:

```bash
# 1. Discard any existing cluster so the bring-up is exercised from scratch.
#    Idempotent — a no-op if no 'agentkeeper' cluster exists.
make kind-down

# 2. Fresh bring-up: builds images, creates the cluster, loads images,
#    deploys the dev overlay, and waits for ordered readiness.
make kind-up

# 3. Background port-forwards (returns once /healthz is 2xx on all four ports).
make kind-port-forward-bg

# 4. Run the e2e suite (the dedicated target; 40m timeout).
make test-kind

# 5. Tear everything down so the next run also starts fresh.
make kind-port-forward-stop
make kind-down
```

`make test-kind` does **not** create or tear down the cluster itself — it
expects the stack to already be up, which is why Stage 4 wraps it with the
`kind-*` lifecycle targets. The suite is **opt-in** and intentionally **not**
wired into `make test` / `make test-system`, because it requires Docker + kind
and a multi-minute cluster bring-up. See [`docs/kind.md`](./kind.md) for the
full contributor walkthrough, the port table, and the troubleshooting matrix.

> **`PROVIDER=file` only.** Stage 4 covers the default file-provider stack.
> `PROVIDER=openbao` is out of scope for the kind contributor surface and exits
> with a diagnostic (see `docs/kind.md` §8).

### There is no UI / browser e2e

The kind e2e suite drives HTTP endpoints only — there is no browser automation
(no Playwright/Selenium/Cypress) and **no validation of the dashboard UI**. The
`web/dashboard/` console is a standalone static mockup: it is not served by any
service, not embedded in any binary, and not deployed to the kind cluster.

UI confidence comes from the **UI gates in §5** (`ui-lint` + `ui-test`), not
from an installed-on-kind browser test. Wiring a real browser e2e against a
served dashboard would require first deploying the console into the cluster and
pointing it at the live APIs — that is a follow-up, not part of this flow.

---

## 7. Make-target reference

| Target | Stage | Requires | Notes |
|--------|-------|----------|-------|
| `make tools` | warm-up | Go | Installs pinned Go tools into `.cache/tools/bin/`. |
| `make ui-deps` | warm-up | npm | Installs `web/dashboard/node_modules` from the lockfile; no-op once present. |
| `make lint` | 1 | Go tools | `golangci-lint run ./...` |
| `make build` | 1 | Go | Compiles all five binaries to `./bin/`. |
| `make vulncheck` | 1 | Go tools | `govulncheck ./...` |
| `make ui-lint` | 1 | npm | ESLint over the dashboard sources. |
| `make docker-build` | 2 | Docker | Builds all five service images. |
| `make test-unit` | 3 | Go | Race-enabled unit tests + coverage. |
| `make ui-test` | 3 | npm | Vitest/jsdom unit tests. |
| `make test-system` | 3 | Docker | Testcontainers system suite (`-tags=system`, 20m). |
| `make test` | 3 | Docker | `test-unit` + `test-system` (Go only). |
| `make kind-down` | 4 | kind | Deletes the `agentkeeper` cluster; idempotent (no-op if absent). |
| `make kind-up` | 4 | Docker + kind | Fresh bring-up: build + load images, create cluster, deploy, wait. |
| `make kind-port-forward-bg` | 4 | kind | Background port-forwards; returns once `/healthz` is 2xx. |
| `make test-kind` | 4 | Docker + kind | Opt-in kind end-to-end (HTTP flow), 40m timeout. |
| `make kind-port-forward-stop` | 4 | kind | Stops the background port-forwards; idempotent. |

---

## 8. CI ordering note

A CI pipeline should fail fast on the cheap gates before paying for the
expensive ones. The recommended ordering matches this guide: run Stage 1 in
parallel, gate Stage 2 (images) on Stage 1 passing, run the Stage 3 unit gates
in parallel, then the system suite. Stage 4 (the fresh-kind e2e) is the
heaviest gate — run it on an **ephemeral** cluster (always `make kind-down`
before `make kind-up`) as a separate, longer-running job (nightly or
on-demand / pre-release) rather than a per-commit gate.
