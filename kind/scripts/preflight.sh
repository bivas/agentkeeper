#!/usr/bin/env bash
# kind/scripts/preflight.sh — verifies host tooling before any
# kind-* target mutates state.
#
# Required versions (per make-target-contract.md Global preconditions):
#   docker  >= 20.10
#   kind    >= 0.20
#   kubectl >= 1.29
#   bash    >= 4
#   make    (any GNU make)
#
# Exit codes:
#   0    all checks pass
#   1    a tool is reachable but below the required version
#   127  a tool is missing
set -euo pipefail

# shellcheck source=lib.sh
source "$(dirname "${BASH_SOURCE[0]}")/lib.sh"

# version_at_least <have> <want> -> 0 if `have` >= `want` (semver-ish
# dot-separated). Trims leading 'v' and discards extra components.
version_at_least() {
    local have="${1#v}"
    local want="${2#v}"
    # Take only major.minor.patch portion.
    have="${have%%[!0-9.]*}"
    want="${want%%[!0-9.]*}"
    awk -v h="${have}" -v w="${want}" '
        BEGIN {
            n = split(h, hp, ".");
            split(w, wp, ".");
            for (i = 1; i <= 3; i++) {
                hv = (i in hp) ? hp[i] : 0;
                wv = (i in wp) ? wp[i] : 0;
                if (hv + 0 > wv + 0) { print "ge"; exit }
                if (hv + 0 < wv + 0) { print "lt"; exit }
            }
            print "ge";
        }
    '
}

check_docker() {
    require_cmd docker
    if ! docker info >/dev/null 2>&1; then
        echo "kind: docker daemon not reachable (docker info failed)" >&2
        exit 1
    fi
    local ver
    ver=$(docker version --format '{{.Server.Version}}' 2>/dev/null || true)
    if [[ -z "${ver}" ]]; then
        echo "kind: cannot determine docker server version" >&2
        exit 1
    fi
    if [[ "$(version_at_least "${ver}" "20.10")" != "ge" ]]; then
        echo "kind: docker engine ${ver} is below the required 20.10" >&2
        exit 1
    fi
}

check_kind() {
    require_cmd kind
    local ver
    ver=$(kind version 2>/dev/null | awk '{print $2}' || true)
    if [[ -z "${ver}" ]]; then
        echo "kind: cannot determine kind version" >&2
        exit 1
    fi
    if [[ "$(version_at_least "${ver}" "0.20.0")" != "ge" ]]; then
        echo "kind: kind ${ver} is below the required 0.20" >&2
        exit 1
    fi
}

check_kubectl() {
    require_cmd kubectl
    local ver
    ver=$(kubectl version --client -o json 2>/dev/null | awk -F'"' '/gitVersion/{print $4; exit}' || true)
    if [[ -z "${ver}" ]]; then
        # Fallback to plain --client output for older kubectl builds.
        ver=$(kubectl version --client 2>/dev/null | awk -F'GitVersion:"' '/GitVersion/{print $2}' | awk -F'"' '{print $1; exit}' || true)
    fi
    if [[ -z "${ver}" ]]; then
        echo "kind: cannot determine kubectl version" >&2
        exit 1
    fi
    if [[ "$(version_at_least "${ver}" "1.29.0")" != "ge" ]]; then
        echo "kind: kubectl ${ver} is below the required 1.29" >&2
        exit 1
    fi
}

check_bash() {
    if (( BASH_VERSINFO[0] < 4 )); then
        echo "kind: bash ${BASH_VERSION} is below the required 4" >&2
        exit 1
    fi
}

check_make() {
    require_cmd make
}

check_jq() {
    if ! command -v jq >/dev/null 2>&1; then
        echo "kind: required tool 'jq' not on PATH" >&2
        echo "      install: brew install jq  (macOS)" >&2
        echo "               apt-get install jq  (Debian/Ubuntu)" >&2
        echo "               dnf install jq  (Fedora/RHEL)" >&2
        exit 127
    fi
}

check_curl() {
    require_cmd curl
}

main() {
    check_bash
    check_make
    check_docker
    check_kind
    check_kubectl
    check_jq
    check_curl
}

main "$@"
