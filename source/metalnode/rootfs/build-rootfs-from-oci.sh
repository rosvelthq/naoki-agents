#!/usr/bin/env bash
# Build a pristine ext4 rootfs *template* from an OCI image.
# Pods must never mount $OUT directly — nknode clones a per-VM disk from it.
#
# Pod runtime contract (v2) — every template MUST satisfy this after build:
#   - /bin/sh executable
#   - /tmp and /var/tmp exist, mode 1777
#   - /run and /dev/shm directories exist
#   - systemd as PID1 (/sbin/init)
#   - enabled systemd units: naoki-pod-prep, optional docker.service, naoki-pod-agent
#   - /usr/local/bin/nkpod (nkpod binary) when supplied
#
# OCI import round-trips drop proc/sys/dev/run/tmp; this script re-applies the contract.
set -euo pipefail

POD_RUNTIME_CONTRACT=v2

if [[ $# -lt 2 ]]; then
  echo "usage: $0 <oci-image-ref> <output.ext4> [nkpod-binary]" >&2
  exit 1
fi

IMAGE="$1"
OUT="$2"
NKPOD_BIN="${3:-}"


OUT_DIR="$(dirname "$OUT")"
mkdir -p "$OUT_DIR"
OUT_DIR="$(cd "$OUT_DIR" && pwd)"
BASE="$(basename "$OUT" .ext4)"
STAMP="$OUT_DIR/$BASE.stamp"
WORKDIR="$OUT_DIR/$BASE.work"

POD_AGENT_HASH=""
if [[ -n "$NKPOD_BIN" && -f "$NKPOD_BIN" ]]; then
  POD_AGENT_HASH="$(sha256sum "$NKPOD_BIN" | awk '{print $1}')"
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

image_id() {
  if command -v docker >/dev/null 2>&1; then
    if docker info >/dev/null 2>&1; then
      docker image inspect --format '{{.Id}}' "$1"
    else
      sudo docker image inspect --format '{{.Id}}' "$1"
    fi
    return
  fi
  nerdctl image inspect --format '{{.Id}}' "$1"
}

create_container() {
  if command -v docker >/dev/null 2>&1; then
    if docker info >/dev/null 2>&1; then
      docker create --entrypoint /bin/true "$1"
    else
      sudo docker create --entrypoint /bin/true "$1"
    fi
    return
  fi
  nerdctl create --entrypoint /bin/true "$1"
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

systemd_binary() {
  local root="$1"
  for p in \
    "$root/usr/lib/systemd/systemd" \
    "$root/lib/systemd/systemd"; do
    if [[ -x "$p" ]]; then
      echo "$p"
      return 0
    fi
  done
  return 1
}

enable_unit() {
  local root="$1" unit="$2"
  local wants="$root/etc/systemd/system/multi-user.target.wants"
  local unit_path=""
  if [[ -f "$root/etc/systemd/system/$unit" ]]; then
    unit_path="/etc/systemd/system/$unit"
  elif [[ -f "$root/lib/systemd/system/$unit" ]]; then
    unit_path="/lib/systemd/system/$unit"
  elif [[ -f "$root/usr/lib/systemd/system/$unit" ]]; then
    unit_path="/usr/lib/systemd/system/$unit"
  else
    echo "pod-runtime contract: systemd unit not found: $unit" >&2
    exit 1
  fi
  mkdir -p "$wants"
  ln -sf "$unit_path" "$wants/$unit"
}

mask_unit() {
  local root="$1" unit="$2"
  mkdir -p "$root/etc/systemd/system"
  ln -sf /dev/null "$root/etc/systemd/system/$unit"
}

run_chroot() {
  local root="$1"
  shift
  chroot "$root" env PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin "$@"
}

# ensure_systemd installs PID1 on Debian/Ubuntu rootfs when IMAGE.BUILD did not.
ensure_systemd() {
  local root="$1"
  if systemd_binary "$root" >/dev/null; then
    return 0
  fi
  if [[ ! -f "$root/etc/debian_version" ]]; then
    return 1
  fi
  if [[ ! -x "$root/usr/bin/apt-get" && ! -x "$root/bin/apt-get" ]]; then
    return 1
  fi
  echo "pod-runtime v2: installing systemd into Debian rootfs for $IMAGE"
  mkdir -p "$root/proc" "$root/sys" "$root/dev" "$root/run"
  mount -t proc proc "$root/proc"
  mount -t sysfs sys "$root/sys"
  mount -o bind /dev "$root/dev"
  mkdir -p "$root/dev/pts"
  mount -t devpts devpts "$root/dev/pts" 2>/dev/null || true
  if [[ -f /etc/resolv.conf ]]; then
    cp /etc/resolv.conf "$root/etc/resolv.conf"
  fi
  run_chroot "$root" apt-get update -qq
  run_chroot "$root" apt-get install -y -qq systemd systemd-sysv
  umount "$root/dev/pts" 2>/dev/null || true
  umount "$root/dev" "$root/sys" "$root/proc"
  systemd_binary "$root" >/dev/null
}

# apply_pod_runtime_contract mutates the mounted rootfs at $1.
apply_pod_runtime_contract() {
  local root="$1"
  local systemd_bin wants

  mkdir -p "$root/tmp" "$root/var/tmp" "$root/run" "$root/dev/shm" \
    "$root/usr/local/bin" "$root/usr/local/lib/naoki" \
    "$root/etc/systemd/system" "$root/etc/systemd/system/docker.service.d"

  chmod 1777 "$root/tmp" "$root/var/tmp"

  if [[ ! -x "$root/bin/sh" && ! -x "$root/usr/bin/sh" ]]; then
    echo "pod-runtime contract: no /bin/sh in image $IMAGE" >&2
    exit 1
  fi

  if [[ -n "$NKPOD_BIN" && -f "$NKPOD_BIN" ]]; then
    install -m 755 "$NKPOD_BIN" "$root/usr/local/bin/nkpod"
  fi
  if [[ ! -x "$root/usr/local/bin/nkpod" ]]; then
    echo "pod-runtime contract: nkpod missing at $root/usr/local/bin/nkpod" >&2
    exit 1
  fi

  if ! ensure_systemd "$root"; then
    echo "pod-runtime v2 requires systemd in image $IMAGE (Debian/Ubuntu: apt install systemd)" >&2
    exit 1
  fi

  systemd_bin="$(systemd_binary "$root")"

  ln -sf "${systemd_bin#"$root"}" "$root/sbin/init"
  mask_unit "$root" systemd-networkd.service
  mask_unit "$root" systemd-networkd.socket

  cat >"$root/usr/local/lib/naoki/pod-prep.sh" <<'EOF'
#!/bin/sh
set -e
export PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin

if command -v ip >/dev/null 2>&1; then
  ip link set lo up 2>/dev/null || true
  ip link set eth0 up 2>/dev/null || true
fi

if ! command -v docker >/dev/null 2>&1 && ! command -v dockerd >/dev/null 2>&1; then
  exit 0
fi

if command -v iptables-legacy >/dev/null 2>&1; then
  update-alternatives --set iptables /usr/sbin/iptables-legacy >/dev/null 2>&1 || true
  update-alternatives --set ip6tables /usr/sbin/ip6tables-legacy >/dev/null 2>&1 || true
fi

mkdir -p /var/run /var/lib/docker /var/log /etc/docker /dev/shm
modprobe overlay 2>/dev/null || true
modprobe br_netfilter 2>/dev/null || true
modprobe nf_conntrack 2>/dev/null || true
modprobe iptable_nat 2>/dev/null || true
modprobe iptable_filter 2>/dev/null || true
echo 1 > /proc/sys/net/ipv4/ip_forward 2>/dev/null || true
echo 1 > /proc/sys/net/bridge/bridge-nf-call-iptables 2>/dev/null || true
printf '%s\n' '{"iptables":true,"ip-forward":true,"userland-proxy":true,"dns":["1.1.1.1","8.8.8.8"]}' > /etc/docker/daemon.json
if ! mountpoint -q /dev/shm 2>/dev/null; then
  mount -t tmpfs -o rw,nosuid,nodev,size=1g shm /dev/shm 2>/dev/null || true
fi
EOF
  chmod 755 "$root/usr/local/lib/naoki/pod-prep.sh"

  cat >"$root/etc/systemd/system/naoki-pod-prep.service" <<'EOF'
[Unit]
Description=Naoki pod boot prep (network links, optional docker prerequisites)
DefaultDependencies=no
Before=network-pre.target
After=local-fs.target

[Service]
Type=oneshot
RemainAfterExit=yes
ExecStart=/usr/local/lib/naoki/pod-prep.sh

[Install]
WantedBy=multi-user.target
EOF

  cat >"$root/etc/systemd/system/nkpod.service" <<'EOF'
[Unit]
Description=Naoki nkpod (Pod exec API)
After=network.target naoki-pod-prep.service
Wants=network.target
# When docker.service exists it starts before nkpod.
After=docker.service

[Service]
Type=simple
Environment=PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin
ExecStart=/usr/local/bin/nkpod -listen 0.0.0.0:9090
Restart=on-failure
RestartSec=1

[Install]
WantedBy=multi-user.target
EOF

  if [[ -f "$root/lib/systemd/system/docker.service" || -f "$root/usr/lib/systemd/system/docker.service" ]]; then
    cat >"$root/etc/systemd/system/docker.service.d/naoki.conf" <<'EOF'
[Unit]
After=naoki-pod-prep.service
Requires=naoki-pod-prep.service
EOF
    enable_unit "$root" docker.service
  fi

  enable_unit "$root" naoki-pod-prep.service
  enable_unit "$root" nkpod.service

  # Drop v1 custom init hooks if present from older templates.
  rm -f "$root/etc/init.d/naoki-guest"
  rm -f "$root/etc/systemd/system/naoki-pod-agent.service"
  rm -f "$root/etc/systemd/system/multi-user.target.wants/naoki-pod-agent.service"
}

echo "pulling $IMAGE"
pull "$IMAGE"
IMAGE_ID="$(image_id "$IMAGE")"
STAMP_PAYLOAD="pod-runtime:${POD_RUNTIME_CONTRACT} pod-agent:${POD_AGENT_HASH} image:${IMAGE_ID}"

if [[ -f "$STAMP" && -f "$OUT" && "$(cat "$STAMP" 2>/dev/null || true)" == "$STAMP_PAYLOAD" ]]; then
  echo "rootfs template cache hit: $OUT"
  touch "$STAMP" "$OUT"
  exit 0
fi

rm -rf "$WORKDIR"
mkdir -p "$WORKDIR/mnt"

CID="$(create_container "$IMAGE")"
TAR="$WORKDIR/rootfs.tar"
cleanup() {
  remove_container "$CID" >/dev/null 2>&1 || true
  umount "$WORKDIR/mnt" 2>/dev/null || true
  rm -rf "$WORKDIR"
}
trap cleanup EXIT

echo "exporting $IMAGE"
export_container "$CID" >"$TAR"
remove_container "$CID" >/dev/null 2>&1 || true
CID=""

EXTRACT="$WORKDIR/extract"
mkdir -p "$EXTRACT"
if ! tar -C "$EXTRACT" -xf "$TAR" 2>"$WORKDIR/tar.err"; then
  if grep -q 'Cannot mknod' "$WORKDIR/tar.err" 2>/dev/null \
    && [[ -d "$EXTRACT/usr" || -d "$EXTRACT/bin" ]]; then
    echo "tar: ignored mknod errors (docker export metadata)" >&2
  else
    echo "tar extract (measure) failed:" >&2
    tail -n 40 "$WORKDIR/tar.err" >&2 || true
    exit 1
  fi
fi
rm -f "$WORKDIR/tar.err" "$TAR"

apply_pod_runtime_contract "$EXTRACT"

est_bytes="$(du -sb --count-links "$EXTRACT" 2>/dev/null | awk '{print $1}')"
if [[ -z "$est_bytes" || "$est_bytes" -eq 0 ]]; then
  est_bytes="$(du -sb "$EXTRACT" | awk '{print $1}')"
fi
if [[ -n "${NAOKI_ROOTFS_SIZE_MB:-}" ]]; then
  SIZE_MB="$NAOKI_ROOTFS_SIZE_MB"
else
  SIZE_MB=$(( est_bytes / 1024 / 1024 * 3 / 2 + 2048 ))
  if (( SIZE_MB < 4096 )); then SIZE_MB=4096; fi
  if [[ -d "$EXTRACT/var/lib/docker" ]] && (( SIZE_MB < 12288 )); then
    SIZE_MB=12288
  fi
fi
echo "rootfs template size: ${SIZE_MB}M (unpacked $((est_bytes / 1024 / 1024))M)"
truncate -s "${SIZE_MB}M" "$OUT"
mkfs.ext4 -F "$OUT" >/dev/null

if [[ "$(uname -s)" != "Linux" ]]; then
  echo "build-rootfs-from-oci: Linux mount required (run inside Lima VM)" >&2
  exit 1
fi
mount "$OUT" "$WORKDIR/mnt"
if ! rsync -aH "$EXTRACT/" "$WORKDIR/mnt/"; then
  echo "rsync into ext4 failed (disk ${SIZE_MB}M, tree $((est_bytes / 1024 / 1024))M):" >&2
  exit 1
fi

umount "$WORKDIR/mnt"
printf '%s\n' "$STAMP_PAYLOAD" >"$STAMP"
echo "rootfs template ready: $OUT (contract ${POD_RUNTIME_CONTRACT})"
