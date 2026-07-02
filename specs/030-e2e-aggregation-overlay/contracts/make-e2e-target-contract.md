# Contract: `make e2e-*` target surface

Deployment-time CLI contract for the end-to-end aggregation feature. Mirrors the style of `specs/010-kind-up-dev/contracts/make-target-contract.md`. These targets are **additive** — they do not modify the frozen `kind-*` targets (research §5).

## Shared variables

| Variable | Default | Meaning |
|----------|---------|---------|
| `PROVIDER` | `file` | `file` \| `openbao` — selects `deploy/kustomize/e2e/${PROVIDER}` |
| `KIND_CLUSTER_NAME` | `agentkeeper` | kind cluster / kubectl context (`kind-<name>`) |
| `KIND_TIMEOUT` | `5m` | per-workload rollout timeout |
| `KIND_PORT_*` | 8080/8081/8082/8088 | host port-forward ports (as in `kind-*`) |
| `E2E_PORT_DASHBOARD` | `8090` | host port for `kubectl port-forward svc/dashboard-web :8080` (dashboard-web nginx entrypoint per #37) |
| `CERT_MANAGER_VERSION` | `v1.13.5` (≥ v1.13) | openbao path only |

## `make e2e-up`

**Effect**: brings the full stack up on kind for the selected provider.

| Step | file | openbao |
|------|------|---------|
| provider gate | accept `file` | accept `openbao` |
| create cluster | `kind-create` | `kind-create` |
| build images | `kind-build` (+ dashboard/nginx) | same |
| load images | `kind-load` | + `ghcr.io/openbao/openbao:latest` |
| platform add-ons | none | install cert-manager ≥ v1.13; apply `agentkeeper-ca` ClusterIssuer |
| apply overlay | `kubectl apply -k deploy/kustomize/e2e/file` | `…/e2e/openbao` |
| init/unseal | none | wait `job/openbao-init` **Complete** (init→unseal→KV v2→JWT auth+policy+role) |
| wait ready | ordered readiness incl. dashboard | + `openbao` before broker; init before smoke |
| seed | `secret-seeder` Job Complete | provider-appropriate seed |

**Exit codes**: `0` success; `64` unknown `PROVIDER` (list accepted set); non-zero + verbatim `kubectl`/diagnostic on any apply/readiness failure (fail loudly — edge cases "images not loaded", "dependencies absent", "OpenBao not initialized"). **Idempotent** (kind-create skip + `kubectl apply -k` semantics).

**Preconditions**: Docker running; `kind`/`kubectl`/`kustomize` present (preflight). openbao path additionally requires cert-manager installable.

## `make e2e-smoke`

**Effect**: runs the live BFF-path round trip against the running stack (both variants); asserts the correlated operator+service audit pair.

**Exit codes**: `0` full round trip + correlation match; `1` a step failed / correlation mismatch; `2` preflight (entrypoint/auditor unreachable, `jq`/`curl` missing). **Security**: never prints session tokens/secrets. Bounded wall-clock budget (mirror `example.sh` 30s / SC-001).

## `make e2e-down`

Alias to `make kind-down` (same cluster name). Idempotent; `0` when absent.

## Non-goals

- Not wired into `make all` / `make test` / `make test-system` (needs a live cluster; opt-in like `test-kind`).
- Does not alter `make kind-up` / `kind-*` behaviour or the `010` `assert_provider` gate.
