#!/usr/bin/env bash
# kind/scripts/example.sh — US-1 one-command end-to-end demo orchestrator.
#
# Drives the full agentkeeper flow:
#   register-client → create-role → assign-role → grant-path-rule →
#   mint-credentials → open-session → read-secret → ping-audit
#
# Cross-reference: docs/kind.md §4 is the explanatory human-readable form
# of this script. Both documents are authoritative for their format; any
# change to step names or sequence MUST be reflected in both (FR-007, FR-008).
#
# Usage:
#   bash kind/scripts/example.sh
#   make kind-example                  # preferred — exports KIND_PORT_* vars
#
# Environment variables (all have defaults — no args required):
#   KIND_PORT_BROKER    localhost port for secret-broker  (default: 8080)
#   KIND_PORT_ADMIN     localhost port for client-admin   (default: 8081)
#   KIND_PORT_SESSION   localhost port for session-manager(default: 8082)
#   KIND_PORT_AUDITOR   localhost port for client-auditor (default: 8088)
#   EXAMPLE_SECRET_PATH logical path of the seeded secret (default: demo/example)
#   EXAMPLE_CLIENT_DISPLAY_NAME display name for the demo client
#   EXAMPLE_ROLE_NAME   role name for the demo role        (default: demo-reader-<epoch>)
#   EXAMPLE_TIMEOUT_S   total wall-clock budget in seconds (default: 30, SC-001)
#
# Exit codes:
#   0    full flow succeeded
#   1    a step failed (network error, non-2xx, unexpected JSON shape)
#   2    preflight failed (port-forward unreachable, jq/curl missing)
#   124  timeout — wall-clock exceeded EXAMPLE_TIMEOUT_S
#
# Security: SESSION_TOKEN is held in a shell variable only and is NEVER
# written to stdout, stderr, or any log file (DEV-only flow, ephemeral token).
set -euo pipefail

# shellcheck source=lib.sh
source "$(dirname "${BASH_SOURCE[0]}")/lib.sh"

# ── Defaults ──────────────────────────────────────────────────────────────────
: "${KIND_PORT_BROKER:=8080}"
: "${KIND_PORT_ADMIN:=8081}"
: "${KIND_PORT_SESSION:=8082}"
: "${KIND_PORT_AUDITOR:=8088}"
: "${EXAMPLE_SECRET_PATH:=demo/example}"
: "${EXAMPLE_TIMEOUT_S:=30}"

TS=$(date +%s)
: "${EXAMPLE_CLIENT_DISPLAY_NAME:=kind-demo-${TS}}"
: "${EXAMPLE_ROLE_NAME:=demo-reader-${TS}}"

PROG="kind-example"

# ── Helpers ───────────────────────────────────────────────────────────────────

# step_start <name> [extra…]   — emits the ▶ progress line.
step_start() {
    local name="$1"
    shift
    if [[ $# -gt 0 ]]; then
        echo "${PROG}: ▶ ${name} ($*)"
    else
        echo "${PROG}: ▶ ${name}"
    fi
}

# step_ok <name> [extra…]      — emits the ✓ progress line.
step_ok() {
    local name="$1"
    shift
    if [[ $# -gt 0 ]]; then
        echo "${PROG}: ✓ ${name} ($*)"
    else
        echo "${PROG}: ✓ ${name}"
    fi
}

# step_fail <name> <reason> <response_body> <next_hint>
step_fail() {
    local name="$1"
    local reason="$2"
    local body="${3:-}"
    local next="${4:-}"
    echo "${PROG}: ✗ ${name}: ${reason}" >&2
    if [[ -n "${body}" ]]; then
        # Truncate to 1 KiB.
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
# Runs curl and returns the response body on stdout.
# Exits via step_fail (exit 1) if the HTTP status does not match expected.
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
        # Special diagnostic for the seed-missing case (US-1 acceptance #3).
        if [[ "${step}" == "read-secret" && "${http_status}" == "404" ]]; then
            local err_code
            err_code=$(echo "${body}" | jq -r '.error // "unknown"' 2>/dev/null || echo "unknown")
            step_fail "${step}" \
                "broker returned 404 ${err_code}" \
                "${body}" \
                "make kind-status   # check seed Job status
                       kubectl --context kind-agentkeeper -n agentkeeper logs job/secret-seeder"
        fi
        step_fail "${step}" \
            "expected HTTP ${expected_status}, got ${http_status}" \
            "${body}" \
            ""
    fi

    echo "${body}"
}

# ── Preflight ─────────────────────────────────────────────────────────────────

do_preflight() {
    step_start "preflight"

    # Verify jq and curl are present before any network calls.
    if ! command -v jq >/dev/null 2>&1; then
        echo "${PROG}: ✗ preflight failed — jq not found" >&2
        echo "              install: brew install jq  (macOS) | apt-get install jq  (Debian/Ubuntu)" >&2
        exit 2
    fi
    if ! command -v curl >/dev/null 2>&1; then
        echo "${PROG}: ✗ preflight failed — curl not found" >&2
        exit 2
    fi

    # Probe /healthz on all four port-forward targets.
    local ports=("${KIND_PORT_BROKER}" "${KIND_PORT_ADMIN}" "${KIND_PORT_SESSION}" "${KIND_PORT_AUDITOR}")
    local ok_count=0
    for port in "${ports[@]}"; do
        if curl --silent --fail --max-time 2 \
               "http://localhost:${port}/healthz" >/dev/null 2>&1; then
            ok_count=$((ok_count + 1))
        else
            echo "${PROG}: ✗ preflight failed — :${port}/healthz unreachable" >&2
            echo "              next:   make kind-port-forward  (or  make kind-port-forward-bg)" >&2
            exit 2
        fi
    done

    step_ok "preflight" "4/4 healthz OK"
}

# ── Step 1: register-client ───────────────────────────────────────────────────

do_register_client() {
    step_start "register-client" "displayName=\"${EXAMPLE_CLIENT_DISPLAY_NAME}\""

    local resp
    resp=$(curl_json "register-client" "201" \
        -X POST \
        -H "Content-Type: application/json" \
        -d "{\"displayName\":\"${EXAMPLE_CLIENT_DISPLAY_NAME}\"}" \
        "http://localhost:${KIND_PORT_ADMIN}/v1/clients")

    CLIENT_ID=$(echo "${resp}" | jq -r '.id // empty')
    if [[ -z "${CLIENT_ID}" ]]; then
        step_fail "register-client" "response missing 'id' field" "${resp}" ""
    fi

    step_ok "register-client" "id=${CLIENT_ID}"
}

# ── Step 2: create-role ───────────────────────────────────────────────────────

do_create_role() {
    local role_name="${EXAMPLE_ROLE_NAME}"
    step_start "create-role" "name=\"${role_name}\""

    local resp
    resp=$(curl_json "create-role" "201" \
        -X POST \
        -H "Content-Type: application/json" \
        -d "{\"name\":\"${role_name}\"}" \
        "http://localhost:${KIND_PORT_ADMIN}/v1/roles")

    ROLE_ID=$(echo "${resp}" | jq -r '.id // empty')
    if [[ -z "${ROLE_ID}" ]]; then
        step_fail "create-role" "response missing 'id' field" "${resp}" ""
    fi

    step_ok "create-role" "id=${ROLE_ID}"
}

# ── Step 3: assign-role ───────────────────────────────────────────────────────

do_assign_role() {
    step_start "assign-role"

    local resp
    resp=$(curl_json "assign-role" "200" \
        -X POST \
        -H "Content-Type: application/json" \
        -d "{\"roleId\":\"${ROLE_ID}\",\"assignedBy\":\"kind-example\"}" \
        "http://localhost:${KIND_PORT_ADMIN}/v1/clients/${CLIENT_ID}/roles")

    step_ok "assign-role"
}

# ── Step 4: grant-path-rule ───────────────────────────────────────────────────

do_grant_path_rule() {
    step_start "grant-path-rule" "pathPattern=\"demo/*\""

    local resp
    resp=$(curl_json "grant-path-rule" "201" \
        -X POST \
        -H "Content-Type: application/json" \
        -d "{\"pattern\":\"demo/*\",\"createdBy\":\"kind-example\"}" \
        "http://localhost:${KIND_PORT_ADMIN}/v1/clients/${CLIENT_ID}/path-rules")

    local rule_id
    rule_id=$(echo "${resp}" | jq -r '.id // empty')
    if [[ -z "${rule_id}" ]]; then
        step_fail "grant-path-rule" "response missing 'id' field" "${resp}" ""
    fi

    step_ok "grant-path-rule" "id=${rule_id}"
}

# ── Step 5: mint-credentials ─────────────────────────────────────────────────

do_mint_credentials() {
    step_start "mint-credentials"

    local resp
    resp=$(curl_json "mint-credentials" "201" \
        -X POST \
        -H "Content-Type: application/json" \
        -d "{\"clientId\":\"${CLIENT_ID}\"}" \
        "http://localhost:${KIND_PORT_SESSION}/v1/credentials")

    CREDENTIAL_SECRET=$(echo "${resp}" | jq -r '.secret // empty')
    if [[ -z "${CREDENTIAL_SECRET}" ]]; then
        step_fail "mint-credentials" "response missing 'secret' field" "${resp}" ""
    fi

    step_ok "mint-credentials"
}

# ── Step 6: open-session ──────────────────────────────────────────────────────

do_open_session() {
    step_start "open-session"

    local resp
    resp=$(curl_json "open-session" "201" \
        -X POST \
        -H "Content-Type: application/json" \
        -d "{\"clientId\":\"${CLIENT_ID}\",\"secret\":\"${CREDENTIAL_SECRET}\"}" \
        "http://localhost:${KIND_PORT_SESSION}/v1/sessions")

    SESSION_TOKEN=$(echo "${resp}" | jq -r '.token // empty')
    local expires_at
    expires_at=$(echo "${resp}" | jq -r '.expiresAt // empty')
    if [[ -z "${SESSION_TOKEN}" ]]; then
        step_fail "open-session" "response missing 'token' field" "${resp}" ""
    fi

    step_ok "open-session" "expiresAt=${expires_at}"
}

# ── Step 7: read-secret ───────────────────────────────────────────────────────

do_read_secret() {
    step_start "read-secret" "path=\"${EXAMPLE_SECRET_PATH}\""

    local resp
    resp=$(curl_json "read-secret" "200" \
        -X POST \
        -H "Content-Type: application/json" \
        -H "Authorization: Bearer ${SESSION_TOKEN}" \
        -d "{\"path\":\"${EXAMPLE_SECRET_PATH}\"}" \
        "http://localhost:${KIND_PORT_BROKER}/v1/secrets/access")

    local b64_value
    b64_value=$(echo "${resp}" | jq -r '.value // empty')
    if [[ -z "${b64_value}" ]]; then
        step_fail "read-secret" "response missing 'value' field" "${resp}" ""
    fi

    # Decode and confirm non-empty plaintext.
    local decoded
    decoded=$(echo "${b64_value}" | base64 --decode 2>/dev/null || true)
    if [[ -z "${decoded}" ]]; then
        step_fail "read-secret" "base64 decode of value produced empty string" "${resp}" ""
    fi

    local byte_len
    byte_len=$(echo -n "${decoded}" | wc -c | tr -d ' ')
    step_ok "read-secret" "size=${byte_len}"
}

# ── Step 8: ping-audit ────────────────────────────────────────────────────────

do_ping_audit() {
    step_start "ping-audit"

    local resp
    resp=$(curl_json "ping-audit" "202" \
        -X POST \
        -H "Content-Type: application/json" \
        -d "{\"schemaVersion\":\"1.0\",\"action\":\"secret.read\",\"actor\":{\"id\":\"${CLIENT_ID}\",\"type\":\"agent\",\"name\":\"kind-demo\"},\"target\":{\"id\":\"${EXAMPLE_SECRET_PATH}\",\"type\":\"secret\",\"name\":\"${EXAMPLE_SECRET_PATH}\"},\"result\":{\"status\":\"success\"},\"source\":{\"service\":\"kind-example\"},\"correlationId\":\"kind-example-demo\"}" \
        "http://localhost:${KIND_PORT_AUDITOR}/v1/events")

    local event_id
    event_id=$(echo "${resp}" | jq -r '.id // empty')
    if [[ -z "${event_id}" ]]; then
        step_fail "ping-audit" "response missing 'id' field" "${resp}" ""
    fi

    step_ok "ping-audit" "id=${event_id}"
}

# ── Main ──────────────────────────────────────────────────────────────────────

main() {
    local start_ms
    # date +%s%3N is Linux-only; fall back to seconds on macOS.
    start_ms=$(date +%s%3N 2>/dev/null | grep -E '^[0-9]+$' || echo "$(date +%s)000")

    # Wrap entire flow in a timeout per SC-001 / EXAMPLE_TIMEOUT_S.
    # `timeout` exits 124 on timeout, matching our documented exit code.
    if [[ "${EXAMPLE_TIMEOUT_S}" -gt 0 ]] && command -v timeout >/dev/null 2>&1; then
        # Re-exec under timeout when called without it already wrapping us.
        # Detect via an env sentinel to avoid infinite re-exec.
        if [[ -z "${_EXAMPLE_UNDER_TIMEOUT:-}" ]]; then
            export _EXAMPLE_UNDER_TIMEOUT=1
            exec timeout "${EXAMPLE_TIMEOUT_S}" bash "${BASH_SOURCE[0]}" "$@"
        fi
    fi

    do_preflight

    # Declare shared state variables used across steps.
    CLIENT_ID=""
    ROLE_ID=""
    CREDENTIAL_SECRET=""
    SESSION_TOKEN=""

    do_register_client
    do_create_role
    do_assign_role
    do_grant_path_rule
    do_mint_credentials
    do_open_session
    do_read_secret
    do_ping_audit

    local end_ms
    end_ms=$(date +%s%3N 2>/dev/null | grep -E '^[0-9]+$' || echo "$(date +%s)000")
    local elapsed_ms=$(( end_ms - start_ms ))
    echo "${PROG}: ✓ all steps complete (${elapsed_ms}ms)"
}

main "$@"
