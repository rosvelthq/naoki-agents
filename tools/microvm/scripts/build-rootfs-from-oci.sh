#!/usr/bin/env bash
# Build an ext4 rootfs from an OCI image (local registry or any pullable ref).
set -euo pipefail

if [[ $# -lt 2 ]]; then
  echo "usage: $0 <oci-image-ref> <output.ext4> [guest-agent-binary]" >&2
  exit 1
fi

IMAGE="$1"
OUT="$2"
GUEST_AGENT="${3:-}"

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
CACHE="${NAOKI_ROOTFS_CACHE:-/var/lib/naoki/rootfs}"
mkdir -p "$CACHE"

SAFE="$(echo "$IMAGE" | tr '/:@' '___')"
STAMP="$CACHE/$SAFE.stamp"
WORKDIR="$CACHE/$SAFE.work"

if [[ -f "$STAMP" && -f "$OUT" ]]; then
  echo "rootfs cache hit: $OUT"
  exit 0
fi

command -v docker >/dev/null 2>&1 || command -v nerdctl >/dev/null 2>&1 || { echo "docker or nerdctl required" >&2; exit 1; }
command -v mkfs.ext4 >/dev/null 2>&1 || { echo "mkfs.ext4 required (e2fsprogs)" >&2; exit 1; }

pull() {
  if command -v docker >/dev/null 2>&1; then
    if docker info >/dev/null 2>&1; then
      docker pull "$1"
    else
      sudo docker pull "$1"
    fi
    return
  fi
  nerdctl pull "$1"
}

create_container() {
  if command -v docker >/dev/null 2>&1; then
    if docker info >/dev/null 2>&1; then
      docker create "$1"
    else
      sudo docker create "$1"
    fi
    return
  fi
  nerdctl create "$1"
}

export_container() {
  if command -v docker >/dev/null 2>&1; then
    if docker info >/dev/null 2>&1; then
      docker export "$1"
    else
      sudo docker export "$1"
    fi
    return
  fi
  nerdctl export "$1"
}

remove_container() {
  if command -v docker >/dev/null 2>&1; then
    if docker info >/dev/null 2>&1; then
      docker rm -f "$1"
    else
      sudo docker rm -f "$1"
    fi
    return
  fi
  nerdctl rm -f "$1"
}

rm -rf "$WORKDIR"
mkdir -p "$WORKDIR/mnt"

echo "pulling $IMAGE"
pull "$IMAGE"

CID="$(create_container "$IMAGE")"
trap 'remove_container "$CID" >/dev/null 2>&1 || true' EXIT

SIZE_MB="${NAOKI_ROOTFS_SIZE_MB:-512}"
truncate -s "${SIZE_MB}M" "$OUT"
mkfs.ext4 -F "$OUT" >/dev/null

if [[ "$(uname -s)" == "Linux" ]]; then
  mount "$OUT" "$WORKDIR/mnt"
  export_container "$CID" | tar -C "$WORKDIR/mnt" -xf -
else
  echo "build-rootfs-from-oci: Linux mount required (run inside Lima VM)" >&2
  exit 1
fi

mkdir -p "$WORKDIR/mnt/usr/local/bin" "$WORKDIR/mnt/etc/init.d"
if [[ -n "$GUEST_AGENT" && -f "$GUEST_AGENT" ]]; then
  install -m 755 "$GUEST_AGENT" "$WORKDIR/mnt/usr/local/bin/guest-agent"
fi

cat >"$WORKDIR/mnt/etc/init.d/naoki-guest" <<'EOF'
#!/bin/sh
mount -t proc proc /proc 2>/dev/null || true
mount -t sysfs sys /sys 2>/dev/null || true
if [ ! -s /etc/resolv.conf ]; then
  printf 'nameserver 8.8.8.8\nnameserver 1.1.1.1\n' > /etc/resolv.conf
fi
if command -v ip >/dev/null 2>&1; then
  ip link set lo up 2>/dev/null || true
  ip link set eth0 up 2>/dev/null || true
  ip addr add 172.16.0.2/30 dev eth0 2>/dev/null || true
  ip route add default via 172.16.0.1 2>/dev/null || true
fi
exec /usr/local/bin/guest-agent -listen 0.0.0.0:9090
EOF
chmod 755 "$WORKDIR/mnt/etc/init.d/naoki-guest"

# Alpine/BusyBox style init
if [[ -f "$WORKDIR/mnt/etc/inittab" ]]; then
  grep -q naoki-guest "$WORKDIR/mnt/etc/inittab" || \
    echo "::respawn:/etc/init.d/naoki-guest" >>"$WORKDIR/mnt/etc/inittab"
elif [[ -d "$WORKDIR/mnt/etc/rc.local.d" ]]; then
  ln -sf /etc/init.d/naoki-guest "$WORKDIR/mnt/etc/rc.local.d/S99naoki-guest"
else
  mkdir -p "$WORKDIR/mnt/sbin"
  cat >"$WORKDIR/mnt/sbin/init" <<'EOF'
#!/bin/sh
/etc/init.d/naoki-guest &
while true; do sleep 3600; done
EOF
  chmod 755 "$WORKDIR/mnt/sbin/init"
fi

umount "$WORKDIR/mnt"
touch "$STAMP"
echo "rootfs ready: $OUT"
