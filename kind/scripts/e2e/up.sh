#!/usr/bin/env bash
# kind/scripts/e2e/up.sh — make e2e-up orchestration (030-e2e-aggregation-overlay).
#
# File default: provider gate → kind-create → kind-build (+ dashboard-web)
# → kind-load → kubectl apply -k deploy/kustomize/e2e/file → wait.sh (frozen
# 6-step sequence) → dashboard readiness extension → done.
#
# OpenBao opt-in: cert-manager bootstrap → apply e2e/openbao overlay → wait
# for TLS certificates → openbao server → openbao-init → service readiness
# (without file-only secret-seeder) → dashboard readiness.
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../../.." && pwd)"

# Pinned (not :latest) for reproducibility — must match
# deploy/kustomize/openbao/base/statefulset.yaml and
# deploy/kustomize/openbao/base/init-job.yaml. NOTE: pinning the tag alone
# does NOT fix the COMPLETE_REVIEW.md gap-a `kind load` failure — see
# load_openbao_image() below for the actual root cause and fix (a
# kind/containerd multi-arch-manifest interaction, unrelated to tag mutability).
OPENBAO_IMAGE="${OPENBAO_IMAGE:-ghcr.io/openbao/openbao:2.5.5}"

# shellcheck source=e2e/lib.sh
source "${REPO_ROOT}/kind/scripts/e2e/lib.sh"
# shellcheck source=lib.sh
source "${REPO_ROOT}/kind/scripts/lib.sh"
# shellcheck source=diagnose.sh
source "${REPO_ROOT}/kind/scripts/diagnose.sh"

# wait_e2e_dashboard_readiness — T012 extension run AFTER the frozen
# kind/scripts/wait.sh sequence. Waits for dashboard-api and dashboard-web
# (nginx entrypoint) using the same rollout-status primitive as wait.sh's
# wait_for_pod. Does NOT modify wait.sh or its TOTAL_STEPS=6 constant.
wait_e2e_dashboard_readiness() {
    local context="kind-${KIND_CLUSTER_NAME}"
    local app resource

    for app in dashboard-api dashboard-web; do
        resource="deployment/${app}"
        echo "e2e-up: waiting for ${app}"
        if ! kubectl --context "${context}" -n "${KB_NAMESPACE}" \
                rollout status "${resource}" --timeout="${KIND_TIMEOUT}" \
                >/dev/null 2>&1; then
            diagnose_label "${app}"
            echo "e2e-up: ${resource} failed readiness within ${KIND_TIMEOUT}" >&2
            return 1
        fi
        echo "e2e-up: ${app} Ready"
    done
}

# wait_e2e_openbao_core_services mirrors wait.sh steps 1–5 without the
# file-only secret-seeder Job (data-model E2 note — openbao variant seeds via
# openbao-init KV writes instead).
wait_e2e_openbao_core_services() {
    local context="kind-${KIND_CLUSTER_NAME}"
    local item

    for item in \
        "statefulset/postgres" \
        "deployment/client-admin" \
        "deployment/session-manager" \
        "deployment/secret-broker" \
        "deployment/client-auditor"; do
        echo "e2e-up: waiting for ${item}"
        if ! kubectl --context "${context}" -n "${KB_NAMESPACE}" \
                rollout status "${item}" --timeout="${KIND_TIMEOUT}" \
                >/dev/null 2>&1; then
            diagnose_label "${item#*/}"
            echo "e2e-up: ${item} failed readiness within ${KIND_TIMEOUT}" >&2
            return 1
        fi
        echo "e2e-up: ${item#*/} Ready"
    done
}

build_dashboard_web() {
    echo "e2e-up: building dashboard-web:latest"
    docker build -t dashboard-web:latest \
        -f "${REPO_ROOT}/web/dashboard/Dockerfile" \
        "${REPO_ROOT}/web/dashboard"
}

load_dashboard_web() {
    echo "e2e-up: loading dashboard-web:latest into ${KIND_CLUSTER_NAME}"
    kind load docker-image dashboard-web:latest --name "${KIND_CLUSTER_NAME}"
}

load_openbao_image() {
    echo "e2e-up: loading ${OPENBAO_IMAGE} into ${KIND_CLUSTER_NAME}"
    if ! docker image inspect "${OPENBAO_IMAGE}" >/dev/null 2>&1; then
        echo "e2e-up: pulling ${OPENBAO_IMAGE}"
        docker pull "${OPENBAO_IMAGE}"
    fi

    # `kind load docker-image` runs `docker save <image> | ctr images import
    # --all-platforms` inside the node. For a registry-pulled multi-arch
    # manifest-list image (ghcr.io/openbao/openbao is amd64+arm64+arm+ppc64le+
    # riscv64+s390x), the local docker/containerd image store only ever holds
    # blobs for the host's native platform — `docker save` still emits the
    # full manifest list, so `ctr --all-platforms` then fails with
    # "content digest ... not found" for every non-native platform manifest.
    # This reproduces byte-for-byte even with a pinned tag (verified: pinning
    # off `:latest` alone did NOT fix COMPLETE_REVIEW.md gap a — the digest in
    # the original failure log is the image's amd64 manifest digest, present
    # in this exact pinned image's manifest list too). It is a known
    # kind/containerd-image-store interaction (kubernetes-sigs/kind#3795,
    # #4066), not specific to this image. Work around it by saving+loading a
    # single-platform archive instead of the multi-arch `docker-image` path.
    local host_arch platform tarfile
    host_arch="$(docker info --format '{{.Architecture}}' 2>/dev/null || uname -m)"
    case "${host_arch}" in
        aarch64|arm64) platform="linux/arm64" ;;
        x86_64|amd64) platform="linux/amd64" ;;
        *)
            echo "e2e-up: unsupported host architecture '${host_arch}' for OpenBao image load" >&2
            exit 1
            ;;
    esac

    tarfile="$(mktemp -t openbao-image.XXXXXX.tar)"
    # A plain trailing `rm -f` is never reached if `docker save`/`kind load`
    # fails under `set -euo pipefail`, leaking the (potentially large)
    # archive in the temp dir on every failed run/retry. A `trap ... RETURN`
    # looks like the fix but ISN'T: bash's RETURN trap is not scoped to this
    # function — it also fires when this function's *caller* (and every
    # enclosing caller still on the stack when the trap was armed) later
    # returns, by which point `${tarfile}` is out of scope, aborting the
    # whole script with "tarfile: unbound variable" under `set -u` the first
    # time a full successful run lets `e2e_up_openbao` return normally
    # (hit live re-verifying COMPLETE_REVIEW.md gap a). Use an explicit
    # `rm -f` on every return path instead.
    if ! docker save --platform "${platform}" "${OPENBAO_IMAGE}" -o "${tarfile}"; then
        rm -f "${tarfile}"
        return 1
    fi
    if ! kind load image-archive "${tarfile}" --name "${KIND_CLUSTER_NAME}"; then
        rm -f "${tarfile}"
        return 1
    fi
    rm -f "${tarfile}"
}

e2e_up_file() {
    local overlay="${REPO_ROOT}/deploy/kustomize/e2e/file"
    local make_vars=(
        "KIND_CLUSTER_NAME=${KIND_CLUSTER_NAME}"
        "KIND_CLUSTER_CONFIG=${KIND_CLUSTER_CONFIG:-kind/cluster.yaml}"
        "KB_NAMESPACE=${KB_NAMESPACE}"
        "PROVIDER=file"
        "KIND_TIMEOUT=${KIND_TIMEOUT}"
        "KIND_PORT_BROKER=${KIND_PORT_BROKER:-8080}"
        "KIND_PORT_ADMIN=${KIND_PORT_ADMIN:-8081}"
        "KIND_PORT_SESSION=${KIND_PORT_SESSION:-8082}"
        "KIND_PORT_AUDITOR=${KIND_PORT_AUDITOR:-8088}"
    )

    echo "e2e-up: ▶ kind-create"
    make -C "${REPO_ROOT}" "${make_vars[@]}" kind-create
    echo "e2e-up: ✓ kind-create"

    echo "e2e-up: ▶ kind-build"
    make -C "${REPO_ROOT}" "${make_vars[@]}" kind-build
    build_dashboard_web
    echo "e2e-up: ✓ kind-build"

    echo "e2e-up: ▶ kind-load"
    make -C "${REPO_ROOT}" "${make_vars[@]}" kind-load
    load_dashboard_web
    echo "e2e-up: ✓ kind-load"

    if [[ ! -d "${overlay}" ]]; then
        echo "e2e-up: missing aggregation overlay at ${overlay}" >&2
        exit 2
    fi

    ensure_namespace
    echo "e2e-up: ▶ kubectl apply -k deploy/kustomize/e2e/file"
    local rc=0
    kubectl --context "kind-${KIND_CLUSTER_NAME}" \
        apply -k "${overlay}" || rc=$?
    if [[ ${rc} -ne 0 ]]; then
        echo "e2e-up: kubectl apply -k failed (exit ${rc})" >&2
        exit "${rc}"
    fi
    echo "e2e-up: ✓ kubectl apply"

    echo "e2e-up: ▶ kind-wait"
    bash "${REPO_ROOT}/kind/scripts/wait.sh"
    echo "e2e-up: ✓ kind-wait"

    echo "e2e-up: ▶ dashboard-readiness"
    wait_e2e_dashboard_readiness
    echo "e2e-up: ✓ dashboard-readiness"

    echo "e2e-up: complete (PROVIDER=file)"
}

e2e_up_openbao() {
    local overlay="${REPO_ROOT}/deploy/kustomize/e2e/openbao"
    local make_vars=(
        "KIND_CLUSTER_NAME=${KIND_CLUSTER_NAME}"
        "KIND_CLUSTER_CONFIG=${KIND_CLUSTER_CONFIG:-kind/cluster.yaml}"
        "KB_NAMESPACE=${KB_NAMESPACE}"
        "PROVIDER=openbao"
        "KIND_TIMEOUT=${KIND_TIMEOUT}"
        "CERT_MANAGER_VERSION=${CERT_MANAGER_VERSION:-v1.13.5}"
        "KIND_PORT_BROKER=${KIND_PORT_BROKER:-8080}"
        "KIND_PORT_ADMIN=${KIND_PORT_ADMIN:-8081}"
        "KIND_PORT_SESSION=${KIND_PORT_SESSION:-8082}"
        "KIND_PORT_AUDITOR=${KIND_PORT_AUDITOR:-8088}"
    )

    echo "e2e-up: ▶ kind-create"
    make -C "${REPO_ROOT}" "${make_vars[@]}" kind-create
    echo "e2e-up: ✓ kind-create"

    echo "e2e-up: ▶ kind-build"
    make -C "${REPO_ROOT}" "${make_vars[@]}" kind-build
    build_dashboard_web
    echo "e2e-up: ✓ kind-build"

    echo "e2e-up: ▶ kind-load"
    make -C "${REPO_ROOT}" "${make_vars[@]}" kind-load
    load_dashboard_web
    load_openbao_image
    echo "e2e-up: ✓ kind-load"

    if [[ ! -d "${overlay}" ]]; then
        echo "e2e-up: missing aggregation overlay at ${overlay}" >&2
        exit 2
    fi

    ensure_namespace

    echo "e2e-up: ▶ openbao-bootstrap"
    bash "${REPO_ROOT}/kind/scripts/e2e/openbao-bootstrap.sh" install
    echo "e2e-up: ✓ openbao-bootstrap"

    echo "e2e-up: ▶ kubectl apply -k deploy/kustomize/e2e/openbao"
    local rc=0
    kubectl --context "kind-${KIND_CLUSTER_NAME}" \
        apply -k "${overlay}" || rc=$?
    if [[ ${rc} -ne 0 ]]; then
        echo "e2e-up: kubectl apply -k failed (exit ${rc})" >&2
        exit "${rc}"
    fi
    echo "e2e-up: ✓ kubectl apply"

    echo "e2e-up: ▶ certificate-readiness"
    bash "${REPO_ROOT}/kind/scripts/e2e/openbao-bootstrap.sh" wait-certs
    echo "e2e-up: ✓ certificate-readiness"

    local context="kind-${KIND_CLUSTER_NAME}"
    echo "e2e-up: ▶ openbao-server-readiness"
    if ! kubectl --context "${context}" -n "${KB_NAMESPACE}" \
            rollout status statefulset/openbao --timeout="${KIND_TIMEOUT}" \
            >/dev/null 2>&1; then
        diagnose_label "openbao"
        echo "e2e-up: statefulset/openbao failed readiness within ${KIND_TIMEOUT}" >&2
        exit 1
    fi
    echo "e2e-up: ✓ openbao-server-readiness"

    echo "e2e-up: ▶ openbao-init"
    if ! kubectl --context "${context}" -n "${KB_NAMESPACE}" \
            wait --for=condition=Complete \
            "job/openbao-init" --timeout="${KIND_TIMEOUT}"; then
        echo "e2e-up: job/openbao-init failed to Complete within ${KIND_TIMEOUT}" >&2
        exit 1
    fi
    echo "e2e-up: ✓ openbao-init"

    echo "e2e-up: ▶ core-service-readiness"
    wait_e2e_openbao_core_services
    echo "e2e-up: ✓ core-service-readiness"

    echo "e2e-up: ▶ dashboard-readiness"
    wait_e2e_dashboard_readiness
    echo "e2e-up: ✓ dashboard-readiness"

    echo "e2e-up: complete (PROVIDER=openbao)"
}

main() {
    assert_e2e_provider

    case "${PROVIDER}" in
        file)
            e2e_up_file
            ;;
        openbao)
            e2e_up_openbao
            ;;
    esac
}

main "$@"
