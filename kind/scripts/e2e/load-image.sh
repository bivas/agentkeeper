#!/usr/bin/env bash
# kind/scripts/e2e/load-image.sh — load a multi-arch manifest-list image into a
# kind cluster via single-platform docker save + kind load image-archive.
#
# Usage: load-image.sh <image-ref> <kind-cluster-name>
#
# `kind load docker-image` runs `docker save <image> | ctr images import
# --all-platforms` inside the node. For a registry-pulled multi-arch
# manifest-list image, the local docker/containerd image store only ever holds
# blobs for the host's native platform — `docker save` still emits the full
# manifest list, so `ctr --all-platforms` then fails with "content digest ...
# not found" for every non-native platform manifest. This is a known
# kind/containerd-image-store interaction (kubernetes-sigs/kind#3795, #4066),
# not specific to any one image. Work around it by saving+loading a
# single-platform archive instead of the multi-arch `docker-image` path.
#
# Optional env: LOG_PREFIX (default: load-image) — prefix for status lines.
set -euo pipefail

if [[ $# -lt 2 ]]; then
    echo "usage: load-image.sh <image-ref> <kind-cluster-name>" >&2
    exit 2
fi

IMAGE_REF="$1"
CLUSTER_NAME="$2"
LOG_PREFIX="${LOG_PREFIX:-load-image}"

echo "${LOG_PREFIX}: loading ${IMAGE_REF} into ${CLUSTER_NAME}"
if ! docker image inspect "${IMAGE_REF}" >/dev/null 2>&1; then
    echo "${LOG_PREFIX}: pulling ${IMAGE_REF}"
    docker pull "${IMAGE_REF}"
fi

host_arch="$(docker info --format '{{.Architecture}}' 2>/dev/null || uname -m)"
case "${host_arch}" in
    aarch64|arm64) platform="linux/arm64" ;;
    x86_64|amd64) platform="linux/amd64" ;;
    *)
        echo "${LOG_PREFIX}: unsupported host architecture '${host_arch}' for image load" >&2
        exit 1
        ;;
esac

tarfile="$(mktemp -t kind-load-image.XXXXXX.tar)"
# Explicit `rm -f` on every return path — not a `trap ... RETURN`, which is not
# function-scoped in bash and can fire on later caller returns (see up.sh /
# COMPLETE_REVIEW.md §8e item 2).
if ! docker save --platform "${platform}" "${IMAGE_REF}" -o "${tarfile}"; then
    rm -f "${tarfile}"
    exit 1
fi
if ! kind load image-archive "${tarfile}" --name "${CLUSTER_NAME}"; then
    rm -f "${tarfile}"
    exit 1
fi
rm -f "${tarfile}"
