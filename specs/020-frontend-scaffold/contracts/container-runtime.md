# Contract: Deployable Container & Runtime API Targeting

**Feature**: 020-frontend-scaffold — FR-010, FR-011, FR-012 · US4 · SC-005

Three files at `web/dashboard/`: `Dockerfile`, `nginx.conf`, `docker-entrypoint.sh`.

## Image (`Dockerfile`)

- **Stage 1 (build)** `node:22-alpine`: `npm ci` → `npm run build` → produces `dist/`.
- **Stage 2 (runtime)** `nginx:1.27-alpine`: copy `dist/` to the web root, copy `nginx.conf` template + `docker-entrypoint.sh`.
- Runs as **non-root**, listens on container port **8080**, `ENTRYPOINT` = `docker-entrypoint.sh`.
- The runtime image contains **no Node toolchain and no secrets**.

## Runtime env (`docker-entrypoint.sh`)

| Env var | Required | Default | Effect |
|---|---|---|---|
| `DASHBOARD_API_URL` | no | `http://dashboard-api:8084` | Upstream the `/api/*` proxy targets |

- The entrypoint resolves `DASHBOARD_API_URL` (applying the default when unset) and renders `nginx.conf` via `envsubst` **at container start**, then `exec`s nginx.
- Changing the target is a **container env change — no image rebuild** (FR-011).
- Unset env → default upstream is used; the container still runs (FR-011 / edge case "no deploy-time API base provided").

## Proxy & header behavior (`nginx.conf`)

- `location / { try_files $uri /index.html; }` — serve the static SPA; SPA-route fallback to `index.html` for client-side routing (supports `app-shell.md` AC-AS2).
- `location /api/ { proxy_pass $DASHBOARD_API_URL; }` — reverse-proxy the app's API path to the backend (FR-010).
- **Header fidelity (FR-012)**: inbound `X-Forwarded-*` and operator-identity headers are **forwarded unchanged** and **not fabricated/overwritten**. Use `proxy_set_header` only to pass through existing values (or the proxy default) — do not synthesize identity headers.

## Acceptance

- **AC-CT1** (US4 AC#1 / FR-010 / SC-005): `docker run` serves the built static app and forwards `/api/*` requests to the configured upstream.
- **AC-CT2** (US4 AC#2 / FR-011 / SC-005): Starting the container with a custom `DASHBOARD_API_URL` targets that address **without a rebuild**; unset uses the default.
- **AC-CT3** (US4 AC#3 / FR-012 / SC-005): Forwarded-identity headers passing through are preserved (not stripped or fabricated).

## Smoke test (US4 — manual / CI; full Testcontainers suite is #38)

```bash
docker build -t agentkeeper-dashboard web/dashboard
docker run -d -p 8080:8080 -e DASHBOARD_API_URL=http://stub:9999 agentkeeper-dashboard
curl -fsS localhost:8080/            # → index.html (static app served)
# point DASHBOARD_API_URL at a stub that echoes headers; assert X-Forwarded-* preserved on /api/*
```
