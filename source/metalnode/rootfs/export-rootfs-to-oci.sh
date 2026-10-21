#!/usr/bin/env bash
# Export a stopped microVM rootfs.ext4 into a local OCI image layout.
# Run on the Node (Lima/OVH), not on the Mac host.
#
# usage: $0 <rootfs.ext4> <layout-out-dir> [cmd-json-array]
#   cmd-json-array defaults to ["/bin/bash"] — pass IMAGE.CMD as JSON, e.g.
#   '["/usr/bin/dockerd","--host=unix:///var/run/docker.sock"]'
set -euo pipefail

if [[ $# -lt 2 ]]; then
  echo "usage: $0 <rootfs.ext4> <layout-out-dir> [cmd-json-array]" >&2
  exit 1
fi

ROOTFS="$1"
LAYOUT_DIR="$2"
CMD_JSON="${3:-[\"/bin/bash\"]}"

if [[ -z "${NAOKI_NKNODE_BIN:-}" ]]; then
  echo "export-rootfs-to-oci: NAOKI_NKNODE_BIN required" >&2
  exit 1
fi

if [[ "$(uname -s)" != "Linux" ]]; then
  echo "export-rootfs-to-oci: Linux mount required (run inside Lima/OVH)" >&2
  exit 1
fi
if [[ ! -f "$ROOTFS" ]]; then
  echo "export-rootfs-to-oci: rootfs not found: $ROOTFS" >&2
  exit 1
fi

WORKDIR="$(mktemp -d "${TMPDIR:-/tmp}/naoki-export-XXXXXX")"
mounted=false
cleanup() {
  if "$mounted"; then
    local i
    for i in 1 2 3 4 5; do
      if umount "$WORKDIR/mnt"; then
        mounted=false
        break
      fi
      sleep "$i"
    done
    if "$mounted"; then
      echo "export-rootfs-to-oci: unmount failed; retaining mount directory" >&2
      return 1
    fi
  fi
  rm -rf "$WORKDIR"
}
trap cleanup EXIT

mkdir -p "$WORKDIR/mnt"
# e2fsck status 1 means corrected errors. Every other failure aborts export.
repair_rootfs() {
  local status=0
  e2fsck -y -f "$ROOTFS" >/dev/null 2>&1 || status=$?
  if (( status > 1 )); then
    echo "export-rootfs-to-oci: e2fsck failed ($status)" >&2
    return 1
  fi
}
repair_rootfs
if ! mount -t ext4 -o ro,nodev,nosuid,noexec "$ROOTFS" "$WORKDIR/mnt"; then
  sleep 1
  repair_rootfs
  mount -t ext4 -o ro,nodev,nosuid,noexec "$ROOTFS" "$WORKDIR/mnt"
fi
mounted=true

# Parent directories can be guest symlinks; exclude the resolved file as well
# as its conventional path without following those links on the host.
RUNTIME_ENV="$("$NAOKI_NKNODE_BIN" rootfs-env-path "$WORKDIR/mnt")"

# Flatten filesystem into an OCI image. Guest-agent/init stay in the layer;
# later rootfs template builds re-inject the current nkpod binary.
# CMD comes from IMAGE.CMD (or default) so the next boot's oci-start runs it.
tar -C "$WORKDIR/mnt" \
  --exclude=./proc \
  --exclude=./sys \
  --exclude=./dev \
  --exclude=./run \
  --exclude=./tmp \
  --exclude=./lost+found \
  --exclude=./usr/local/lib/naoki/runtime.env \
  --exclude="./$RUNTIME_ENV" \
  -cf - . | "$NAOKI_NKNODE_BIN" oci-build --cmd "$CMD_JSON" --out "$LAYOUT_DIR"
