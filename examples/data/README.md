# `examples/data/` — DEV-only seed data

This directory holds data files consumed by the Kind-cluster seed Job
(`deploy/kustomize/dev/kind/seed-job.yaml`).  It is intentionally
separated from Go source code so contributors unfamiliar with the
Kustomize or Go layout can find, read, and edit seeds without digging
through build artifacts.

## `seeds.yaml`

The primary file in this directory is `seeds.yaml`.  It is the source
of truth for the `secret-seeder-seeds` ConfigMap that the
`Job/secret-seeder` mounts at `/etc/agentkeeper/seeds/seeds.yaml`.

### YAML schema

Full schema specification: [`specs/012-kind-poc-demo/contracts/seeds-yaml-schema.md`](../../specs/012-kind-poc-demo/contracts/seeds-yaml-schema.md)

Quick reference:

```yaml
seeds:
  - path: <logical-path>
    value: <utf8-string>        # mutually exclusive with value_base64

  - path: <logical-path>
    value_base64: <base64>      # standard base64 (RFC 4648)
```

### Invariant

Every entry MUST carry the label `agentkeeper.io/dev-only: "true"` at
the Job level.  **Never place production secrets, API keys, or real
credentials in this file.**  The file is committed to the repository
and is visible to anyone with repository access.

### How to add a seed

1. Edit `seeds.yaml` and append an entry following the schema above.
2. Run `make kind-deploy-stack` to re-apply the overlay and re-run the
   seed Job (the seeder overwrites existing entries on each run — see
   `specs/012-kind-poc-demo/research.md` R7 for idempotency details).
3. Verify with:
   ```sh
   kubectl exec deploy/secret-broker -n agentkeeper -- \
     xxd /var/lib/agentkeeper/secrets/<your-path> | head -1
   ```
   The first byte should be `0x02` (AES-GCM envelope version byte —
   confirming the value was encrypted at rest).

## Security note

This directory MUST contain demo content only.  The `agentkeeper.io/dev-only`
label on the seed Job is the static contract that production overlays
**MUST NOT** consume.
