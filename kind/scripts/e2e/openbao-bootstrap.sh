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
CA_CERTIFICATE="${REPO_ROOT}/deploy/kustomize/e2e/openbao-ca-bootstrap/ca-certificate.yaml"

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

apply_with_webhook_retry() {
    # `deployment condition=Available` (wait_cert_manager, above) only means
    # the webhook Pod is running — it does NOT mean cainjector has finished
    # propagating the webhook's serving CA bundle into the Mutating/
    # ValidatingWebhookConfiguration, nor that the webhook process has
    # loaded it. Applying any cert-manager custom resource in that window
    # fails with "x509: certificate signed by unknown authority" calling
    # `cert-manager-webhook.cert-manager.svc`. This is a well-known
    # cert-manager/kind timing gap (self-resolves within seconds), not a
    # sleep-based wait we control directly — so poll with bounded retries
    # instead of a fixed pre-delay (discovered live-verifying
    # COMPLETE_REVIEW.md gap a; consistent with the poll-don't-sleep
    # pattern used for gap b's NetworkPolicy readiness).
    # NOTE: deliberately no `trap ... RETURN` here — a RETURN trap set inside
    # a bash function is NOT scoped to that function; it keeps firing on
    # every subsequent function return for the rest of the script (until
    # overridden), so it would reference this function's already-out-of-scope
    # local `err_file` the next time *any* other function returns, aborting
    # under `set -u` ("err_file: unbound variable" — hit live re-verifying
    # COMPLETE_REVIEW.md gap a). Clean up explicitly on every return path
    # instead.
    local desc="$1" file="$2" attempt=1 max_attempts=10 delay=3
    local err_file
    err_file="$(mktemp -t openbao-bootstrap-apply-err.XXXXXX)"
    while true; do
        if kubectl --context "${KUBE_CONTEXT}" apply -f "${file}" 2>"${err_file}"; then
            rm -f "${err_file}"
            return 0
        fi
        local err
        err="$(cat "${err_file}")"
        if [[ "${attempt}" -ge "${max_attempts}" ]] || ! grep -q "cert-manager-webhook" <<<"${err}"; then
            echo "${err}" >&2
            echo "openbao-bootstrap: applying ${desc} failed after ${attempt} attempt(s)" >&2
            rm -f "${err_file}"
            return 1
        fi
        log "applying ${desc}: cert-manager webhook not ready yet (attempt ${attempt}/${max_attempts}), retrying in ${delay}s"
        sleep "${delay}"
        attempt=$((attempt + 1))
    done
}

apply_clusterissuer() {
    if [[ ! -f "${CLUSTERISSUER}" ]]; then
        echo "openbao-bootstrap: missing ClusterIssuer manifest at ${CLUSTERISSUER}" >&2
        exit 2
    fi
    if [[ ! -f "${CA_CERTIFICATE}" ]]; then
        echo "openbao-bootstrap: missing root CA Certificate manifest at ${CA_CERTIFICATE}" >&2
        exit 2
    fi
    # Stage 1: the bootstrap selfSigned ClusterIssuer + the real ca-type
    # ClusterIssuer (the latter stays NotReady until its Secret exists).
    log "applying agentkeeper-ca-bootstrap + agentkeeper-ca ClusterIssuers"
    apply_with_webhook_retry "agentkeeper-ca-bootstrap + agentkeeper-ca ClusterIssuers" "${CLUSTERISSUER}"
    # Stage 2: mint the shared root CA certificate via the bootstrap issuer.
    # Applied directly (not part of the e2e/openbao Kustomization) so it
    # lands in the `cert-manager` namespace — see ca-certificate.yaml.
    log "applying agentkeeper-ca root CA certificate"
    apply_with_webhook_retry "agentkeeper-ca root CA certificate" "${CA_CERTIFICATE}"
    log "waiting for certificate/agentkeeper-ca (cert-manager ns) Ready"
    kubectl --context "${KUBE_CONTEXT}" -n cert-manager wait \
        --for=condition=Ready \
        certificate/agentkeeper-ca \
        --timeout="${KIND_TIMEOUT}"
    # Stage 3: now that the Secret exists, the real ClusterIssuer can become
    # Ready — every workload Certificate that references it shares this CA.
    log "waiting for clusterissuer/agentkeeper-ca Ready"
    kubectl --context "${KUBE_CONTEXT}" wait \
        --for=condition=Ready \
        clusterissuer/agentkeeper-ca \
        --timeout="${KIND_TIMEOUT}"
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
