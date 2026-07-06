#!/usr/bin/env bash
# kind/scripts/mcp-demo/lib.sh — MCP stdio helpers for make mcp-demo.
#
# Drives a persistent secret-broker --mode mcp session via kubectl exec -i
# (JSON-RPC 2.0 line-delimited over stdin/stdout).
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

# ── MCP session state (internal) ──────────────────────────────────────────────

_MCP_RPC_ID=0
_MCP_FD_R=""
_MCP_FD_W=""
_MCP_COPROC_PID=""

# Parsed fields from the last mcp_secret_get call (safe to inspect; value is
# base64 — never echo MCP_LAST_VALUE_B64 to stdout/stderr in the orchestrator).
MCP_LAST_IS_ERROR=""
MCP_LAST_ERROR=""
MCP_LAST_VALUE_B64=""
MCP_LAST_CORRELATION_ID=""

# mcp_open <caller_identity> <credential_secret>
#
# Exec a persistent secret-broker --mode mcp process into deploy/secret-broker,
# pre-bound to the agent's API key and credential secret. Completes the
# initialize → notifications/initialized handshake.
mcp_open() {
    local caller_identity="$1"
    local credential_secret="$2"

    if [[ -n "${_MCP_FD_W}" ]]; then
        echo "mcp-demo: mcp_open called while a session is already open" >&2
        return 1
    fi

    local context="kind-${KIND_CLUSTER_NAME}"

    coproc MCP_COPROC (
        kubectl --context "${context}" -n "${KB_NAMESPACE}" exec -i \
            deploy/secret-broker -- \
            env \
                AGENTKEEPER_CALLER_IDENTITY="${caller_identity}" \
                AGENTKEEPER_IDENTITY_CREDENTIAL_SECRET="${credential_secret}" \
                secret-broker --mode mcp --config /etc/agentkeeper/config.yaml
    )
    _MCP_COPROC_PID="${MCP_COPROC_PID}"
    _MCP_FD_R="${MCP_COPROC[0]}"
    _MCP_FD_W="${MCP_COPROC[1]}"

    _MCP_RPC_ID=1
    local init_req
    init_req=$(jq -nc \
        --argjson id "${_MCP_RPC_ID}" \
        '{jsonrpc:"2.0",id:$id,method:"initialize",params:{protocolVersion:"2024-11-05",capabilities:{},clientInfo:{name:"mcp-demo",version:"1.0"}}}')

    local init_resp
    if ! init_resp=$(_mcp_send_and_wait "${init_req}" "${_MCP_RPC_ID}" 30); then
        mcp_close || true
        echo "mcp-demo: mcp_open initialize handshake timed out" >&2
        return 1
    fi

    local init_err
    init_err=$(echo "${init_resp}" | jq -r '.error.message // empty' 2>/dev/null || true)
    if [[ -n "${init_err}" ]]; then
        mcp_close || true
        echo "mcp-demo: mcp_open initialize failed: ${init_err}" >&2
        return 1
    fi

    local initialized_notif='{"jsonrpc":"2.0","method":"notifications/initialized"}'
    echo "${initialized_notif}" >&"${_MCP_FD_W}"

    return 0
}

# mcp_secret_get <secret_path>
#
# Issue tools/call agentkeeper_secret_get {path: <secret_path>} on the open
# session and parse result.content[0].text into MCP_LAST_* globals.
mcp_secret_get() {
    local secret_path="$1"

    if [[ -z "${_MCP_FD_W}" ]]; then
        echo "mcp-demo: mcp_secret_get called without an open session" >&2
        return 1
    fi

    _MCP_RPC_ID=$(( _MCP_RPC_ID + 1 ))
    local req_id="${_MCP_RPC_ID}"

    local req
    req=$(jq -nc \
        --argjson id "${req_id}" \
        --arg path "${secret_path}" \
        '{jsonrpc:"2.0",id:$id,method:"tools/call",params:{name:"agentkeeper_secret_get",arguments:{path:$path}}}')

    local resp
    if ! resp=$(_mcp_send_and_wait "${req}" "${req_id}" 30); then
        echo "mcp-demo: mcp_secret_get timed out waiting for response (path=${secret_path})" >&2
        return 1
    fi

    local rpc_err
    rpc_err=$(echo "${resp}" | jq -r '.error.message // empty' 2>/dev/null || true)
    if [[ -n "${rpc_err}" ]]; then
        echo "mcp-demo: mcp_secret_get JSON-RPC error: ${rpc_err}" >&2
        return 1
    fi

    MCP_LAST_IS_ERROR=$(echo "${resp}" | jq -r '.result.isError // false' 2>/dev/null || echo "false")
    local text
    text=$(echo "${resp}" | jq -r '.result.content[0].text // empty' 2>/dev/null || true)

    if [[ "${MCP_LAST_IS_ERROR}" == "true" ]]; then
        MCP_LAST_ERROR=$(echo "${text}" | jq -r '.error // empty' 2>/dev/null || true)
        MCP_LAST_VALUE_B64=""
        MCP_LAST_CORRELATION_ID=$(echo "${text}" | jq -r '.correlationId // empty' 2>/dev/null || true)
    else
        MCP_LAST_ERROR=""
        MCP_LAST_VALUE_B64=$(echo "${text}" | jq -r '.value // empty' 2>/dev/null || true)
        MCP_LAST_CORRELATION_ID=$(echo "${text}" | jq -r '.correlationId // empty' 2>/dev/null || true)
    fi

    return 0
}

# mcp_close
#
# Gracefully close the MCP session stdin (EOF) so RunStdio returns and the
# audit emitter drains before process exit.
mcp_close() {
    if [[ -z "${_MCP_FD_W}" ]]; then
        return 0
    fi

    exec {_MCP_FD_W}>&- 2>/dev/null || true
    _MCP_FD_W=""

    if [[ -n "${_MCP_COPROC_PID}" ]] && kill -0 "${_MCP_COPROC_PID}" 2>/dev/null; then
        wait "${_MCP_COPROC_PID}" 2>/dev/null || true
    fi
    _MCP_COPROC_PID=""

    if [[ -n "${_MCP_FD_R}" ]]; then
        exec {_MCP_FD_R}<&- 2>/dev/null || true
        _MCP_FD_R=""
    fi

    return 0
}

# _mcp_send_and_wait <json_line> <expected_id> <timeout_s>
# Emits the matching JSON-RPC response line on stdout.
_mcp_send_and_wait() {
    local json_line="$1"
    local expected_id="$2"
    local timeout_s="$3"

    echo "${json_line}" >&"${_MCP_FD_W}"

    local deadline=$(( $(date +%s) + timeout_s ))
    local line
    while [[ $(date +%s) -lt ${deadline} ]]; do
        if IFS= read -r -t 1 line <&"${_MCP_FD_R}"; then
            [[ -z "${line}" ]] && continue
            # Skip non-JSON lines (defensive).
            if [[ "${line}" != \{* ]]; then
                continue
            fi
            local got_id
            got_id=$(echo "${line}" | jq -r '.id // empty' 2>/dev/null || true)
            if [[ "${got_id}" == "${expected_id}" ]]; then
                echo "${line}"
                return 0
            fi
        fi
        # Coproc exited early.
        if [[ -n "${_MCP_COPROC_PID}" ]] && ! kill -0 "${_MCP_COPROC_PID}" 2>/dev/null; then
            return 1
        fi
    done
    return 1
}
