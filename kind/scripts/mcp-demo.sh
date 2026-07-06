#!/usr/bin/env bash
# kind/scripts/mcp-demo.sh — make mcp-demo orchestrator (033-mcp-secrets-demo).
#
# One-command MCP secret access + audit + revocation demo on kind. Brings up the
# file-provider full platform under the demo overlay, seeds demo secrets,
# onboards two agents, runs allowed/denied MCP reads, asserts the audit trail,
# revokes the payments-agent key, and proves the retried read is blocked.
#
# Cross-reference: docs/mcp-demo.md (Phase 5) is the presenter walkthrough.
#
# Usage:
#   bash kind/scripts/mcp-demo.sh
#   make mcp-demo                       # preferred — exports MCP_DEMO_ENV vars
#
# Environment variables (all have defaults — no args required):
#   KIND_CLUSTER_NAME              kind cluster / kubectl context (default: agentkeeper)
#   KB_NAMESPACE                   namespace (default: agentkeeper)
#   KIND_TIMEOUT                   per-workload rollout budget (default: 5m)
#   E2E_PORT_DASHBOARD             dashboard BFF entrypoint port (default: 8090)
#   KIND_PORT_SESSION              session-manager port (default: 8082)
#   KIND_PORT_AUDITOR              client-auditor port (default: 8088)
#   MCP_DEMO_REVALIDATION_INTERVAL demo overlay broker interval (default: 5s)
#   MCP_DEMO_REVOKE_WAIT_S         poll budget for post-revoke block (default: 15)
#   MCP_DEMO_TIMEOUT_S             overall wall-clock budget (default: 900)
#   MCP_DEMO_SKIP_BRINGUP          when set, assume stack is already up
#
# Exit codes:
#   0    full scenario succeeded
#   1    a step failed / assertion failure
#   2    preflight failed (missing binary, cluster absent, port-forward unreachable)
#   64   invalid provider/usage (defensive; demo is file-only)
#   124  wall-clock budget exceeded (MCP_DEMO_TIMEOUT_S)
#
# Security: raw API keys, credential secrets, and MCP session tokens are held
# in shell variables only and are NEVER written to stdout, stderr, or any file.
set -euo pipefail

_SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

# shellcheck source=lib.sh
source "${_SCRIPT_DIR}/lib.sh"
# shellcheck source=e2e/lib.sh
source "${_SCRIPT_DIR}/e2e/lib.sh"
# shellcheck source=mcp-demo/lib.sh
source "${_SCRIPT_DIR}/mcp-demo/lib.sh"

# ── Defaults ──────────────────────────────────────────────────────────────────
: "${KIND_CLUSTER_NAME:=agentkeeper}"
: "${KB_NAMESPACE:=agentkeeper}"
: "${KIND_TIMEOUT:=5m}"
: "${E2E_PORT_DASHBOARD:=8090}"
: "${KIND_PORT_SESSION:=8082}"
: "${KIND_PORT_AUDITOR:=8088}"
: "${MCP_DEMO_REVALIDATION_INTERVAL:=5s}"
: "${MCP_DEMO_REVOKE_WAIT_S:=15}"
: "${MCP_DEMO_TIMEOUT_S:=900}"
# MCP_DEMO_SKIP_BRINGUP — intentionally unset by default (see make-target-contract.md)

PROG="mcp-demo"

# ── Helpers (mirror kind/scripts/example.sh / e2e/smoke.sh) ───────────────────

step_start() {
    local name="$1"
    shift
    if [[ $# -gt 0 ]]; then
        echo "${PROG}: ▶ ${name} ($*)"
    else
        echo "${PROG}: ▶ ${name}"
    fi
}

step_ok() {
    local name="$1"
    shift
    if [[ $# -gt 0 ]]; then
        echo "${PROG}: ✓ ${name} ($*)"
    else
        echo "${PROG}: ✓ ${name}"
    fi
}

step_fail() {
    local name="$1"
    local reason="$2"
    local body="${3:-}"
    local next="${4:-}"
    echo "${PROG}: ✗ ${name}: ${reason}" >&2
    if [[ -n "${body}" ]]; then
        local truncated
        truncated=$(echo "${body}" | head -c 1024)
        echo "              response: ${truncated}" >&2
    fi
    if [[ -n "${next}" ]]; then
        echo "              next:    ${next}" >&2
    fi
    exit 1
}

# curl_json <step_name> <expected_http_status> <curl_args…>
curl_json() {
    local step="$1"
    local expected_status="$2"
    shift 2

    local tmpfile
    tmpfile=$(mktemp)
    # shellcheck disable=SC2064
    trap "rm -f '${tmpfile}'" RETURN

    local http_status
    http_status=$(curl \
        --silent \
        --show-error \
        --max-time 10 \
        --write-out "%{http_code}" \
        --output "${tmpfile}" \
        "$@") || {
        step_fail "${step}" "curl network error" "" "make kind-port-forward  (or  make kind-port-forward-bg)"
    }

    local body
    body=$(cat "${tmpfile}")

    if [[ "${http_status}" != "${expected_status}" ]]; then
        step_fail "${step}" \
            "expected HTTP ${expected_status}, got ${http_status}" \
            "${body}" \
            ""
    fi

    echo "${body}"
}

# ── Main ──────────────────────────────────────────────────────────────────────

main() {
    # Scenario steps (preflight → bring-up → verify-seeds → onboard → MCP reads
    # → audit → revoke → blocked) are implemented in Phase 2+.
    :
}

main "$@"
