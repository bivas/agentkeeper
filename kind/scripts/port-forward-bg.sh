#!/usr/bin/env bash
# kind/scripts/port-forward-bg.sh — background variant of the port-forward
# supervisor.  Forks four `kubectl port-forward` children, records their PIDs
# in .cache/kind/port-forward/pids, polls /healthz on each port, and returns
# control to the caller once all four are ready.
#
# Contract (make-targets-delta.md §kind-port-forward-bg):
#   * Refuses to start if .cache/kind/port-forward/pids already exists
#     (double-start guard → exit 1, points at kind-port-forward-stop).
#   * Refuses to start if any of the four host ports is already bound
#     (port collision → exit 1, names the conflicting port).
#   * Creates .cache/kind/port-forward/{pids,logs/}.
#   * Forks one `kubectl port-forward` child per service; per-child
#     stdout+stderr redirected to .cache/kind/port-forward/logs/<svc>.log.
#   * Records each child PID in .cache/kind/port-forward/pids.
#   * Polls each /healthz at 250 ms intervals for up to 10 s.
#   * On full readiness exits 0 with a summary line on stdout.
#   * On any failure kills started children, removes bookkeeping dir, exits 1.
set -euo pipefail

# shellcheck source=lib.sh
source "$(dirname "${BASH_SOURCE[0]}")/lib.sh"

: "${KIND_PORT_BROKER:=8080}"
: "${KIND_PORT_ADMIN:=8081}"
: "${KIND_PORT_SESSION:=8082}"
: "${KIND_PORT_AUDITOR:=8088}"

CONTEXT="kind-${KIND_CLUSTER_NAME}"

# Bookkeeping paths per-cluster so different clusters can coexist (mirroring
# .cache/tools/ convention from plan.md R4).
CACHE_DIR=".cache/kind/port-forward/${KIND_CLUSTER_NAME}"
PIDS_FILE="${CACHE_DIR}/pids"
LOGS_DIR="${CACHE_DIR}/logs"

STARTED_PIDS=()

# cleanup_on_failure kills any already-started children and removes the
# bookkeeping directory.  Called only when bg startup fails.
cleanup_on_failure() {
    local pid
    for pid in "${STARTED_PIDS[@]:-}"; do
        kill -TERM "${pid}" 2>/dev/null || true
    done
    sleep 0.3
    for pid in "${STARTED_PIDS[@]:-}"; do
        kill -KILL "${pid}" 2>/dev/null || true
    done
    rm -rf "${CACHE_DIR}"
}

# check_port_free exits 2 (with a diagnostic on stderr) if host port $1
# is already bound.  The TCP probe runs in a sub-process so fd 6 is never
# opened in the outer shell — no cleanup needed here.
check_port_free() {
    local port="$1"
    if bash -c "exec 6<>/dev/tcp/127.0.0.1/${port}" 2>/dev/null; then
        echo "kind-port-forward-bg: port ${port} is already bound — free it before starting" >&2
        echo "kind-port-forward-bg: ERROR: port collision on ${port}" >&2
        exit 2
    fi
}

# fork_forward starts a single `kubectl port-forward` child in the background,
# redirecting output to the per-service log file.  Appends PID to STARTED_PIDS
# and to the pids file.
fork_forward() {
    local svc="$1"
    local host_port="$2"
    local svc_port="$3"
    echo "kind-port-forward-bg: ▶ ${svc} :${host_port} -> ${KB_NAMESPACE}/${svc}:${svc_port}"
    kubectl --context "${CONTEXT}" -n "${KB_NAMESPACE}" \
        port-forward "svc/${svc}" "${host_port}:${svc_port}" \
        --address=127.0.0.1 \
        >"${LOGS_DIR}/${svc}.log" 2>&1 &
    local pid="$!"
    STARTED_PIDS+=("${pid}")
    echo "${pid}" >> "${PIDS_FILE}"
}

# poll_healthz waits up to 10 s for a single port's /healthz to return 2xx.
poll_healthz() {
    local port="$1"
    local deadline=$(( SECONDS + 10 ))
    while (( SECONDS < deadline )); do
        if curl -sf --max-time 1 "http://localhost:${port}/healthz" >/dev/null 2>&1; then
            return 0
        fi
        sleep 0.25
    done
    echo "kind-port-forward-bg: /healthz timeout on :${port} — check ${LOGS_DIR}/" >&2
    return 1
}

main() {
    # Double-start guard.
    if [[ -f "${PIDS_FILE}" ]]; then
        echo "kind-port-forward-bg: already running (${PIDS_FILE} exists)" >&2
        echo "kind-port-forward-bg: run 'make kind-port-forward-stop' first" >&2
        exit 2
    fi

    # Port-collision guard (four independent checks).
    check_port_free "${KIND_PORT_BROKER}"
    check_port_free "${KIND_PORT_ADMIN}"
    check_port_free "${KIND_PORT_SESSION}"
    check_port_free "${KIND_PORT_AUDITOR}"

    # Create bookkeeping directories.
    mkdir -p "${LOGS_DIR}"
    : > "${PIDS_FILE}"

    # Register cleanup trap so a script error after mkdir still cleans up.
    trap cleanup_on_failure ERR

    # Fork the four port-forward children.
    fork_forward secret-broker   "${KIND_PORT_BROKER}"  8080
    fork_forward client-admin    "${KIND_PORT_ADMIN}"   8081
    fork_forward session-manager "${KIND_PORT_SESSION}" 8082
    fork_forward client-auditor  "${KIND_PORT_AUDITOR}" 8088

    # Poll each /healthz until ready.
    poll_healthz "${KIND_PORT_BROKER}"  || { cleanup_on_failure; exit 1; }
    poll_healthz "${KIND_PORT_ADMIN}"   || { cleanup_on_failure; exit 1; }
    poll_healthz "${KIND_PORT_SESSION}" || { cleanup_on_failure; exit 1; }
    poll_healthz "${KIND_PORT_AUDITOR}" || { cleanup_on_failure; exit 1; }

    # Disarm cleanup trap — everything succeeded.
    trap - ERR

    local pids_list
    pids_list="$(paste -sd',' "${PIDS_FILE}")"
    echo "kind-port-forward-bg: ✓ all four /healthz returned 2xx (PIDs: ${pids_list})"
}

main "$@"
