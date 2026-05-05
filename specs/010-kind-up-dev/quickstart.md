# Quickstart — One-Command Kind Bring-Up (`make kind-up`)

**Feature**: `010-kind-up-dev` · **Audience**: contributor onboarding
**Doubles as the source for `docs/kind.md`** (FR-100; `docs/kind.md`
cross-links this file from `docs/development.md`).

This walkthrough is the contributor surface for the file-provider
stack on a single-node Kind cluster. After running `make tools && make
kind-up`, every Deployment in the `agentkeeper` namespace is Ready and
the documented HTTP demo flow works end-to-end against the cluster.

The OpenBao path (`PROVIDER=openbao`) is **out of scope** for this
feature — invoking it exits with a diagnostic pointing at the AGE-7
follow-up issue (Decision 6 in `research.md`).

---

## 1. Prerequisites

| Tool | Minimum version | Install reference |
|------|-----------------|-------------------|
| Docker (daemon running) | Engine ≥ 20.10 | https://docs.docker.com/get-docker/ |
| `kind` | ≥ v0.20 | https://kind.sigs.k8s.io/docs/user/quick-start/#installation |
| `kubectl` | ≥ v1.29 | https://kubernetes.io/docs/tasks/tools/ |
| `bash` | ≥ 4 | macOS users: `brew install bash` |
| `make` | (any GNU make) | preinstalled on macOS / most Linux |
| Go | ≥ 1.26 | https://go.dev/dl/ — only needed for `make tools` and tests |

**Resource budget** (host minimums for the file-provider path):

| Resource | Budget | Notes |
|----------|--------|-------|
| RAM | 4 GiB free | Postgres + four services + Kind control plane |
| Disk | 10 GiB free | Docker images (~2 GiB) + Kind node + audit PVC + postgres data |
| CPU | 2 cores recommended | Single-core works but `kind-up` may approach the 5 min `KIND_TIMEOUT` |

If the host falls below the RAM/disk budget, `kind-wait` will fail with
a `pending-pvc` or `crashloop` diagnostic (the failing pod will name
the resource pressure cause; see §Troubleshooting).

---

## 2. The 60-second smoke test

```bash
# One-time: install pinned dev tools (goimports, golangci-lint, govulncheck, kustomize)
make tools

# One command: build images, create cluster, load images, deploy stack, wait for Ready
make kind-up
```

When the command exits 0 (typical wall clock 5–8 minutes on a clean
machine — see SC-001), confirm with:

```bash
make kind-status
```

Expected output (abridged):

```text
Deployments in namespace agentkeeper:
  client-auditor    1/1   Available
  client-admin      1/1   Available
  session-manager   1/1   Available
  secret-broker     1/1   Available

StatefulSets in namespace agentkeeper:
  postgres          1/1   Ready

PVCs:
  client-auditor-data     Bound    pvc-...
  data-postgres-0         Bound    pvc-...
  secret-broker-audit     Bound    pvc-...
  secret-broker-secrets   Bound    pvc-...

Services:
  client-auditor    ClusterIP  10.x.x.x  endpoints=1
  client-admin      ClusterIP  10.x.x.x  endpoints=1
  session-manager   ClusterIP  10.x.x.x  endpoints=1
  secret-broker     ClusterIP  10.x.x.x  endpoints=1
  postgres          ClusterIP  10.x.x.x  endpoints=1
```

---

## 3. Port-forward to localhost

In a second terminal:

```bash
make kind-port-forward
```

This forwards (defaults; override via `make kind-port-forward
KIND_PORT_BROKER=18080 ...`):

| Host port | → | In-cluster Service:port |
|-----------|---|--------------------------|
| `localhost:8080` | → | `secret-broker:8080` |
| `localhost:8081` | → | `client-admin:8081` |
| `localhost:8082` | → | `session-manager:8082` |
| `localhost:8088` | → | `client-auditor:8088` |

`Ctrl+C` cleanly terminates all four forwards.

Smoke check the four `/healthz` endpoints (SC-002 — each MUST 2xx
within 1 s):

```bash
for port in 8080 8081 8082 8088; do
  curl -fsS -o /dev/null -w "localhost:$port → %{http_code}\n" \
    "http://localhost:$port/healthz"
done
```

Expected:

```text
localhost:8080 → 200
localhost:8081 → 200
localhost:8082 → 200
localhost:8088 → 200
```

---

## 4. Walk the full HTTP demo (US-2)

With `make kind-port-forward` running in the background, the existing
HTTP demo flow from `docs/development.md` works against Kind:

```bash
# 1. Register a client
client_id=$(curl -fsS -X POST http://localhost:8081/v1/clients \
  -H 'Content-Type: application/json' \
  -d '{"name":"demo"}' | jq -r .id)

# 2. Create a role
role_id=$(curl -fsS -X POST http://localhost:8081/v1/roles \
  -H 'Content-Type: application/json' \
  -d "{\"name\":\"reader\",\"client_id\":\"$client_id\"}" | jq -r .id)

# 3. Add a path-rule
curl -fsS -X POST http://localhost:8081/v1/path-rules \
  -H 'Content-Type: application/json' \
  -d "{\"role_id\":\"$role_id\",\"path\":\"/demo/*\",\"verbs\":[\"read\"]}"

# 4. Create credentials
secret_id=$(curl -fsS -X POST http://localhost:8081/v1/clients/$client_id/credentials \
  | jq -r .secret)

# 5. Open a session
token=$(curl -fsS -X POST http://localhost:8082/v1/sessions \
  -u "$client_id:$secret_id" | jq -r .token)

# 6. Read a secret through the broker
curl -fsS -H "Authorization: Bearer $token" \
  http://localhost:8080/v1/secrets/demo/example
```

Each step MUST return 2xx. After the flow completes, query the central
auditor — every event from the three calling services should be visible
(US-2 acceptance scenario 2; FR-063 audit-restart-safety):

```bash
curl -fsS "http://localhost:8088/v1/events?session_id=$token" | jq .
```

Expected: an array of audit events, with at least one entry whose
`actor.service` is each of `client-admin`, `session-manager`,
`secret-broker`.

---

## 5. Debugging loop (US-3)

If `make kind-up` failed mid-way, or you've manually deleted a pod and
want to re-check ordered readiness without re-running the entire
bring-up:

```bash
make kind-wait
```

This blocks until ordered readiness is met (postgres → admin → session
→ broker → auditor) or fails with an actionable diagnostic naming the
failing resource. It does NOT re-build images, re-create the cluster,
or re-apply manifests — it is pure-read.

Combined with `make kind-status` for an at-a-glance health table,
these two targets are the inner debugging loop.

---

## 6. Teardown (US-4)

```bash
make kind-down
```

Deletes the `agentkeeper` Kind cluster and releases its Docker
container state. Idempotent — running it a second time when no cluster
exists exits 0 with a `cluster '<name>' absent, no-op` line.

To verify:

```bash
kind get clusters | grep -qx agentkeeper && echo "STILL THERE" || echo "GONE"
docker ps -a --filter name=agentkeeper-control-plane
```

---

## 7. Troubleshooting matrix

When `make kind-up` (or `make kind-wait`) fails, the diagnostic
follows the format pinned in `contracts/make-target-contract.md` §
Diagnostic Format:

```text
kind-wait: <kind>/<name> failed readiness in namespace <namespace>
           reason: <root-cause-class>
           next:   <suggested kubectl command>
```

| `reason` | What it means | First debugging step |
|----------|---------------|----------------------|
| `image-pull-backoff` | A Deployment's `image:` tag does not match anything loaded into Kind. Most often caused by `make kind-build` not running before `make kind-load`, or by a manifest regression that reverted to `agentkeeper:latest`. | `make kind-build && make kind-load` then `make kind-wait`. If the image tag is `agentkeeper:latest`, the manifest has regressed — the FR-020 fix is missing. |
| `pending-pvc` | A pod is waiting on a PVC that never bound. Usually means the host is out of disk OR the cluster has no default StorageClass (it should — Kind ships it). | `kubectl --context kind-agentkeeper -n agentkeeper get pvc` and confirm STATUS column. Free disk space if the issue is disk pressure. |
| `missing-secret` | A pod's `envFrom`/`secretRef` references a Secret that does not exist. On Kind this typically means the `dev/db-secrets/` overlay was not applied (e.g., you ran `kubectl apply -k deploy/kustomize/<service>/base` directly instead of `make kind-deploy-stack`). | `make kind-deploy-stack` to re-apply the full Kind overlay. |
| `crashloop` | The container started but exited non-zero. | `kubectl --context kind-agentkeeper -n agentkeeper logs <pod> --previous`. Most common cause: the service's config could not connect to Postgres (Postgres still booting; re-run `make kind-wait`). |
| `image-name-mismatch` | A Deployment's `image:` tag does not match what `make kind-build` produced for that service. Indicates a manifest gap (FR-020 regression) or a per-service Dockerfile target rename. | Cross-check the failing Deployment's `image:` value against `Makefile` lines 81-91 (`docker-build-*` targets). |
| `networkpolicy-drop` | The pod is Ready but cannot reach a peer (or the peer cannot reach it). Caused by a peer pod template missing the FR-026 label (`role: broker-client` for broker callers; `agentkeeper.io/role: internal-service` for auditor emitters). | `kubectl --context kind-agentkeeper -n agentkeeper get netpol -o yaml` and cross-check `spec.ingress[].from[].podSelector.matchLabels` against the suspected source pod's `spec.template.metadata.labels`. |
| `unknown` | None of the above heuristics matched. | `kubectl --context kind-agentkeeper -n agentkeeper describe pod <pod>` and inspect the Events list at the bottom. |

---

## 8. Provider switch (`PROVIDER`)

The `PROVIDER` Make variable exists from day one of this feature so
the in-cluster OpenBao bring-up follow-up (AGE-7) is a drop-in delta.
For now:

```bash
make kind-up                # PROVIDER=file (default) — works
PROVIDER=openbao make kind-up
# →  exits 64 with:
#    make kind-up: PROVIDER=openbao is out of scope for this feature.
#                  See AGE-7 / FR-082 for the in-cluster OpenBao bring-up
#                  follow-up issue.
```

This is the documented behaviour (FR-080); there is **no** silent
fallback to `PROVIDER=file`.

---

## 9. Production-vs-DEV separation

Every Kind-only manifest set carries the label
`agentkeeper.io/dev-only: "true"`:

- `deploy/kustomize/postgres/base/` — the in-cluster Postgres
- `deploy/kustomize/dev/db-secrets/` — DB-credential Secrets
- `deploy/kustomize/dev/kind/` — the Kind aggregation overlay
  (via `commonLabels`)

Production deployments MUST NOT consume any of these resources. The
follow-up `agentkeeper` operator (FR-081 / AGE-10) will add a
deploy-time admission gate; in this feature the label is the static
signal contributors and CISO can grep for.

---

## 10. Make-target reference

The full twelve-target contract — inputs, outputs, exit codes, and
idempotency properties — is the source of truth in
[`contracts/make-target-contract.md`](./contracts/make-target-contract.md).
This quickstart covers the seven targets a contributor calls daily;
the other five (`kind-build`, `kind-load`, `kind-load-infra`,
`kind-deploy-platform`, `kind-up-kustomize`) are composed by `kind-up`
and rarely called directly outside debugging.

---

## 11. Where to file follow-ups

- **`PROVIDER=openbao` end-to-end**: comment on AGE-7.
- **`agentkeeper` operator** (Helm replacement): comment on AGE-10.
- **Multi-node Kind**: open a new issue tagged `kind-followup`.
- **GitHub Actions Kind smoke**: comment on AGE-10.
- **Anything else**: open a new issue and link this quickstart.
