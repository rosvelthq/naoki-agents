#!/usr/bin/env bash
# Export a stopped microVM rootfs.ext4 into a local OCI image via docker import.
# Run on the Node (Lima/OVH), not on the Mac host.
set -euo pipefail

if [[ $# -lt 2 ]]; then
  echo "usage: $0 <rootfs.ext4> <local-image-ref>" >&2
  exit 1
fi

ROOTFS="$1"
LOCAL_REF="$2"

command -v docker >/dev/null 2>&1 || { echo "docker required" >&2; exit 1; }
command -v mkfs.ext4 >/dev/null 2>&1 || true

if [[ "$(uname -s)" != "Linux" ]]; then
  echo "export-rootfs-to-oci: Linux mount required (run inside Lima/OVH)" >&2
  exit 1
fi
if [[ ! -f "$ROOTFS" ]]; then
  echo "export-rootfs-to-oci: rootfs not found: $ROOTFS" >&2
  exit 1
fi

WORKDIR="$(mktemp -d /tmp/naoki-export-XXXXXX)"
cleanup() {
  umount "$WORKDIR/mnt" 2>/dev/null || true
  rm -rf "$WORKDIR"
}
trap cleanup EXIT

mkdir -p "$WORKDIR/mnt"
# Disk may be dirty after Firecracker SIGKILL; fsck then mount RW.
e2fsck -y -f "$ROOTFS" >/dev/null 2>&1 || true
if ! mount "$ROOTFS" "$WORKDIR/mnt"; then
  sleep 1
  e2fsck -y -f "$ROOTFS" >/dev/null 2>&1 || true
  mount "$ROOTFS" "$WORKDIR/mnt"
fi

docker_cmd() {
  if docker info >/dev/null 2>&1; then
    docker "$@"
  else
    sudo docker "$@"
  fi
}

# Flatten filesystem into an OCI image. Guest-agent/init stay in the layer;
# later rootfs template builds re-inject the current guest-agent binary.
# CMD is required so consumers (`docker create` / build-rootfs-from-oci) can
# materialize a container from docker-import images that otherwise have none.
tar -C "$WORKDIR/mnt" \
  --exclude=./proc \
  --exclude=./sys \
  --exclude=./dev \
  --exclude=./run \
  --exclude=./tmp \
  --exclude=./lost+found \
  -cf - . | docker_cmd import -c 'CMD ["/bin/bash"]' - "$LOCAL_REF"

echo "exported $ROOTFS -> $LOCAL_REF"
