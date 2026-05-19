# Quickstart: Kind POC Demo

**Audience**: Reviewer / first-time POC viewer
**Wall-clock budget**: ≤ 15 minutes from clean clone (SC-007)
**Scope**: `PROVIDER=file` only

## Prerequisites

| Tool | Min version | Install (macOS) |
|---|---|---|
| Docker Desktop | ≥ 20.10, **≥ 4 GiB allocated memory** | <https://docs.docker.com/get-docker/> |
| `kind` | ≥ v0.20 | `brew install kind` |
| `kubectl` | ≥ v1.29 | `brew install kubectl` |
| `bash` | ≥ 4 | `brew install bash` |
| `make` | any GNU | preinstalled |
| `go` | ≥ 1.26 | `brew install go` (one-time, for `make tools`) |
| `jq` | any | `brew install jq` |

**macOS note**: Docker Desktop ships with 2 GiB memory by default — bump to ≥4 GiB in Settings → Resources → Memory before proceeding, otherwise `kind-wait` will report `crashloop` (see `docs/kind.md` §6).

## Step 1 — Bootstrap (one-time)

```bash
make tools     # installs pinned dev tools into .cache/tools/bin/
```

~2 min on first run, ~1 s thereafter.

## Step 2 — Bring up the full stack

```bash
make kind-up
```

This builds five Docker images (four services + new seed image), creates the Kind cluster, loads images, applies the dev/kind overlay, and waits for ordered readiness — including the seed Job completing with `Complete=True`. Expect ~5–8 min on a clean machine.

Verify:

```bash
make kind-status
```

Expected: all five Deployments + Postgres StatefulSet healthy, all PVCs Bound, and the `secret-seeder` Job listed as `Complete`.

## Step 3 — Start background port-forwards

In a second terminal (or background — your choice):

```bash
make kind-port-forward-bg
```

Returns control in ~3–5 seconds with a one-line summary. The four host ports (8080, 8081, 8082, 8088) are now forwarded to the cluster Services. PIDs and logs are tracked under `.cache/kind/port-forward/`.

If you prefer the interactive foreground supervisor (Ctrl-C to teardown), use `make kind-port-forward` instead — its behaviour is unchanged from the prior release.

## Step 4 — Run the end-to-end demo

```bash
make kind-example
```

In ~10–30 seconds you should see a sequence of `▶`/`✓` step lines ending with:

```text
kind-example: ✓ all steps complete (24317ms)
```

This proves:
- A client can be registered, granted a role with a path rule, and given credentials (client-admin path).
- A session token can be obtained (session-manager path).
- The session token can authorise a read of the pre-seeded `demo/example` secret through the broker (secret-broker + file-provider path).
- The central auditor saw events for the session (client-auditor path + audit emission from the three calling services).

## Step 5 — Inspect the seeded value (optional)

Prove the encryption-at-rest invariant:

```bash
kubectl --context kind-agentkeeper -n agentkeeper exec \
  deploy/secret-broker -- sh -c \
  'xxd /var/lib/agentkeeper/secrets/demo/example | head -1'
```

The first byte MUST be the encrypted-format version byte (`0x02` per `pkg/secret/codec.go`). The plaintext string `hello from the agentkeeper POC demo` MUST NOT appear in the file.

## Step 6 — Teardown

```bash
make kind-port-forward-stop    # reaps the background forwards
make kind-down                 # deletes the Kind cluster
```

Both are idempotent — safe to re-run.

## Troubleshooting

| Symptom | Likely cause | Recovery |
|---|---|---|
| `kind-up` fails with `crashloop` on `postgres-0` or a service pod | Docker Desktop memory < 4 GiB | Increase to ≥ 4 GiB, `make kind-down`, retry |
| `kind-up` fails with `seed-job-failed` | Encryption key Secret missing or invalid; or `examples/data/seeds.yaml` parse error | `kubectl logs job/secret-seeder` |
| `kind-example` fails at preflight | Port-forwards not running | `make kind-port-forward-bg` (or foreground variant) |
| `kind-example` fails at `read-secret` with `secret_not_found` | Seed Job did not run, or different seed file | `make kind-status`; re-run `make kind-deploy-stack` |
| `kind-example` fails at `read-secret` with `authorization_denied` | Path-rule grant did not match `/demo/*` | Inspect the script output for the `grant-path-rule` step; report a regression |
| Background port-forward refuses to start with "already running" | A previous `kind-port-forward-bg` did not stop cleanly | `make kind-port-forward-stop`; retry |
| `make kind-up` fails with `jq not found` at preflight | `jq` not installed | `brew install jq` (or per-OS equivalent) |

For all other failures see `docs/kind.md` §6 (full diagnostic matrix, including the new `seed-job-failed` class).

## Extending the demo

Add more seeded secrets by editing `examples/data/seeds.yaml`, then:

```bash
make kind-deploy-stack    # re-applies the overlay, re-runs the seed Job
```

The seeder runs in overwrite-by-default mode (see `specs/012-kind-poc-demo/research.md` R7) so existing entries are preserved/refreshed and new entries become readable through the broker.
