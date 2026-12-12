#!/usr/bin/env bash
set -euo pipefail

IMAGE="ezenki/deploy-commander-request-extension:latest"
PLATFORMS="linux/amd64,linux/arm64"
ARCHIVE="dist/images/deploy-commander-request-extension.oci.tar"

case "${PUBLISH:-0}" in
  1)
    docker buildx build --platform "$PLATFORMS" --tag "$IMAGE" --push .
    ;;
  0)
    mkdir -p "$(dirname "$ARCHIVE")"
    if ! docker buildx build \
      --platform "$PLATFORMS" \
      --tag "$IMAGE" \
      --output "type=oci,name=$IMAGE,dest=$ARCHIVE" \
      .; then
      echo "Local multi-platform export requires a selected Buildx builder with OCI exporter support." >&2
      exit 1
    fi
    printf 'Wrote multi-platform OCI archive: %s\n' "$ARCHIVE"
    ;;
  *)
    echo "PUBLISH must be 0 (local OCI archive) or 1 (push image index)." >&2
    exit 2
    ;;
esac
