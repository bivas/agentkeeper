# Contract: `examples/data/seeds.yaml` Schema

**Feature**: 012-kind-poc-demo
**Consumer**: `cmd/secret-seeder`
**Stability**: DEV-only. Contributors may freely add/edit/remove entries.

## File location

```text
examples/data/seeds.yaml
```

Mounted into the seed Job container at `/etc/agentkeeper/seeds/seeds.yaml` via the kustomize-generated ConfigMap `secret-seeder-seeds`.

## Schema

```yaml
seeds:
  - path: <logical-path>
    value: <utf8-string>       # XOR with value_base64

  - path: <logical-path>
    value_base64: <base64-string>  # XOR with value
```

### Required fields

| Field | Type | Required | Notes |
|---|---|---|---|
| `seeds` | sequence | yes | Must be present, must be non-empty. |
| `seeds[].path` | string | yes | Logical secret path. Must satisfy `pkg/secret.ValidName` (no leading `/`, no `..`, no NUL bytes, ≤ 256 chars). |
| `seeds[].value` | string | conditional | UTF-8 string. Mutually exclusive with `value_base64`. |
| `seeds[].value_base64` | string | conditional | Standard base64 encoding (RFC 4648). Mutually exclusive with `value`. |

### Constraints

- `seeds` MUST be non-empty.
- `seeds[].path` values MUST be unique across the list.
- Exactly one of `value` / `value_base64` MUST be set per entry.
- Decoded entry value MUST be ≤ 64 KiB.
- File MUST be valid YAML 1.2 (per the seeder's `yaml.v3` parser).

## Reference example (the default committed file)

```yaml
# examples/data/seeds.yaml — DEV-only default seed list for the Kind POC.
#
# Edit, add, or remove entries here. After editing, re-run:
#     make kind-deploy-stack
# to re-apply the overlay and re-run the seed Job (overwrites existing
# entries — see specs/012-kind-poc-demo/research.md R7).
#
# Schema: specs/012-kind-poc-demo/contracts/seeds-yaml-schema.md
seeds:
  - path: demo/example
    value: "hello from the agentkeeper POC demo"

  - path: demo/json-example
    value_base64: "eyJ0eXBlIjoiZGVtbyIsInZlcnNpb24iOjF9"
    # decodes to: {"type":"demo","version":1}
```

## Validation reference

The seeder enforces this schema and exits 65 with an actionable diagnostic on any violation. The error codes (`EMPTY_SEED_LIST`, `DUPLICATE_PATH`, `INVALID_PATH`, `MISSING_VALUE`, `BOTH_VALUES`, `INVALID_BASE64`, `VALUE_TOO_LARGE`) are documented in `data-model.md` §2 and reproduced in the seeder's `seeds.go` validator.

## Extensibility

The schema is intentionally minimal. Adding optional metadata fields (`description`, `owner`, `ttl`) is a future change that MUST be additive — unknown fields MUST be ignored by older seeders (`yaml.v3` `KnownFields(false)` mode is the default). New required fields MUST bump a future version number and update this contract.

## Security note

This file is committed to the repository. It MUST contain demo content only — never production secrets, API keys, or credentials. The `agentkeeper.io/dev-only: "true"` label on the seed Job is the static contract that production overlays MUST NOT consume.
