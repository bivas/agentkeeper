#!/usr/bin/env bash
# kind/scripts/e2e/smoke.sh — make e2e-smoke live-data round trip
# (030-e2e-aggregation-overlay, US2 / T018).
#
# Implements specs/030-e2e-aggregation-overlay/contracts/e2e-smoke-contract.md
# steps S1–S6 against the running file-default (or OpenBao) stack. The script
# is provider-agnostic: only the active provider behind the secret-broker
# differs; the same script runs unchanged against both variants (research §6).
#
# Flow:
#   S1 register-client  — POST /api/users through the dashboard entrypoint
#                          (dashboard-web nginx → BFF) with
#                          X-Agentkeeper-Operator-Name/-Email (dev-operator).
#   S2 create-api-key   — POST /api/users/{id}/api-keys via the BFF with a
#                          caller-supplied X-Correlation-Id; the BFF
#                          propagates it to session-manager, producing a
#                          paired operator-intent (dashboard-api api_key.create)
#                          + downstream (session-manager apikey.created) audit.
#   S3 resolve-secret   — grant demo/*, mint a credential, open a session,
#                          then POST /v1/secrets/access on the secret-broker
#                          for the seeded demo/example path; 200 with a
#                          non-empty base64-decodable value round-tripped from
#                          the active provider.
#   S4 assert-audit-pair — GET /v1/events on client-auditor filtered by the
#                          correlation_id; assert both the dashboard-api
#                          api_key.create and session-manager apikey.created
#                          events exist and share the correlation_id (the
#                          live analogue of assertPairedAuditStep, #38).
#   S5 assert-session-rotated-at — POST /v1/sessions with rotatesFromSessionId
#                          (live rotation successor on the stack opened in S3),
#                          then poll GET /v1/sessions until the successor shows a
#                          non-null rotatedAt (032-session-rotated-at / #43).
#   S6 assert-revoke-correlation — POST /api/users/{id}/sessions/revoke-all via
#                          the BFF with a caller-supplied X-Correlation-Id, then
#                          GET /v1/events and assert the dashboard-api
#                          session.revoke_all operator-intent event and at least
#                          one session-manager session.revoke downstream event
#                          share that correlation_id (031-revoke-correlation-id
#                          / #42).
#
# Reuses kind/scripts/example.sh's curl_json / step-emitter conventions and
# the SESSION_TOKEN/secret-never-logged security rule.
#
# Usage:
#   bash kind/scripts/e2e/smoke.sh
#   make e2e-smoke                       # preferred — exports E2E_ENV vars
#
# Environment variables (all have defaults — no args required):
#   KIND_CLUSTER_NAME       kind cluster / kubectl context (default: agentkeeper)
#   KB_NAMESPACE            namespace (default: agentkeeper)
#   E2E_PORT_DASHBOARD      host port for the dashboard entrypoint (default: 8090)
#   KIND_PORT_BROKER        host port for secret-broker   (default: 8080)
#   KIND_PORT_SESSION       host port for session-manager (default: 8082)
#   KIND_PORT_AUDITOR       host port for client-auditor  (default: 8088)
#   E2E_DEV_OPERATOR_NAME   operator name header value    (default: E2E Smoke Operator)
#   E2E_DEV_OPERATOR_EMAIL  operator email header value   (default: e2e-smoke@agentkeeper.local)
#   E2E_SMOKE_SECRET_PATH   broker secret path to resolve (default: demo/example)
#   E2E_SMOKE_PATH_PATTERN  path-rule pattern to grant    (default: demo/*)
#   E2E_SMOKE_TIMEOUT_S     total wall-clock budget       (default: 60, SC-001)
#
# Exit codes:
#   0    full round trip + correlation match
#   1    a step failed / assertion failure / correlation mismatch
#   2    preflight failed (binaries missing, cluster absent, port-forward unreachable)
#   124  wall-clock budget exceeded (E2E_SMOKE_TIMEOUT_S)
#
# Security: SESSION_TOKEN and the credential secret are held in shell
# variables only and are NEVER written to stdout, stderr, or any file
# (smoke contract Security clause).
set -euo pipefail

# ── Defaults ──────────────────────────────────────────────────────────────────
: "${KIND_CLUSTER_NAME:=agentkeeper}"
: "${KB_NAMESPACE:=agentkeeper}"
: "${E2E_PORT_DASHBOARD:=8090}"
: "${KIND_PORT_BROKER:=8080}"
: "${KIND_PORT_SESSION:=8082}"
: "${KIND_PORT_AUDITOR:=8088}"
: "${E2E_DEV_OPERATOR_NAME:=E2E Smoke Operator}"
: "${E2E_DEV_OPERATOR_EMAIL:=e2e-smoke@agentkeeper.local}"
: "${E2E_SMOKE_SECRET_PATH:=demo/example}"
: "${E2E_SMOKE_PATH_PATTERN:=demo/*}"
: "${E2E_SMOKE_TIMEOUT_S:=60}"

TS=$(date +%s)
: "${E2E_SMOKE_CLIENT_DISPLAY_NAME:=e2e-smoke-${TS}}"
# Caller-supplied correlation ids so the S4/S6 audit queries are deterministic.
E2E_SMOKE_CORRELATION_ID="e2e-smoke-${TS}"
E2E_SMOKE_REVOKE_CORRELATION_ID="e2e-smoke-revoke-${TS}"

PROG="e2e-smoke"

# ── Helpers (mirror kind/scripts/example.sh) ──────────────────────────────────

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
# Runs curl and returns the response body on stdout. Exits via step_fail
# (exit 1) if curl errors or the HTTP status does not match expected.
# Response headers are dumped to ${_CURL_HEADERS} for correlation capture.
_CURL_HEADERS=""
curl_json() {
    local step="$1"
    local expected_status="$2"
    shift 2

    local tmpfile hdrfile
    tmpfile=$(mktemp)
    hdrfile=$(mktemp)
    # shellcheck disable=SC2064
    trap "rm -f '${tmpfile}' '${hdrfile}'" RETURN

    local http_status
    http_status=$(curl \
        --silent \
        --show-error \
        --max-time 10 \
        --write-out "%{http_code}" \
        --dump-header "${hdrfile}" \
        --output "${tmpfile}" \
        "$@") || {
        step_fail "${step}" "curl network error" "" \
            "make e2e-up  (and ensure port-forwards are reachable)"
    }

    _CURL_HEADERS=$(cat "${hdrfile}")

    local body
    body=$(cat "${tmpfile}")

    if [[ "${http_status}" != "${expected_status}" ]]; then
        step_fail "${step}" \
            "expected HTTP ${expected_status}, got ${http_status}" \
            "${body}" ""
    fi

    echo "${body}"
}

# header_value <header_name> — echoes the first value of the named header from
# the last curl_json call's response headers (case-insensitive).
header_value() {
    local want="$1"
    echo "${_CURL_HEADERS}" | awk -v want="${want}" '
        BEGIN { lw=tolower(want) }
        {
            idx=index($0,":")
            if(idx>0){
                name=tolower(substr($0,1,idx-1))
                val=substr($0,idx+1)
                gsub(/^[ \t]+|[ \t\r]+$/,"",val)
                if(name==lw){print val; exit}
            }
        }'
}

# ── Port-forward lifecycle ────────────────────────────────────────────────────

PF_PIDS=()
PF_LOGS=()

cleanup_port_forwards() {
    for pid in "${PF_PIDS[@]:-}"; do
        if [[ -n "${pid}" ]] && kill -0 "${pid}" 2>/dev/null; then
            kill "${pid}" 2>/dev/null || true
            wait "${pid}" 2>/dev/null || true
        fi
    done
    for log in "${PF_LOGS[@]:-}"; do
        rm -f "${log}" 2>/dev/null || true
    done
}
trap cleanup_port_forwards EXIT

# start_port_forward <service> <local_port> <remote_port>
start_port_forward() {
    local service="$1"
    local local_port="$2"
    local remote_port="$3"
    local log
    log=$(mktemp -t e2e-smoke-pf-XXXXXX.log)
    PF_LOGS+=("${log}")
    kubectl --context "kind-${KIND_CLUSTER_NAME}" -n "${KB_NAMESPACE}" \
        port-forward "svc/${service}" "${local_port}:${remote_port}" \
        >"${log}" 2>&1 &
    PF_PIDS+=("$!")
}

# wait_for_http <url> <timeout_s> — polls until the URL returns 2xx.
wait_for_http() {
    local url="$1"
    local timeout_s="$2"
    local deadline=$(( $(date +%s) + timeout_s ))
    while [[ $(date +%s) -lt ${deadline} ]]; do
        if curl --silent --fail --max-time 2 "${url}" >/dev/null 2>&1; then
            return 0
        fi
        sleep 0.25
    done
    return 1
}

# ── Preflight (exit 2 on failure) ─────────────────────────────────────────────

do_preflight() {
    step_start "preflight"

    for bin in jq curl kubectl kind; do
        if ! command -v "${bin}" >/dev/null 2>&1; then
            echo "${PROG}: ✗ preflight failed — ${bin} not found" >&2
            exit 2
        fi
    done

    if ! kind get clusters 2>/dev/null | grep -qx "${KIND_CLUSTER_NAME}"; then
        echo "${PROG}: ✗ preflight failed — kind cluster '${KIND_CLUSTER_NAME}' not found" >&2
        echo "              next:   make e2e-up" >&2
        exit 2
    fi

    # Start the four port-forwards the round trip needs: dashboard entrypoint
    # (nginx → BFF), secret-broker (resolve), session-manager (open session),
    # and client-auditor (audit query).
    start_port_forward "dashboard-web" "${E2E_PORT_DASHBOARD}" 8080
    start_port_forward "secret-broker" "${KIND_PORT_BROKER}" 8080
    start_port_forward "session-manager" "${KIND_PORT_SESSION}" 8082
    start_port_forward "client-auditor" "${KIND_PORT_AUDITOR}" 8088

    # dashboard-web (nginx) has no /healthz; its SPA root (/) is the probe.
    # The three backend services expose /healthz.
    local probes=(
        "http://localhost:${E2E_PORT_DASHBOARD}/"
        "http://localhost:${KIND_PORT_BROKER}/healthz"
        "http://localhost:${KIND_PORT_SESSION}/healthz"
        "http://localhost:${KIND_PORT_AUDITOR}/healthz"
    )
    for url in "${probes[@]}"; do
        if ! wait_for_http "${url}" 30; then
            echo "${PROG}: ✗ preflight failed — ${url} unreachable" >&2
            exit 2
        fi
    done

    step_ok "preflight" "4/4 endpoints reachable"
}

# ── S1: register-client ───────────────────────────────────────────────────────

do_register_client() {
    step_start "register-client" "displayName=\"${E2E_SMOKE_CLIENT_DISPLAY_NAME}\""

    local resp
    resp=$(curl_json "register-client" "201" \
        -X POST \
        -H "Content-Type: application/json" \
        -H "X-Agentkeeper-Operator-Name: ${E2E_DEV_OPERATOR_NAME}" \
        -H "X-Agentkeeper-Operator-Email: ${E2E_DEV_OPERATOR_EMAIL}" \
        -d "{\"displayName\":\"${E2E_SMOKE_CLIENT_DISPLAY_NAME}\"}" \
        "http://localhost:${E2E_PORT_DASHBOARD}/api/users")

    CLIENT_ID=$(echo "${resp}" | jq -r '.id // empty')
    if [[ -z "${CLIENT_ID}" ]]; then
        step_fail "register-client" "response missing 'id' field" "${resp}" ""
    fi

    step_ok "register-client" "id=${CLIENT_ID}"
}

# ── grant-path-rule (supporting S3 broker authorization) ──────────────────────

do_grant_path_rule() {
    step_start "grant-path-rule" "pattern=\"${E2E_SMOKE_PATH_PATTERN}\""

    local resp
    resp=$(curl_json "grant-path-rule" "201" \
        -X POST \
        -H "Content-Type: application/json" \
        -H "X-Agentkeeper-Operator-Name: ${E2E_DEV_OPERATOR_NAME}" \
        -H "X-Agentkeeper-Operator-Email: ${E2E_DEV_OPERATOR_EMAIL}" \
        -d "{\"pattern\":\"${E2E_SMOKE_PATH_PATTERN}\"}" \
        "http://localhost:${E2E_PORT_DASHBOARD}/api/users/${CLIENT_ID}/path-rules")

    local rule_id
    rule_id=$(echo "${resp}" | jq -r '.id // empty')
    if [[ -z "${rule_id}" ]]; then
        step_fail "grant-path-rule" "response missing 'id' field" "${resp}" ""
    fi

    step_ok "grant-path-rule" "id=${rule_id}"
}

# ── S2: create-api-key (paired audit) ─────────────────────────────────────────

do_create_api_key() {
    step_start "create-api-key"

    local resp
    resp=$(curl_json "create-api-key" "201" \
        -X POST \
        -H "Content-Type: application/json" \
        -H "X-Agentkeeper-Operator-Name: ${E2E_DEV_OPERATOR_NAME}" \
        -H "X-Agentkeeper-Operator-Email: ${E2E_DEV_OPERATOR_EMAIL}" \
        -H "X-Correlation-Id: ${E2E_SMOKE_CORRELATION_ID}" \
        -d "{}" \
        "http://localhost:${E2E_PORT_DASHBOARD}/api/users/${CLIENT_ID}/api-keys")

    # Capture the key id (safe to log); the raw key (.key) is intentionally
    # never referenced or echoed (smoke contract Security clause).
    API_KEY_ID=$(echo "${resp}" | jq -r '.id // empty')
    if [[ -z "${API_KEY_ID}" ]]; then
        step_fail "create-api-key" "response missing 'id' field" "${resp}" ""
    fi

    # Confirm the BFF echoed our correlation id back (defense-in-depth; the
    # auditor query does not depend on this, but a mismatch would indicate
    # the header was dropped before the CorrelationID middleware resolved it).
    local echoed
    echoed=$(header_value "X-Correlation-Id")
    if [[ -n "${echoed}" && "${echoed}" != "${E2E_SMOKE_CORRELATION_ID}" ]]; then
        step_fail "create-api-key" \
            "BFF echoed a different correlation id (${echoed})" "" ""
    fi

    step_ok "create-api-key" "keyId=${API_KEY_ID} correlationId=${E2E_SMOKE_CORRELATION_ID}"
}

# ── mint-credential + open-session (supporting S3 broker session token) ───────

do_mint_credential() {
    step_start "mint-credential"

    local resp
    resp=$(curl_json "mint-credential" "201" \
        -X POST \
        -H "Content-Type: application/json" \
        -H "X-Agentkeeper-Operator-Name: ${E2E_DEV_OPERATOR_NAME}" \
        -H "X-Agentkeeper-Operator-Email: ${E2E_DEV_OPERATOR_EMAIL}" \
        -d "{}" \
        "http://localhost:${E2E_PORT_DASHBOARD}/api/users/${CLIENT_ID}/credentials")

    # Held in a shell variable only — never echoed.
    CREDENTIAL_SECRET=$(echo "${resp}" | jq -r '.secret // empty')
    if [[ -z "${CREDENTIAL_SECRET}" ]]; then
        step_fail "mint-credential" "response missing 'secret' field" "${resp}" ""
    fi

    step_ok "mint-credential"
}

do_open_session() {
    step_start "open-session"

    local resp
    resp=$(curl_json "open-session" "201" \
        -X POST \
        -H "Content-Type: application/json" \
        -d "{\"clientId\":\"${CLIENT_ID}\",\"secret\":\"${CREDENTIAL_SECRET}\"}" \
        "http://localhost:${KIND_PORT_SESSION}/v1/sessions")

    # Held in a shell variable only — never echoed.
    SESSION_TOKEN=$(echo "${resp}" | jq -r '.token // empty')
    if [[ -z "${SESSION_TOKEN}" ]]; then
        step_fail "open-session" "response missing 'token' field" "${resp}" ""
    fi

    SESSION_ID=$(echo "${resp}" | jq -r '.sessionId // empty')
    if [[ -z "${SESSION_ID}" ]]; then
        step_fail "open-session" "response missing 'sessionId' field" "${resp}" ""
    fi

    step_ok "open-session" "sessionId=${SESSION_ID}"
}

# ── S3: resolve-secret via the secret-broker ──────────────────────────────────

do_resolve_secret() {
    step_start "resolve-secret" "path=\"${E2E_SMOKE_SECRET_PATH}\""

    local resp
    resp=$(curl_json "resolve-secret" "200" \
        -X POST \
        -H "Content-Type: application/json" \
        -H "Authorization: Bearer ${SESSION_TOKEN}" \
        -d "{\"path\":\"${E2E_SMOKE_SECRET_PATH}\"}" \
        "http://localhost:${KIND_PORT_BROKER}/v1/secrets/access")

    local b64_value
    b64_value=$(echo "${resp}" | jq -r '.value // empty')
    if [[ -z "${b64_value}" ]]; then
        step_fail "resolve-secret" "response missing 'value' field" "${resp}" ""
    fi

    local decoded
    decoded=$(echo "${b64_value}" | base64 --decode 2>/dev/null || true)
    if [[ -z "${decoded}" ]]; then
        step_fail "resolve-secret" "base64 decode of value produced empty string" "${resp}" ""
    fi

    local byte_len
    byte_len=$(echo -n "${decoded}" | wc -c | tr -d ' ')
    step_ok "resolve-secret" "size=${byte_len}"
}

# ── S4: assert-audit-pair ─────────────────────────────────────────────────────

do_assert_audit_pair() {
    step_start "assert-audit-pair" "correlationId=${E2E_SMOKE_CORRELATION_ID}"

    # Query a window bracketing the smoke run (pad both ends for the
    # auditor's bounded write latency and any clock skew).
    local start end
    start=$(date -u -v-2M +"%Y-%m-%dT%H:%M:%SZ" 2>/dev/null || date -u -d "-2 minutes" +"%Y-%m-%dT%H:%M:%SZ")
    end=$(date -u -v+2M +"%Y-%m-%dT%H:%M:%SZ" 2>/dev/null || date -u -d "+2 minutes" +"%Y-%m-%dT%H:%M:%SZ")

    local found_intent=0
    local found_downstream=0
    local deadline=$(( $(date +%s) + 20 ))
    local body

    while [[ $(date +%s) -lt ${deadline} ]]; do
        body=$(curl \
            --silent \
            --show-error \
            --max-time 5 \
            "http://localhost:${KIND_PORT_AUDITOR}/v1/events?correlation_id=${E2E_SMOKE_CORRELATION_ID}&start=${start}&end=${end}") || {
            step_fail "assert-audit-pair" "auditor query curl error" "" ""
        }

        # jq returns 0/1 via `any`. Count operator-intent + downstream events.
        local intent_count downstream_count
        intent_count=$(echo "${body}" | jq -r \
            '[.items[]? | select(.source.service=="dashboard-api" and .action=="api_key.create")] | length' 2>/dev/null || echo 0)
        downstream_count=$(echo "${body}" | jq -r \
            '[.items[]? | select(.source.service=="session-manager" and .action=="apikey.created")] | length' 2>/dev/null || echo 0)

        if [[ "${intent_count}" -gt 0 && "${downstream_count}" -gt 0 ]]; then
            found_intent=1
            found_downstream=1
            break
        fi
        sleep 0.5
    done

    if [[ "${found_intent}" -ne 1 ]]; then
        step_fail "assert-audit-pair" \
            "no dashboard-api api_key.create event with correlation_id ${E2E_SMOKE_CORRELATION_ID}" \
            "${body}" ""
    fi
    if [[ "${found_downstream}" -ne 1 ]]; then
        step_fail "assert-audit-pair" \
            "no session-manager apikey.created event with correlation_id ${E2E_SMOKE_CORRELATION_ID}" \
            "${body}" ""
    fi

    step_ok "assert-audit-pair" "intent+downstream paired on correlationId=${E2E_SMOKE_CORRELATION_ID}"
}

# ── S5: assert-session-rotated-at ─────────────────────────────────────────────

do_rotate_session() {
    step_start "rotate-session" "rotatesFrom=${SESSION_ID}"

    local resp
    resp=$(curl_json "rotate-session" "201" \
        -X POST \
        -H "Content-Type: application/json" \
        -d "{\"clientId\":\"${CLIENT_ID}\",\"secret\":\"${CREDENTIAL_SECRET}\",\"rotatesFromSessionId\":\"${SESSION_ID}\"}" \
        "http://localhost:${KIND_PORT_SESSION}/v1/sessions")

    ROTATED_SESSION_ID=$(echo "${resp}" | jq -r '.sessionId // empty')
    if [[ -z "${ROTATED_SESSION_ID}" ]]; then
        step_fail "rotate-session" "response missing 'sessionId' field" "${resp}" ""
    fi
    if [[ "${ROTATED_SESSION_ID}" == "${SESSION_ID}" ]]; then
        step_fail "rotate-session" "rotation successor must have a new sessionId" "${resp}" ""
    fi

    step_ok "rotate-session" "successorId=${ROTATED_SESSION_ID}"
}

do_assert_session_rotated_at() {
    step_start "assert-session-rotated-at" "successorId=${ROTATED_SESSION_ID}"

    local start end
    start=$(date -u -v-2M +"%Y-%m-%dT%H:%M:%SZ" 2>/dev/null || date -u -d "-2 minutes" +"%Y-%m-%dT%H:%M:%SZ")
    end=$(date -u -v+2M +"%Y-%m-%dT%H:%M:%SZ" 2>/dev/null || date -u -d "+2 minutes" +"%Y-%m-%dT%H:%M:%SZ")

    local deadline=$(( $(date +%s) + 20 ))
    local body rotated_at

    while [[ $(date +%s) -lt ${deadline} ]]; do
        body=$(curl \
            --silent \
            --show-error \
            --max-time 5 \
            "http://localhost:${KIND_PORT_SESSION}/v1/sessions?client_id=${CLIENT_ID}&start=${start}&end=${end}") || {
            step_fail "assert-session-rotated-at" "session list curl error" "" ""
        }

        rotated_at=$(echo "${body}" | jq -r \
            --arg sid "${ROTATED_SESSION_ID}" \
            '.sessions[]? | select(.sessionId==$sid) | .rotatedAt // empty' 2>/dev/null || true)

        if [[ -n "${rotated_at}" && "${rotated_at}" != "null" ]]; then
            step_ok "assert-session-rotated-at" "rotatedAt=${rotated_at}"
            return 0
        fi
        sleep 0.5
    done

    step_fail "assert-session-rotated-at" \
        "rotation successor ${ROTATED_SESSION_ID} has no non-null rotatedAt in GET /v1/sessions" \
        "${body}" ""
}

# ── S6: assert-revoke-correlation ─────────────────────────────────────────────

do_revoke_all_sessions() {
    step_start "revoke-all-sessions" "correlationId=${E2E_SMOKE_REVOKE_CORRELATION_ID}"

    local resp
    resp=$(curl_json "revoke-all-sessions" "200" \
        -X POST \
        -H "Content-Type: application/json" \
        -H "X-Agentkeeper-Operator-Name: ${E2E_DEV_OPERATOR_NAME}" \
        -H "X-Agentkeeper-Operator-Email: ${E2E_DEV_OPERATOR_EMAIL}" \
        -H "X-Correlation-Id: ${E2E_SMOKE_REVOKE_CORRELATION_ID}" \
        -d "{}" \
        "http://localhost:${E2E_PORT_DASHBOARD}/api/users/${CLIENT_ID}/sessions/revoke-all")

    local revoked_count
    revoked_count=$(echo "${resp}" | jq -r '.revokedCount // empty')
    if [[ -z "${revoked_count}" ]]; then
        step_fail "revoke-all-sessions" "response missing 'revokedCount' field" "${resp}" ""
    fi
    if [[ "${revoked_count}" -lt 1 ]]; then
        step_fail "revoke-all-sessions" \
            "expected at least one revoked session, got revokedCount=${revoked_count}" \
            "${resp}" ""
    fi

    local echoed
    echoed=$(header_value "X-Correlation-Id")
    if [[ -n "${echoed}" && "${echoed}" != "${E2E_SMOKE_REVOKE_CORRELATION_ID}" ]]; then
        step_fail "revoke-all-sessions" \
            "BFF echoed a different correlation id (${echoed})" "" ""
    fi

    step_ok "revoke-all-sessions" "revokedCount=${revoked_count} correlationId=${E2E_SMOKE_REVOKE_CORRELATION_ID}"
}

do_assert_revoke_correlation() {
    step_start "assert-revoke-correlation" "correlationId=${E2E_SMOKE_REVOKE_CORRELATION_ID}"

    local start end
    start=$(date -u -v-2M +"%Y-%m-%dT%H:%M:%SZ" 2>/dev/null || date -u -d "-2 minutes" +"%Y-%m-%dT%H:%M:%SZ")
    end=$(date -u -v+2M +"%Y-%m-%dT%H:%M:%SZ" 2>/dev/null || date -u -d "+2 minutes" +"%Y-%m-%dT%H:%M:%SZ")

    local found_intent=0
    local found_downstream=0
    local deadline=$(( $(date +%s) + 20 ))
    local body

    while [[ $(date +%s) -lt ${deadline} ]]; do
        body=$(curl \
            --silent \
            --show-error \
            --max-time 5 \
            "http://localhost:${KIND_PORT_AUDITOR}/v1/events?correlation_id=${E2E_SMOKE_REVOKE_CORRELATION_ID}&start=${start}&end=${end}") || {
            step_fail "assert-revoke-correlation" "auditor query curl error" "" ""
        }

        local intent_count downstream_count
        intent_count=$(echo "${body}" | jq -r \
            '[.items[]? | select(.source.service=="dashboard-api" and .action=="session.revoke_all")] | length' 2>/dev/null || echo 0)
        downstream_count=$(echo "${body}" | jq -r \
            '[.items[]? | select(.source.service=="session-manager" and .action=="session.revoke")] | length' 2>/dev/null || echo 0)

        if [[ "${intent_count}" -gt 0 && "${downstream_count}" -gt 0 ]]; then
            found_intent=1
            found_downstream=1
            break
        fi
        sleep 0.5
    done

    if [[ "${found_intent}" -ne 1 ]]; then
        step_fail "assert-revoke-correlation" \
            "no dashboard-api session.revoke_all event with correlation_id ${E2E_SMOKE_REVOKE_CORRELATION_ID}" \
            "${body}" ""
    fi
    if [[ "${found_downstream}" -ne 1 ]]; then
        step_fail "assert-revoke-correlation" \
            "no session-manager session.revoke event with correlation_id ${E2E_SMOKE_REVOKE_CORRELATION_ID}" \
            "${body}" ""
    fi

    step_ok "assert-revoke-correlation" \
        "intent+downstream paired on correlationId=${E2E_SMOKE_REVOKE_CORRELATION_ID}"
}

# ── Main ──────────────────────────────────────────────────────────────────────

main() {
    local start_ms
    start_ms=$(date +%s%3N 2>/dev/null | grep -E '^[0-9]+$' || echo "$(date +%s)000")

    # Wrap the round trip in the wall-clock budget (SC-001). `timeout` exits
    # 124 on expiry, matching the documented exit code.
    if [[ "${E2E_SMOKE_TIMEOUT_S}" -gt 0 ]] && command -v timeout >/dev/null 2>&1; then
        if [[ -z "${_E2E_SMOKE_UNDER_TIMEOUT:-}" ]]; then
            export _E2E_SMOKE_UNDER_TIMEOUT=1
            exec timeout "${E2E_SMOKE_TIMEOUT_S}" bash "${BASH_SOURCE[0]}" "$@"
        fi
    fi

    do_preflight

    CLIENT_ID=""
    API_KEY_ID=""
    CREDENTIAL_SECRET=""
    SESSION_TOKEN=""
    SESSION_ID=""
    ROTATED_SESSION_ID=""

    do_register_client
    do_grant_path_rule
    do_create_api_key
    do_mint_credential
    do_open_session
    do_resolve_secret
    do_assert_audit_pair
    do_rotate_session
    do_assert_session_rotated_at
    do_revoke_all_sessions
    do_assert_revoke_correlation

    local end_ms
    end_ms=$(date +%s%3N 2>/dev/null | grep -E '^[0-9]+$' || echo "$(date +%s)000")
    local elapsed_ms=$(( end_ms - start_ms ))
    echo "${PROG}: ✓ all steps complete (${elapsed_ms}ms)"
}

main "$@"
