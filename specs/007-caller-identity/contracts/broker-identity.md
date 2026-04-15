# Contract: Broker Identity Configuration

**Service**: secret-broker | **Transport**: CLI + YAML config

## CLI Flags

| Flag               | Env Var                         | Default | Description                                      |
|--------------------|---------------------------------|---------|--------------------------------------------------|
| `--caller-identity`| `AGENTKEEPER_CALLER_IDENTITY`   | (none)  | Opaque API key for pre-bound client identity     |
| `--mode`           | `AGENTKEEPER_MODE`              | `http`  | Transport mode: `http` or `mcp`                  |
| `--config`         | —                               | (none)  | Path to YAML config file                         |

**Precedence**: Environment variable takes precedence over CLI flag (FR-002).
When both are set, the environment variable wins.

**CLI flag warning**: When the CLI flag is used (not the env var), the broker
logs a warning at startup suggesting the environment variable alternative to
mitigate process argument visibility on systems where `/proc` exposes CLI
arguments.

## YAML Configuration Extensions

```yaml
identity:
  revalidation_interval: 60s     # How often to re-validate the API key
  session_ttl: 5m                # Ephemeral session TTL
  session_rotation_threshold: 0.8 # Rotate at 80% of TTL

api_keys:
  max_per_client: 5              # Maximum active keys per client
```

### identity section

| Key                        | Type     | Default | Description                                        |
|----------------------------|----------|---------|---------------------------------------------------|
| revalidation_interval      | duration | `60s`   | API key re-validation interval (FR-006)            |
| session_ttl                | duration | `5m`    | Ephemeral session TTL (FR-012)                     |
| session_rotation_threshold | float    | `0.8`   | Rotate session at this fraction of TTL             |

### api_keys section (session-manager config)

| Key            | Type | Default | Description                           |
|----------------|------|---------|---------------------------------------|
| max_per_client | int  | `5`     | Maximum active API keys per client    |

## Startup Sequence (MCP Mode with --caller-identity)

```
1. Load config
2. Build logger
3. Setup OTel
4. Create auditor and provider
5. IF mode == "mcp":
   a. Read --caller-identity (env var takes precedence over flag)
   b. IF empty → exit(1) "Error: --caller-identity is required in MCP mode"
   c. IF using CLI flag → log warning about /proc visibility
   d. Resolve key via POST /v1/api-keys/resolve
   e. IF resolve fails → exit(1) with generic error (FR-018)
   f. Emit mcp.identity.resolved audit event
   g. Create ephemeral session via POST /v1/sessions
   h. Start session rotation goroutine
   i. Start key re-validation goroutine
   j. Create broker service with identity source
   k. Start MCP stdio server
6. IF mode == "http":
   a. --caller-identity is ignored (HTTP mode uses per-request tokens)
   b. Create broker service (existing flow)
   c. Start HTTP server
```

## Degraded State

The broker enters degraded state when:
- Key re-validation fails (key revoked, expired, or session-manager down)
- Current ephemeral session expires without successful rotation

In degraded state:
- All new MCP tool calls return `identity_invalid` error
- The broker continues running (does not exit) to allow recovery
- Re-validation continues attempting to resolve the key
- If re-validation succeeds, the broker recovers from degraded state
