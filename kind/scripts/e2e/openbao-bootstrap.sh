#!/usr/bin/env bash
# kind/scripts/e2e/openbao-bootstrap.sh — cert-manager install + ClusterIssuer
# for the OpenBao e2e variant (030-e2e-aggregation-overlay, T030).
#
# Usage:
#   bash kind/scripts/e2e/openbao-bootstrap.sh install
#   bash kind/scripts/e2e/openbao-bootstrap.sh wait-certs
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../../.." && pwd)"
: "${KIND_CLUSTER_NAME:=agentkeeper}"
: "${KB_NAMESPACE:=agentkeeper}"
: "${KIND_TIMEOUT:=5m}"
: "${CERT_MANAGER_VERSION:=v1.13.5}"

KUBE_CONTEXT="kind-${KIND_CLUSTER_NAME}"
CLUSTERISSUER="${REPO_ROOT}/deploy/kustomize/e2e/openbao/clusterissuer.yaml"

log() { echo "openbao-bootstrap: $*"; }

cert_manager_ready() {
    kubectl --context "${KUBE_CONTEXT}" get crd certificates.cert-manager.io >/dev/null 2>&1
}

install_cert_manager() {
    if cert_manager_ready; then
        log "cert-manager CRDs already present"
        return 0
    fi
    log "installing cert-manager ${CERT_MANAGER_VERSION}"
    kubectl --context "${KUBE_CONTEXT}" apply -f \
        "https://github.com/cert-manager/cert-manager/releases/download/${CERT_MANAGER_VERSION}/cert-manager.yaml"
}

wait_cert_manager() {
    log "waiting for cert-manager deployments"
    kubectl --context "${KUBE_CONTEXT}" -n cert-manager wait \
        --for=condition=Available deployment/cert-manager \
        --timeout="${KIND_TIMEOUT}"
    kubectl --context "${KUBE_CONTEXT}" -n cert-manager wait \
        --for=condition=Available deployment/cert-manager-webhook \
        --timeout="${KIND_TIMEOUT}"
    kubectl --context "${KUBE_CONTEXT}" -n cert-manager wait \
        --for=condition=Available deployment/cert-manager-cainjector \
        --timeout="${KIND_TIMEOUT}"
}

apply_clusterissuer() {
    if [[ ! -f "${CLUSTERISSUER}" ]]; then
        echo "openbao-bootstrap: missing ClusterIssuer manifest at ${CLUSTERISSUER}" >&2
        exit 2
    fi
    log "applying agentkeeper-ca ClusterIssuer"
    kubectl --context "${KUBE_CONTEXT}" apply -f "${CLUSTERISSUER}"
}

wait_e2e_certificates() {
    local cert
    for cert in broker-jwt-signing-key broker-openbao-client openbao-server; do
        log "waiting for certificate/${cert} Ready"
        kubectl --context "${KUBE_CONTEXT}" -n "${KB_NAMESPACE}" wait \
            --for=condition=Ready \
            "certificate/${cert}" \
            --timeout="${KIND_TIMEOUT}"
    done
}

cmd_install() {
    install_cert_manager
    wait_cert_manager
    apply_clusterissuer
    log "cert-manager + ClusterIssuer ready"
}

cmd_wait_certs() {
    wait_e2e_certificates
    log "all e2e OpenBao certificates Ready"
}

main() {
    local subcmd="${1:-install}"
    case "${subcmd}" in
        install)
            cmd_install
            ;;
        wait-certs)
            cmd_wait_certs
            ;;
        *)
            echo "openbao-bootstrap: unknown subcommand '${subcmd}' (accepted: install, wait-certs)" >&2
            exit 64
            ;;
    esac
}

main "$@"
