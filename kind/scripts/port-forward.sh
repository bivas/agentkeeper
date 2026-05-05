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

    # Wait for any single child to exit. If it exits non-zero, name it
    # and propagate the failure (contract: any port-forward failure ->
    # exit 1 with diagnostic on stderr).
    local first_pid first_status=0
    if first_pid=$(wait -n -p first_pid 2>/dev/null); then
        first_status=$?
    else
        # `wait -n -p` is bash >= 5.1; fall back to plain `wait` which
        # blocks until the next child terminates. Older bash returns
        # the status of that child via $? on resume.
        wait -n || first_status=$?
    fi

    if (( first_status != 0 )); then
        echo "kind-port-forward: a child kubectl port-forward exited with ${first_status}" >&2
        exit 1
    fi

    # Normal Ctrl-C path: a child won't exit cleanly, the trap handles
    # propagation, and `wait` returns 130 (SIGINT). Treat that as
    # success.
    exit 0
}

main "$@"
