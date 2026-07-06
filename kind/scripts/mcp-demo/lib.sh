#!/usr/bin/env bash
# kind/scripts/mcp-demo/lib.sh — MCP stdio helpers for make mcp-demo.
#
# Drives a persistent secret-broker --mode mcp session via kubectl exec -i
# (JSON-RPC 2.0 line-delimited over stdin/stdout). Implementation lands in
# Phase 2 (T008); this file scaffolds the public function surface.
#
# Contract: specs/033-mcp-secrets-demo/contracts/mcp-stdio-contract.md
#
# Security: caller identity (raw API key) and credential secret are held in
# shell variables only and MUST NEVER be written to stdout, stderr, or files.

# Idempotent guard so multiple `source kind/scripts/mcp-demo/lib.sh` calls
# (e.g., from nested sub-scripts) are no-ops.
if [[ -n "${__AGENTKEEPER_MCP_DEMO_LIB_SH:-}" ]]; then
    return 0
fi
__AGENTKEEPER_MCP_DEMO_LIB_SH=1

# mcp_open <caller_identity> <credential_secret>
#
# Exec a persistent secret-broker --mode mcp process into deploy/secret-broker,
# pre-bound to the agent's API key and credential secret. Completes the
# initialize → notifications/initialized handshake. Stub — implemented in T008.
mcp_open() {
    :
}

# mcp_secret_get <secret_path>
#
# Issue tools/call agentkeeper_secret_get {path: <secret_path>} on the open
# session and parse result.content[0].text. Stub — implemented in T008.
mcp_secret_get() {
    :
}

# mcp_close
#
# Gracefully close the MCP session stdin (EOF) so RunStdio returns and the
# audit emitter drains before process exit. Stub — implemented in T008.
mcp_close() {
    :
}
