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
#   MCP_DEMO_REVOKE_WAIT_S         poll budget for post-revoke block (default: 30)
#   MCP_DEMO_AWAIT_BLOCKED_READ_TIMEOUT_S  per-read timeout within that poll (default: 3)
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

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
_SCRIPT_DIR="${REPO_ROOT}/kind/scripts"

# shellcheck source=lib.sh
source "${_SCRIPT_DIR}/lib.sh"
# shellcheck source=e2e/lib.sh
source "${_SCRIPT_DIR}/e2e/lib.sh"
# shellcheck source=mcp-demo/lib.sh
source "${_SCRIPT_DIR}/mcp-demo/lib.sh"
# shellcheck source=diagnose.sh
source "${_SCRIPT_DIR}/diagnose.sh"

# ── Defaults ──────────────────────────────────────────────────────────────────
: "${KIND_CLUSTER_NAME:=agentkeeper}"
: "${KB_NAMESPACE:=agentkeeper}"
: "${KIND_TIMEOUT:=5m}"
: "${E2E_PORT_DASHBOARD:=8090}"
: "${KIND_PORT_SESSION:=8082}"
: "${KIND_PORT_AUDITOR:=8088}"
: "${MCP_DEMO_REVALIDATION_INTERVAL:=5s}"
: "${MCP_DEMO_REVOKE_WAIT_S:=30}"
# Per-read timeout for each await-blocked poll iteration: kept short so the
# outer MCP_DEMO_REVOKE_WAIT_S deadline — not a single slow CPU-starved
# read/jq/kubectl round trip — governs pass/fail (see do_await_blocked).
: "${MCP_DEMO_AWAIT_BLOCKED_READ_TIMEOUT_S:=3}"
: "${MCP_DEMO_TIMEOUT_S:=900}"
: "${E2E_DEV_OPERATOR_NAME:=MCP Demo Operator}"
: "${E2E_DEV_OPERATOR_EMAIL:=mcp-demo@agentkeeper.local}"
# MCP_DEMO_SKIP_BRINGUP — intentionally unset by default (see make-target-contract.md)

TS=$(date +%s)
PAYMENTS_DISPLAY_NAME="payments-agent-${TS}"
REPORTING_DISPLAY_NAME="reporting-agent-${TS}"

PROG="mcp-demo"

DEMO_SECRET_PATHS=(
    "payments/db-password"
    "payments/api-token"
    "reporting/quarterly-report-key"
)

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

# redact_sensitive_body <json_or_text>
# Strip raw API keys and credential secrets before any failure diagnostic is printed.
redact_sensitive_body() {
    local body="$1"
    if [[ -z "${body}" ]]; then
        return 0
    fi
    if echo "${body}" | jq -e . >/dev/null 2>&1; then
        echo "${body}" | jq -c 'walk(if type == "object" then
            with_entries(if .key == "key" or .key == "secret" then .value = "<redacted>" else . end)
        else . end)' 2>/dev/null || echo "<unparseable-json>"
    else
        echo "${body}" | head -c 1024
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
        truncated=$(redact_sensitive_body "${body}")
        echo "              response: ${truncated}" >&2
    fi
    if [[ -n "${next}" ]]; then
        echo "              next:    ${next}" >&2
    fi
    exit 1
}

preflight_fail() {
    local reason="$1"
    local next="${2:-}"
    echo "${PROG}: ✗ preflight: ${reason}" >&2
    if [[ -n "${next}" ]]; then
        echo "              next:    ${next}" >&2
    fi
    exit 2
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
        step_fail "${step}" "curl network error" "" \
            "ensure port-forwards are running (preflight step)"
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

start_port_forward() {
    local service="$1"
    local local_port="$2"
    local remote_port="$3"
    local log
    log=$(mktemp -t mcp-demo-pf-XXXXXX.log)
    PF_LOGS+=("${log}")
    kubectl --context "kind-${KIND_CLUSTER_NAME}" -n "${KB_NAMESPACE}" \
        port-forward "svc/${service}" "${local_port}:${remote_port}" \
        >"${log}" 2>&1 &
    PF_PIDS+=("$!")
}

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

# wait_e2e_dashboard_readiness — mirrors kind/scripts/e2e/up.sh.
wait_e2e_dashboard_readiness() {
    local context="kind-${KIND_CLUSTER_NAME}"
    local app resource

    for app in dashboard-api dashboard-web; do
        resource="deployment/${app}"
        if ! kubectl --context "${context}" -n "${KB_NAMESPACE}" \
                rollout status "${resource}" --timeout="${KIND_TIMEOUT}" \
                >/dev/null 2>&1; then
            diagnose_label "${app}"
            step_fail "bring-up" \
                "${resource} failed readiness within ${KIND_TIMEOUT}" \
                "" \
                "kubectl --context ${context} -n ${KB_NAMESPACE} describe ${resource}"
        fi
    done
}

build_dashboard_web() {
    docker build -t dashboard-web:latest \
        -f "${REPO_ROOT}/web/dashboard/Dockerfile" \
        "${REPO_ROOT}/web/dashboard" >/dev/null
}

load_dashboard_web() {
    kind load docker-image dashboard-web:latest --name "${KIND_CLUSTER_NAME}"
}

start_port_forwards() {
    start_port_forward "dashboard-web" "${E2E_PORT_DASHBOARD}" 8080
    start_port_forward "session-manager" "${KIND_PORT_SESSION}" 8082
    start_port_forward "client-auditor" "${KIND_PORT_AUDITOR}" 8088
}

# ── Step 0: preflight ─────────────────────────────────────────────────────────

do_preflight() {
    step_start "preflight"

    for bin in jq curl kubectl kind base64; do
        if ! command -v "${bin}" >/dev/null 2>&1; then
            preflight_fail "${bin} not found"
        fi
    done

    if ! kind get clusters 2>/dev/null | grep -qx "${KIND_CLUSTER_NAME}"; then
        echo "${PROG}: creating kind cluster '${KIND_CLUSTER_NAME}'"
        local make_vars=(
            "KIND_CLUSTER_NAME=${KIND_CLUSTER_NAME}"
            "KIND_CLUSTER_CONFIG=${KIND_CLUSTER_CONFIG:-kind/cluster.yaml}"
            "KB_NAMESPACE=${KB_NAMESPACE}"
            "PROVIDER=file"
        )
        if ! make -C "${REPO_ROOT}" "${make_vars[@]}" kind-create; then
            preflight_fail "kind-create failed" "make kind-create"
        fi
    fi

    if [[ -n "${MCP_DEMO_SKIP_BRINGUP:-}" ]]; then
        start_port_forward "dashboard-web" "${E2E_PORT_DASHBOARD}" 8080
        start_port_forward "session-manager" "${KIND_PORT_SESSION}" 8082
        start_port_forward "client-auditor" "${KIND_PORT_AUDITOR}" 8088

        local probes=(
            "http://localhost:${E2E_PORT_DASHBOARD}/"
            "http://localhost:${KIND_PORT_SESSION}/healthz"
            "http://localhost:${KIND_PORT_AUDITOR}/healthz"
        )
        for url in "${probes[@]}"; do
            if ! wait_for_http "${url}" 30; then
                preflight_fail "${url} unreachable (MCP_DEMO_SKIP_BRINGUP set)" \
                    "make mcp-demo  (or  make e2e-up)"
            fi
        done
        step_ok "preflight" "cluster=${KIND_CLUSTER_NAME} 3/3 endpoints reachable"
    else
        step_ok "preflight" "cluster=${KIND_CLUSTER_NAME} binaries OK"
    fi
}

# ── Step 1: bring-up ──────────────────────────────────────────────────────────

# _broker_revalidation_interval prints the broker's identity.revalidation_interval
# (e.g. "5s", "60s") or empty when unknown.
_broker_revalidation_interval() {
    local context="kind-${KIND_CLUSTER_NAME}"
    kubectl --context "${context}" -n "${KB_NAMESPACE}" exec \
        deploy/secret-broker -- \
        grep -E 'revalidation_interval' /etc/agentkeeper/config.yaml 2>/dev/null \
        | sed -n 's/.*revalidation_interval:[[:space:]]*"\([^"]*\)".*/\1/p' \
        | head -n1 || true
}

# ensure_mcp_demo_broker_config — when reusing a cluster (MCP_DEMO_SKIP_BRINGUP),
# other kind tests may have re-applied dev/kind and reverted the demo-only 5s
# revalidation interval. Re-apply the mcp-demo overlay delta before revocation steps.
ensure_mcp_demo_broker_config() {
    local interval
    interval=$(_broker_revalidation_interval)
    if [[ "${interval}" == "5s" ]]; then
        return 0
    fi

    local context="kind-${KIND_CLUSTER_NAME}"
    local overlay="${REPO_ROOT}/deploy/kustomize/e2e/mcp-demo"

    echo "${PROG}: ▶ bring-up (restoring mcp-demo broker config; was revalidation_interval=${interval:-unknown})"

    if ! kubectl --context "${context}" apply -k "${overlay}" --validate=false; then
        step_fail "bring-up" \
            "kubectl apply -k deploy/kustomize/e2e/mcp-demo failed (config restore)" \
            "" \
            "kubectl --context ${context} -n ${KB_NAMESPACE} get pods -l app=secret-broker"
    fi

    # ConfigMap-only deltas do not roll pods automatically — restart so the
    # mounted config.yaml reflects the demo 5s interval.
    if ! kubectl --context "${context}" -n "${KB_NAMESPACE}" \
            rollout restart deployment/secret-broker >/dev/null 2>&1; then
        step_fail "bring-up" \
            "kubectl rollout restart deployment/secret-broker failed (config restore)" \
            "" \
            "kubectl --context ${context} -n ${KB_NAMESPACE} get deployment secret-broker"
    fi

    if ! kubectl --context "${context}" -n "${KB_NAMESPACE}" \
            rollout status deployment/secret-broker --timeout="${KIND_TIMEOUT}" \
            >/dev/null 2>&1; then
        diagnose_label "secret-broker"
        step_fail "bring-up" \
            "secret-broker failed rollout after mcp-demo config restore" \
            "" \
            "kubectl --context ${context} -n ${KB_NAMESPACE} describe deployment/secret-broker"
    fi
}

do_bring_up() {
    if [[ -n "${MCP_DEMO_SKIP_BRINGUP:-}" ]]; then
        step_start "bring-up" "skipped (MCP_DEMO_SKIP_BRINGUP set)"
        ensure_mcp_demo_broker_config
        step_ok "bring-up" "skipped"
        return 0
    fi

    step_start "bring-up" "overlay=deploy/kustomize/e2e/mcp-demo"

    local overlay="${REPO_ROOT}/deploy/kustomize/e2e/mcp-demo"
    if [[ ! -d "${overlay}" ]]; then
        step_fail "bring-up" "missing overlay at ${overlay}" "" ""
    fi

    local make_vars=(
        "KIND_CLUSTER_NAME=${KIND_CLUSTER_NAME}"
        "KIND_CLUSTER_CONFIG=${KIND_CLUSTER_CONFIG:-kind/cluster.yaml}"
        "KB_NAMESPACE=${KB_NAMESPACE}"
        "PROVIDER=file"
        "KIND_TIMEOUT=${KIND_TIMEOUT}"
    )

    if ! make -C "${REPO_ROOT}" "${make_vars[@]}" kind-build; then
        step_fail "bring-up" "kind-build failed" "" "make kind-build"
    fi
    build_dashboard_web
    if ! make -C "${REPO_ROOT}" "${make_vars[@]}" kind-load; then
        step_fail "bring-up" "kind-load failed" "" "make kind-load"
    fi
    load_dashboard_web

    ensure_namespace
    if ! kubectl --context "kind-${KIND_CLUSTER_NAME}" \
            apply -k "${overlay}"; then
        step_fail "bring-up" "kubectl apply -k deploy/kustomize/e2e/mcp-demo failed" "" \
            "kubectl --context kind-${KIND_CLUSTER_NAME} -n ${KB_NAMESPACE} get events"
    fi

    if ! bash "${REPO_ROOT}/kind/scripts/wait.sh"; then
        step_fail "bring-up" "core workloads not Ready within ${KIND_TIMEOUT}" "" \
            "kubectl --context kind-${KIND_CLUSTER_NAME} -n ${KB_NAMESPACE} get pods"
    fi

    wait_e2e_dashboard_readiness

    # On a pre-existing non-demo cluster the overlay's ConfigMap-only delta
    # (disableNameSuffixHash + merge) does not trigger a Deployment rollout,
    # so a broker already on the production 60s interval would stay there.
    # ensure_mcp_demo_broker_config is idempotent (early-returns when already
    # 5s) — the MCP_DEMO_SKIP_BRINGUP path above already relies on it.
    ensure_mcp_demo_broker_config

    start_port_forwards
    sleep 1

    if ! wait_for_http "http://localhost:${E2E_PORT_DASHBOARD}/" 60; then
        step_fail "bring-up" "dashboard entrypoint unreachable after rollout" "" \
            "kubectl --context kind-${KIND_CLUSTER_NAME} -n ${KB_NAMESPACE} get pods -l app=dashboard-web"
    fi

    step_ok "bring-up" "all pods Ready, dashboard reachable"
}

# ── Step 2: verify-seeds ──────────────────────────────────────────────────────

# _demo_secrets_missing_on_broker prints one path per line that is absent on the
# broker PVC. Empty output means all DEMO_SECRET_PATHS are present.
_demo_secrets_missing_on_broker() {
    local context="kind-${KIND_CLUSTER_NAME}"
    local path
    for path in "${DEMO_SECRET_PATHS[@]}"; do
        if ! kubectl --context "${context}" -n "${KB_NAMESPACE}" exec \
                deploy/secret-broker -- \
                test -f "/var/lib/agentkeeper/secrets/${path}" 2>/dev/null; then
            echo "${path}"
        fi
    done
}

do_verify_seeds() {
    step_start "verify-seeds"

    local context="kind-${KIND_CLUSTER_NAME}"
    local job_exists=false
    if kubectl --context "${context}" -n "${KB_NAMESPACE}" \
            get job/secret-seeder >/dev/null 2>&1; then
        job_exists=true
    fi

    if [[ "${job_exists}" == "true" ]]; then
        local failed
        failed=$(kubectl --context "${context}" -n "${KB_NAMESPACE}" \
            get job/secret-seeder \
            -o "jsonpath={.status.conditions[?(@.type=='Failed')].status}" \
            2>/dev/null || true)
        if [[ "${failed}" == "True" ]]; then
            step_fail "verify-seeds" \
                "secret-seeder Job failed" \
                "" \
                "kubectl --context ${context} -n ${KB_NAMESPACE} logs job/secret-seeder"
        fi

        local job_status
        job_status=$(kubectl --context "${context}" -n "${KB_NAMESPACE}" \
            get job/secret-seeder \
            -o "jsonpath={.status.conditions[?(@.type=='Complete')].status}" \
            2>/dev/null || true)

        if [[ "${job_status}" != "True" ]]; then
            if ! kubectl --context "${context}" -n "${KB_NAMESPACE}" \
                    wait --for=condition=Complete \
                    --timeout="${KIND_TIMEOUT}" \
                    "job/secret-seeder" >/dev/null 2>&1; then
                failed=$(kubectl --context "${context}" -n "${KB_NAMESPACE}" \
                    get job/secret-seeder \
                    -o "jsonpath={.status.conditions[?(@.type=='Failed')].status}" \
                    2>/dev/null || true)
                if [[ "${failed}" == "True" ]]; then
                    step_fail "verify-seeds" \
                        "secret-seeder Job failed" \
                        "" \
                        "kubectl --context ${context} -n ${KB_NAMESPACE} logs job/secret-seeder"
                fi
                step_fail "verify-seeds" \
                    "secret-seeder Job not Complete within ${KIND_TIMEOUT}" \
                    "" \
                    "kubectl --context ${context} -n ${KB_NAMESPACE} wait --for=condition=Complete job/secret-seeder --timeout=${KIND_TIMEOUT}"
            fi
        fi
    fi

    # Authoritative check: demo secrets on the broker PVC. A completed Job may be
    # GC'd (ttlSecondsAfterFinished) while the seeded files persist — same pattern
    # as tests/system/kind/us2_seed_job_test.go TestSeedJobCompletesAfterKindUp.
    local missing
    missing=$(_demo_secrets_missing_on_broker)
    if [[ -n "${missing}" ]]; then
        local missing_flat
        missing_flat=$(echo "${missing}" | tr '\n' ' ')
        if [[ "${job_exists}" != "true" ]]; then
            step_fail "verify-seeds" \
                "demo secret(s) missing and secret-seeder Job not found: ${missing_flat}" \
                "" \
                "kubectl apply -k deploy/kustomize/e2e/mcp-demo && bash kind/scripts/wait.sh"
        fi
        step_fail "verify-seeds" \
            "demo secret(s) missing on broker PVC: ${missing_flat}" \
            "" \
            "kubectl --context ${context} -n ${KB_NAMESPACE} logs job/secret-seeder"
    fi

    step_ok "verify-seeds" "${#DEMO_SECRET_PATHS[@]}/${#DEMO_SECRET_PATHS[@]} demo secrets present"
}

# ── Onboarding helper (steps 3–4) ─────────────────────────────────────────────

# onboard_agent <step_name> <display_name> <path_pattern> <client_id_var> <cred_var> <key_var> <key_id_var>
onboard_agent() {
    local step="$1"
    local display_name="$2"
    local path_pattern="$3"
    local -n out_client_id="$4"
    local -n out_credential="$5"
    local -n out_api_key="$6"
    local -n out_api_key_id="$7"

    step_start "${step}" "displayName=\"${display_name}\""

    local resp
    resp=$(curl_json "${step}" "201" \
        -X POST \
        -H "Content-Type: application/json" \
        -H "X-Agentkeeper-Operator-Name: ${E2E_DEV_OPERATOR_NAME}" \
        -H "X-Agentkeeper-Operator-Email: ${E2E_DEV_OPERATOR_EMAIL}" \
        -d "{\"displayName\":\"${display_name}\"}" \
        "http://localhost:${E2E_PORT_DASHBOARD}/api/users")

    out_client_id=$(echo "${resp}" | jq -r '.id // empty')
    if [[ -z "${out_client_id}" ]]; then
        step_fail "${step}" "response missing 'id' field" "${resp}" ""
    fi

    resp=$(curl_json "${step}" "201" \
        -X POST \
        -H "Content-Type: application/json" \
        -H "X-Agentkeeper-Operator-Name: ${E2E_DEV_OPERATOR_NAME}" \
        -H "X-Agentkeeper-Operator-Email: ${E2E_DEV_OPERATOR_EMAIL}" \
        -d "{\"pattern\":\"${path_pattern}\"}" \
        "http://localhost:${E2E_PORT_DASHBOARD}/api/users/${out_client_id}/path-rules")

    local rule_id
    rule_id=$(echo "${resp}" | jq -r '.id // empty')
    if [[ -z "${rule_id}" ]]; then
        step_fail "${step}" "path-rules response missing 'id' field" "${resp}" ""
    fi

    resp=$(curl_json "${step}" "201" \
        -X POST \
        -H "Content-Type: application/json" \
        -H "X-Agentkeeper-Operator-Name: ${E2E_DEV_OPERATOR_NAME}" \
        -H "X-Agentkeeper-Operator-Email: ${E2E_DEV_OPERATOR_EMAIL}" \
        -d "{}" \
        "http://localhost:${E2E_PORT_DASHBOARD}/api/users/${out_client_id}/credentials")

    out_credential=$(echo "${resp}" | jq -r '.secret // empty')
    if [[ -z "${out_credential}" ]]; then
        step_fail "${step}" "credentials response missing 'secret' field" "${resp}" ""
    fi

    resp=$(curl_json "${step}" "201" \
        -X POST \
        -H "Content-Type: application/json" \
        -H "X-Agentkeeper-Operator-Name: ${E2E_DEV_OPERATOR_NAME}" \
        -H "X-Agentkeeper-Operator-Email: ${E2E_DEV_OPERATOR_EMAIL}" \
        -d "{}" \
        "http://localhost:${E2E_PORT_DASHBOARD}/api/users/${out_client_id}/api-keys")

    out_api_key_id=$(echo "${resp}" | jq -r '.id // empty')
    out_api_key=$(echo "${resp}" | jq -r '.key // empty')
    if [[ -z "${out_api_key_id}" || -z "${out_api_key}" ]]; then
        step_fail "${step}" "api-keys response missing 'id' or 'key' field" "${resp}" ""
    fi

    step_ok "${step}" "clientId=${out_client_id} pathRule=${path_pattern}"
}

do_onboard_payments() {
    onboard_agent "onboard-payments" "${PAYMENTS_DISPLAY_NAME}" "payments/*" \
        PAYMENTS_CLIENT_ID PAYMENTS_CREDENTIAL_SECRET PAYMENTS_API_KEY PAYMENTS_API_KEY_ID
}

do_onboard_reporting() {
    # denied-reporting (do_denied_reporting) reads reporting/* over the
    # already-open PAYMENTS_* MCP session (that is the point of the US2
    # authorization-boundary test — the payments-agent is denied), so the
    # reporting agent's credential/API key are onboard_agent write-only
    # outputs with no consumer here; capture them into function-local
    # throwaways instead of keeping them as dead globals.
    local _reporting_credential_secret _reporting_api_key _reporting_api_key_id
    onboard_agent "onboard-reporting" "${REPORTING_DISPLAY_NAME}" "reporting/*" \
        REPORTING_CLIENT_ID _reporting_credential_secret _reporting_api_key _reporting_api_key_id
}

# ── Step 5: mcp-open-payments ─────────────────────────────────────────────────

do_mcp_open_payments() {
    step_start "mcp-open-payments"
    if ! mcp_open "${PAYMENTS_API_KEY}" "${PAYMENTS_CREDENTIAL_SECRET}"; then
        step_fail "mcp-open-payments" "mcp_open failed" "" \
            "kubectl --context kind-${KIND_CLUSTER_NAME} -n ${KB_NAMESPACE} logs deploy/secret-broker"
    fi
    step_ok "mcp-open-payments" "session ready"
}

# assert_mcp_secret_read <step_name> <secret_path>
# Asserts isError=false and a non-empty base64-decodable value (never prints it).
assert_mcp_secret_read() {
    local step="$1"
    local secret_path="$2"

    step_start "${step}" "path=${secret_path}"

    if ! mcp_secret_get "${secret_path}"; then
        step_fail "${step}" "mcp_secret_get transport error" "" ""
    fi

    if [[ "${MCP_LAST_IS_ERROR}" == "true" ]]; then
        local hint=""
        if [[ "${MCP_LAST_ERROR}" == "secret_not_found" ]]; then
            hint="kubectl --context kind-${KIND_CLUSTER_NAME} -n ${KB_NAMESPACE} logs job/secret-seeder"
        fi
        step_fail "${step}" "isError=true error=${MCP_LAST_ERROR}" "" "${hint}"
    fi

    if [[ -z "${MCP_LAST_VALUE_B64}" ]]; then
        step_fail "${step}" "empty base64 value" "" ""
    fi

    local decoded
    if ! decoded=$(echo "${MCP_LAST_VALUE_B64}" | base64 -d 2>/dev/null); then
        step_fail "${step}" "base64 decode failed" "" ""
    fi

    if [[ -z "${decoded}" ]]; then
        step_fail "${step}" "decoded value is empty" "" ""
    fi

    step_ok "${step}" "size=${#decoded}"
}

# ── Steps 6–7: allowed MCP reads ──────────────────────────────────────────────

do_read_db_password() {
    assert_mcp_secret_read "read-db-password" "payments/db-password"
}

do_read_api_token() {
    assert_mcp_secret_read "read-api-token" "payments/api-token"
}

# ── Step 8: denied-reporting (expected-negative, narrated as PASS) ────────────

do_denied_reporting() {
    local secret_path="reporting/quarterly-report-key"

    step_start "denied-reporting" "path=${secret_path}"

    if ! mcp_secret_get "${secret_path}"; then
        step_fail "denied-reporting" "mcp_secret_get transport error" "" ""
    fi

    # Expected-negative: authorization boundary must hold — no secret value.
    if [[ "${MCP_LAST_IS_ERROR}" != "true" ]]; then
        step_fail "denied-reporting" \
            "authorization boundary violated: isError=false (secret may have leaked)" \
            "" ""
    fi

    if [[ -n "${MCP_LAST_VALUE_B64}" ]]; then
        step_fail "denied-reporting" \
            "authorization boundary violated: non-empty value returned" \
            "" ""
    fi

    if [[ "${MCP_LAST_ERROR}" != "authorization_denied" ]]; then
        step_fail "denied-reporting" \
            "expected authorization_denied, got error=${MCP_LAST_ERROR}" \
            "" ""
    fi

    step_ok "denied-reporting" "authorization_denied — expected"
}

# ── Step 9: audit-access-pair (Assertion A — FR-007 / FR-021) ─────────────────

do_audit_access_pair() {
    step_start "audit-access-pair" "actor_id=${PAYMENTS_CLIENT_ID}"

    local sel_a1='.source.service=="secret-broker" and .action=="secret.access" and .target.id=="payments/db-password" and .result.status=="success" and (.correlationId // "") != ""'
    local sel_a2='.source.service=="secret-broker" and .action=="secret.access" and .target.id=="payments/api-token" and .result.status=="success" and (.correlationId // "") != ""'
    local sel_a3='.source.service=="secret-broker" and .action=="secret.access.denied" and .target.id=="reporting/quarterly-report-key" and .result.status=="denied" and (.correlationId // "") != ""'

    local found_a1=0 found_a2=0 found_a3=0
    local corr_a1="" corr_a2="" corr_a3=""
    local deadline=$(( $(date +%s) + MCP_DEMO_AUDIT_POLL_S ))
    local body extra_query="actor_id=${PAYMENTS_CLIENT_ID}"

    while [[ $(date +%s) -lt ${deadline} ]]; do
        if ! mcp_demo_audit_fetch "${extra_query}"; then
            if [[ "${MCP_AUDIT_LAST_HTTP_STATUS}" == "502" ]]; then
                step_fail "audit-access-pair" \
                    "auditor unreachable through BFF (502 upstream_unavailable)" \
                    "${MCP_AUDIT_LAST_BODY}" \
                    "kubectl --context kind-${KIND_CLUSTER_NAME} -n ${KB_NAMESPACE} get pods -l app=client-auditor"
            fi
            step_fail "audit-access-pair" \
                "GET /api/audit/events failed (HTTP ${MCP_AUDIT_LAST_HTTP_STATUS:-?})" \
                "${MCP_AUDIT_LAST_BODY}" \
                "ensure dashboard port-forward is running (preflight step)"
        fi
        body="${MCP_AUDIT_LAST_BODY}"

        if [[ $(mcp_demo_audit_count "${sel_a1}") -gt 0 ]]; then
            found_a1=1
            corr_a1=$(mcp_demo_audit_first_corr "${sel_a1}")
        fi
        if [[ $(mcp_demo_audit_count "${sel_a2}") -gt 0 ]]; then
            found_a2=1
            corr_a2=$(mcp_demo_audit_first_corr "${sel_a2}")
        fi
        if [[ $(mcp_demo_audit_count "${sel_a3}") -gt 0 ]]; then
            found_a3=1
            corr_a3=$(mcp_demo_audit_first_corr "${sel_a3}")
        fi

        if [[ "${found_a1}" -eq 1 && "${found_a2}" -eq 1 && "${found_a3}" -eq 1 ]]; then
            break
        fi
        sleep 0.5
    done

    if [[ "${found_a1}" -ne 1 ]]; then
        step_fail "audit-access-pair" \
            "A1 not found (secret.access/success/payments/db-password)" \
            "${body}" ""
    fi
    if [[ "${found_a2}" -ne 1 ]]; then
        step_fail "audit-access-pair" \
            "A2 not found (secret.access/success/payments/api-token)" \
            "${body}" ""
    fi
    if [[ "${found_a3}" -ne 1 ]]; then
        step_fail "audit-access-pair" \
            "A3 not found (secret.access.denied/denied/reporting/quarterly-report-key)" \
            "${body}" ""
    fi

    step_ok "audit-access-pair" "A1=${corr_a1} A2=${corr_a2} A3=${corr_a3}"

    echo "${PROG}: → presenter: open the Dashboard Audit view and look for secret.access (payments/db-password, payments/api-token) and secret.access.denied (reporting/quarterly-report-key) for the payments-agent"
}

# ── Step 10: revoke-key ───────────────────────────────────────────────────────

do_revoke_key() {
    step_start "revoke-key" "clientId=${PAYMENTS_CLIENT_ID} keyId=${PAYMENTS_API_KEY_ID}"

    curl_json "revoke-key" "204" \
        -X DELETE \
        -H "X-Agentkeeper-Operator-Name: ${E2E_DEV_OPERATOR_NAME}" \
        -H "X-Agentkeeper-Operator-Email: ${E2E_DEV_OPERATOR_EMAIL}" \
        "http://localhost:${E2E_PORT_DASHBOARD}/api/users/${PAYMENTS_CLIENT_ID}/api-keys/${PAYMENTS_API_KEY_ID}" \
        >/dev/null

    step_ok "revoke-key" "204"
}

# ── Step 11: await-blocked (expected-negative, narrated as PASS) ──────────────

do_await_blocked() {
    local secret_path="payments/db-password"
    local read_timeout_s="${MCP_DEMO_AWAIT_BLOCKED_READ_TIMEOUT_S}"
    local start_s deadline elapsed blocked=false get_rc=0

    step_start "await-blocked" \
        "path=${secret_path} poll≤${MCP_DEMO_REVOKE_WAIT_S}s read-timeout=${read_timeout_s}s"
    start_s=$(date +%s)
    deadline=$(( start_s + MCP_DEMO_REVOKE_WAIT_S ))

    while [[ $(date +%s) -lt ${deadline} ]]; do
        get_rc=0
        mcp_secret_get "${secret_path}" "${read_timeout_s}" || get_rc=$?

        if [[ ${get_rc} -eq 2 ]]; then
            # Broker MCP session exited — distinct from a per-read timeout
            # below; retrying is pointless, fail immediately.
            step_fail "await-blocked" \
                "broker MCP session exited unexpectedly" "" \
                "kubectl --context kind-${KIND_CLUSTER_NAME} -n ${KB_NAMESPACE} logs deploy/secret-broker"
        fi

        if [[ ${get_rc} -eq 1 ]]; then
            # Per-read timeout under CPU-starved read/jq/kubectl: the session
            # is still alive, so keep polling until the OUTER
            # MCP_DEMO_REVOKE_WAIT_S deadline — a single slow read is not a
            # hard transport failure.
            continue
        fi

        if [[ "${MCP_LAST_IS_ERROR}" == "true" ]]; then
            if [[ -n "${MCP_LAST_VALUE_B64}" ]]; then
                step_fail "await-blocked" \
                    "revocation boundary violated: non-empty value with isError=true" \
                    "" ""
            fi
            if [[ "${MCP_LAST_ERROR}" == "identity_invalid" ]]; then
                blocked=true
                break
            fi
        elif [[ -n "${MCP_LAST_VALUE_B64}" ]]; then
            # Identity still valid until the revalidation loop runs — keep polling.
            sleep 0.5
            continue
        fi

        sleep 0.5
    done

    elapsed=$(( $(date +%s) - start_s ))

    if [[ "${blocked}" != "true" ]]; then
        step_fail "await-blocked" \
            "identity not blocked within ${MCP_DEMO_REVOKE_WAIT_S}s (expected identity_invalid; elapsed=${elapsed}s last_is_error=${MCP_LAST_IS_ERROR:-<none>} last_error=${MCP_LAST_ERROR:-<none>})" \
            "" \
            "confirm deploy/kustomize/e2e/mcp-demo sets identity.revalidation_interval: \"5s\""
    fi

    step_ok "await-blocked" "identity_invalid — expected, ~${elapsed}s"
}

# ── Step 12: mcp-close-payments ───────────────────────────────────────────────

do_mcp_close_payments() {
    step_start "mcp-close-payments"
    if ! mcp_close; then
        step_fail "mcp-close-payments" "mcp_close failed" "" ""
    fi
    step_ok "mcp-close-payments" "session closed"
}

# ── Step 13: audit-revocation-pair (Assertion B — FR-010 / FR-021) ────────────

do_audit_revocation_pair() {
    step_start "audit-revocation-pair" "keyId=${PAYMENTS_API_KEY_ID}"

    local sel_b1=".source.service==\"session-manager\" and .action==\"apikey.revoked\" and .target.type==\"api_key\" and .target.id==\"${PAYMENTS_API_KEY_ID}\" and .result.status==\"success\" and (.correlationId // \"\") != \"\""
    # Per audit-verification-contract.md, a revoked identity's blocked MCP call
    # short-circuits before any secret.access.* event, so mcp.identity.revoked
    # with result.status=="error" is the canonical (audit-contract-defined)
    # signal for the blocked state — not a specific broker function name.
    # mcp.identity.revoked events may omit correlationId — step_ok falls back
    # to the event id (FR-010).
    local sel_b2=".source.service==\"secret-broker\" and .action==\"mcp.identity.revoked\" and .actor.id==\"${PAYMENTS_CLIENT_ID}\" and .result.status==\"error\""

    local found_b1=0 found_b2=0
    local corr_b1="" corr_b2=""
    local deadline=$(( $(date +%s) + MCP_DEMO_AUDIT_POLL_S ))
    local body

    while [[ $(date +%s) -lt ${deadline} ]]; do
        if ! mcp_demo_audit_fetch ""; then
            if [[ "${MCP_AUDIT_LAST_HTTP_STATUS}" == "502" ]]; then
                step_fail "audit-revocation-pair" \
                    "auditor unreachable through BFF (502 upstream_unavailable)" \
                    "${MCP_AUDIT_LAST_BODY}" \
                    "kubectl --context kind-${KIND_CLUSTER_NAME} -n ${KB_NAMESPACE} get pods -l app=client-auditor"
            fi
            step_fail "audit-revocation-pair" \
                "GET /api/audit/events failed (HTTP ${MCP_AUDIT_LAST_HTTP_STATUS:-?})" \
                "${MCP_AUDIT_LAST_BODY}" \
                "ensure dashboard port-forward is running (preflight step)"
        fi
        body="${MCP_AUDIT_LAST_BODY}"

        if [[ $(mcp_demo_audit_count "${sel_b1}") -gt 0 ]]; then
            found_b1=1
            corr_b1=$(mcp_demo_audit_first_corr "${sel_b1}")
        fi
        if [[ $(mcp_demo_audit_count "${sel_b2}") -gt 0 ]]; then
            found_b2=1
            corr_b2=$(mcp_demo_audit_first_corr "${sel_b2}")
        fi

        if [[ "${found_b1}" -eq 1 && "${found_b2}" -eq 1 ]]; then
            break
        fi
        sleep 0.5
    done

    if [[ "${found_b1}" -ne 1 ]]; then
        step_fail "audit-revocation-pair" \
            "B1 not found (apikey.revoked/session-manager/target.id=${PAYMENTS_API_KEY_ID})" \
            "${body}" ""
    fi
    if [[ "${found_b2}" -ne 1 ]]; then
        step_fail "audit-revocation-pair" \
            "B2 not found (mcp.identity.revoked/secret-broker/actor_id=${PAYMENTS_CLIENT_ID})" \
            "${body}" ""
    fi
    if [[ -z "${corr_b1}" || -z "${corr_b2}" ]]; then
        step_fail "audit-revocation-pair" \
            "B1/B2 matched but missing correlation/event identifier" \
            "${body}" ""
    fi

    step_ok "audit-revocation-pair" "B1=${corr_b1} B2=${corr_b2}"

    echo "${PROG}: → presenter: open the Dashboard Audit view and look for apikey.revoked (session-manager) and mcp.identity.revoked (secret-broker) for the payments-agent"
}

# ── Main ──────────────────────────────────────────────────────────────────────

run_scenario() {
    PAYMENTS_CLIENT_ID=""
    PAYMENTS_CREDENTIAL_SECRET=""
    PAYMENTS_API_KEY=""
    PAYMENTS_API_KEY_ID=""
    REPORTING_CLIENT_ID=""

    do_preflight
    do_bring_up
    do_verify_seeds
    do_onboard_payments
    do_onboard_reporting
    do_mcp_open_payments
    do_read_db_password
    do_read_api_token
    do_denied_reporting
    do_audit_access_pair
    do_revoke_key
    do_await_blocked
    do_mcp_close_payments
    do_audit_revocation_pair
}

main() {
    local start_ms
    start_ms=$(date +%s%3N 2>/dev/null | grep -E '^[0-9]+$' || echo "$(date +%s)000")

    # Wrap the run in the overall wall-clock budget (Decision 8). `timeout` exits
    # 124 on expiry, matching the documented exit code.
    if [[ "${MCP_DEMO_TIMEOUT_S}" -gt 0 ]] && command -v timeout >/dev/null 2>&1; then
        if [[ -z "${_MCP_DEMO_UNDER_TIMEOUT:-}" ]]; then
            export _MCP_DEMO_UNDER_TIMEOUT=1
            exec timeout "${MCP_DEMO_TIMEOUT_S}" bash "${BASH_SOURCE[0]}" "$@"
        fi
    fi

    run_scenario

    local end_ms
    end_ms=$(date +%s%3N 2>/dev/null | grep -E '^[0-9]+$' || echo "$(date +%s)000")
    local elapsed_ms=$(( end_ms - start_ms ))
    echo "${PROG}: ✓ all steps complete (${elapsed_ms}ms)"
}

main "$@"
