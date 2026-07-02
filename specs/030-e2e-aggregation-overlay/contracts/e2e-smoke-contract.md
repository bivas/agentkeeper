# Contract: `make e2e-smoke` — live-data end-to-end round trip

The live-cluster analogue of the #38 Testcontainers test (`tests/system/us_bff_users_onboarding_e2e_test.go`). Runs identically against **both** provider variants; only the provider behind the broker differs. Reuses `kind/scripts/example.sh` conventions (`curl_json`, `step_start/ok/fail`, token-never-logged).

## Preflight (exit 2 on failure)

- `jq`, `curl` present.
- Dashboard entrypoint + `client-auditor` reachable via port-forward (`/healthz` 2xx). (Dashboard entrypoint port/name resolved against #37 — research §7.)

## Steps (exit 1 on any failure or correlation mismatch)

| # | Request | Expect |
|---|---------|--------|
| S1 register-client | `POST /api/users` **through the dashboard BFF**, headers `X-Agentkeeper-Operator-Name/-Email` (dev-operator) | `201`; capture `client_id` |
| S2 create-api-key | `POST /api/users/{client_id}/api-keys` via BFF | `201`; secret stored via secret-broker into the active provider |
| S3 resolve-secret | `POST /v1/secrets/access` (broker), `Authorization: Bearer <session-or-token>` | `200`; non-empty, base64-decodable value round-trips from the active provider |
| S4 assert-audit-pair | `GET /v1/events` (client-auditor), filter by correlation | operator-intent event (`source.service = dashboard-api`, e.g. `api_key.create`) **and** downstream service event (e.g. `session-manager apikey.created`) exist and share **one** `correlation_id`, both carrying the operator actor |

## Assertions (VR-8 / FR-014 / FR-015 / SC-003 / SC-004)

- The operator-intent and downstream events share the same non-empty `correlation_id` (the live analogue of `assertPairedAuditStep`).
- Holds on `PROVIDER=file` **and** `PROVIDER=openbao`.

## Security

- Session tokens and credential secrets are held in shell variables only — **never** echoed to stdout/stderr or any file.

## Exit codes

`0` full round trip + correlation match · `1` step/assertion failure · `2` preflight · `124` wall-clock budget exceeded (mirror `EXAMPLE_TIMEOUT_S`).
