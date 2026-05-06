#!/usr/bin/env bash
# kind/scripts/port-forward.sh — foreground supervisor for four
# parallel `kubectl port-forward` children.
#
# Contract (make-target-contract.md §kind-port-forward):
#   * One forward per service:
#       secret-broker  : ${KIND_PORT_BROKER:-8080}  -> svc/secret-broker:8080
#       client-admin   : ${KIND_PORT_ADMIN:-8081}   -> svc/client-admin:8081
#       session-manager: ${KIND_PORT_SESSION:-8082} -> svc/session-manager:8082
#       client-auditor : ${KIND_PORT_AUDITOR:-8088} -> svc/client-auditor:8088
#   * Foreground process — exits 0 only on clean SIGINT/SIGTERM.
#   * SIGINT (Ctrl-C) MUST kill the entire process group: no orphan
#     port-forward children left bound to host ports (R10).
#   * Per-forward progress line on stdout
#     `kind-port-forward: <svc> :<host_port> -> <ns>/<svc>:<svc_port>`
#     before each kubectl invocation so the contract is observable.
#   * Failure of any single child causes the supervisor to tear down
#     the rest and exit non-zero, naming the failed pair on stderr.
set -euo pipefail

# shellcheck source=lib.sh
source "$(dirname "${BASH_SOURCE[0]}")/lib.sh"

: "${KIND_PORT_BROKER:=8080}"
: "${KIND_PORT_ADMIN:=8081}"
: "${KIND_PORT_SESSION:=8082}"
: "${KIND_PORT_AUDITOR:=8088}"

CONTEXT="kind-${KIND_CLUSTER_NAME}"

# child PIDs collected here so the trap can reap them in one loop.
PIDS=()

# cleanup is the SIGINT/SIGTERM/EXIT handler. Sends TERM to every
# child PID we know about, then INT, then waits. Suppresses errors
# so a partially-failed teardown still exits cleanly.
cleanup() {
    local pid
    for pid in "${PIDS[@]}"; do
        if kill -0 "${pid}" 2>/dev/null; then
            kill -TERM "${pid}" 2>/dev/null || true
        fi
    done
    sleep 0.3
    for pid in "${PIDS[@]}"; do
        if kill -0 "${pid}" 2>/dev/null; then
            kill -KILL "${pid}" 2>/dev/null || true
        fi
    done
    wait 2>/dev/null || true
}

trap cleanup INT TERM EXIT

start_forward() {
    local svc="$1"
    local host_port="$2"
    local svc_port="$3"
    echo "kind-port-forward: ${svc} :${host_port} -> ${KB_NAMESPACE}/${svc}:${svc_port}"
    kubectl --context "${CONTEXT}" -n "${KB_NAMESPACE}" \
        port-forward "svc/${svc}" "${host_port}:${svc_port}" \
        --address=127.0.0.1 \
        >/dev/null 2>&1 &
    PIDS+=("$!")
}

main() {
    start_forward secret-broker   "${KIND_PORT_BROKER}"  8080
    start_forward client-admin    "${KIND_PORT_ADMIN}"   8081
    start_forward session-manager "${KIND_PORT_SESSION}" 8082
    start_forward client-auditor  "${KIND_PORT_AUDITOR}" 8088

    # Block until any single child exits, then propagate.
    # IMPORTANT: `wait -n` MUST run in the current shell — wrapping it
    # inside `$(...)` runs it in a subshell that has no children of its
    # own, so wait returns immediately with status 0 and the supervisor
    # exits before any port-forward has bound (Phase 8 / T113
    # carry-forward fix #4 — this caused US-1 to fail the /healthz
    # port-forward step within ~3s).
    #
    # `wait -n` (bash >= 4.3) blocks until the next child completes and
    # returns that child's exit status. SIGINT/SIGTERM interrupts wait
    # and yields status >= 128, in which case the trap above has
    # already torn the children down; we exit 0 (the documented clean
    # Ctrl-C path). Any other early exit by a port-forward child is a
    # failure per the file-level contract.
    local first_status=0
    wait -n || first_status=$?

    if (( first_status >= 128 )); then
        exit 0
    fi

    echo "kind-port-forward: a child kubectl port-forward exited with status ${first_status}" >&2
    exit 1
}

main "$@"
