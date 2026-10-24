#!/usr/bin/env bash
# Build a pristine ext4 rootfs *template* from an OCI image.
# Pods must never mount $OUT directly — nknode clones a per-VM disk from it.
#
# Pod runtime contract (v3) — every template MUST satisfy this after build:
#   - /bin/sh executable
#   - /tmp and /var/tmp exist, mode 1777
#   - /run and /dev/shm directories exist
#   - thin Naoki PID1 at /sbin/init (starts nkpod + optional OCI CMD/ENTRYPOINT)
#   - /usr/local/bin/nkpod (nkpod binary) when supplied
#   - stamped OCI start config at /usr/local/lib/naoki/oci-start.sh when image has one
#
# Does NOT install or require systemd. Distro/init preference is the image's, not the runtime's.
# OCI import round-trips drop proc/sys/dev/run/tmp; this script re-applies the contract.
set -euo pipefail

POD_RUNTIME_CONTRACT=v3
# Bump when thin-init layout repairs change (cache key).
POD_LAYOUT_REV=15

if [[ $# -lt 2 ]]; then
  echo "usage: $0 <oci-image-ref> <output.ext4> [nkpod-binary] [naoki-mount-ext4-binary]" >&2
  exit 1
fi

IMAGE="$1"
OUT="$2"
NKPOD_BIN="${3:-}"
MOUNT_EXT4_BIN="${4:-}"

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
MOUNT_HELPER_HASH=""
if [[ -n "$MOUNT_EXT4_BIN" && -f "$MOUNT_EXT4_BIN" ]]; then
  MOUNT_HELPER_HASH="$(sha256sum "$MOUNT_EXT4_BIN" | awk '{print $1}')"
fi
OCI_BACKEND="${NAOKI_OCI_BACKEND:-docker}"
case "$OCI_BACKEND" in
  disk-helper)
    [[ -x "${NAOKI_NKNODE_BIN:-}" ]] || exit 1
    ;;
  nknode)
    [[ -n "${NAOKI_NKNODE_BIN:-}" && -x "$NAOKI_NKNODE_BIN" ]] || { echo "NAOKI_NKNODE_BIN executable required" >&2; exit 1; }
    ;;
  docker)
    command -v docker >/dev/null 2>&1 || command -v nerdctl >/dev/null 2>&1 || { echo "docker or nerdctl required" >&2; exit 1; }
    ;;
  *)
    echo "unknown NAOKI_OCI_BACKEND: $OCI_BACKEND" >&2
    exit 1
    ;;
esac
command -v mkfs.ext4 >/dev/null 2>&1 || { echo "mkfs.ext4 required (e2fsprogs)" >&2; exit 1; }

pull() {
  if [[ "$OCI_BACKEND" == "disk-helper" ]]; then return 0; fi
  if [[ "$OCI_BACKEND" == "nknode" ]]; then
    return 0
  fi
  # Prefer local cache only when the registry content digest is really present.
  # docker inspect can resolve host/repo@sha256:<Image.Id> against a local config
  # id — that is NOT a pullable registry manifest digest. Never treat that as a hit.
  if registry_digest_present_locally "$1"; then
    echo "image already local: $1"
    return 0
  fi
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
  if [[ "$OCI_BACKEND" == "disk-helper" ]]; then "$NAOKI_NKNODE_BIN" disk-oci config-digest; return; fi
  if [[ "$OCI_BACKEND" == "nknode" ]]; then
    "$NAOKI_NKNODE_BIN" oci config-digest "$1"
    return
  fi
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

# registry_digest_present_locally is true only when $1 is usable without pull:
# - tag/name refs: any successful inspect
# - @sha256: refs: RepoDigests must list that exact digest (not merely Image.Id)
registry_digest_present_locally() {
  if [[ "$OCI_BACKEND" == "nknode" ]]; then
    return 1
  fi
  local ref="$1"
  local digest=""
  case "$ref" in
    *@sha256:*)
      digest="${ref##*@}"
      ;;
  esac
  if [[ -z "$digest" ]]; then
    image_id "$ref" >/dev/null 2>&1
    return $?
  fi
  local digests=""
  if command -v docker >/dev/null 2>&1; then
    if docker info >/dev/null 2>&1; then
      digests="$(docker image inspect --format '{{range .RepoDigests}}{{println .}}{{end}}' "$ref" 2>/dev/null || true)"
    else
      digests="$(sudo docker image inspect --format '{{range .RepoDigests}}{{println .}}{{end}}' "$ref" 2>/dev/null || true)"
    fi
  else
    digests="$(nerdctl image inspect --format '{{range .RepoDigests}}{{println .}}{{end}}' "$ref" 2>/dev/null || true)"
  fi
  [[ -n "$digests" ]] || return 1
  printf '%s\n' "$digests" | grep -F "@${digest}" >/dev/null 2>&1
}

# Prints Entrypoint, ---, Cmd, ---, WorkingDir, ---, then Env lines (KEY=VAL).
image_start_config() {
  if [[ "$OCI_BACKEND" == "disk-helper" ]]; then "$NAOKI_NKNODE_BIN" disk-oci start-config; return; fi
  if [[ "$OCI_BACKEND" == "nknode" ]]; then
    "$NAOKI_NKNODE_BIN" oci start-config "$1"
    return
  fi
  local fmt='{{range .Config.Entrypoint}}{{println .}}{{end}}---
{{range .Config.Cmd}}{{println .}}{{end}}---
{{println .Config.WorkingDir}}---
{{range .Config.Env}}{{println .}}{{end}}'
  if command -v docker >/dev/null 2>&1; then
    if docker info >/dev/null 2>&1; then
      docker image inspect --format "$fmt" "$1"
    else
      sudo docker image inspect --format "$fmt" "$1"
    fi
    return
  fi
  nerdctl image inspect --format "$fmt" "$1"
}

create_container() {
  if [[ "$OCI_BACKEND" == "disk-helper" ]]; then printf '%s\n' helper-layout; return; fi
  if [[ "$OCI_BACKEND" == "nknode" ]]; then
    printf '%s\n' "$1"
    return
  fi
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
  if [[ "$OCI_BACKEND" == "disk-helper" ]]; then "$NAOKI_NKNODE_BIN" disk-oci export; return; fi
  if [[ "$OCI_BACKEND" == "nknode" ]]; then
    "$NAOKI_NKNODE_BIN" oci export "$1"
    return
  fi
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
  if [[ "$OCI_BACKEND" == "disk-helper" ]]; then return 0; fi
  if [[ "$OCI_BACKEND" == "nknode" ]]; then
    return 0
  fi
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

# POSIX sh quoting; bash %q can emit syntax unsupported by the guest shell.
quote_sh() {
  local rest="$1"
  printf "'"
  while [[ "$rest" == *"'"* ]]; do
    printf '%s%s' "${rest%%\'*}" "'\\''"
    rest="${rest#*\'}"
  done
  printf "%s'" "$rest"
}

# write_oci_start captures image Entrypoint+Cmd+Env into a stamped launcher (no package mutation).
write_oci_start() {
  local root="$1"
  local config_file="$2"
  local section=entrypoint
  local -a entrypoint=() cmd=() envvars=()
  local workdir="/" line

  # Bash variables cannot retain NUL bytes; reject before read can discard them.
  if IFS= read -r -d '' line <"$config_file"; then
    echo "invalid image config: NUL byte" >&2
    return 1
  fi

  while IFS= read -r line || [[ -n "$line" ]]; do
    if [[ "$line" == "---" ]]; then
      case "$section" in
        entrypoint) section=cmd ;;
        cmd) section=workdir ;;
        workdir) section=env ;;
      esac
      continue
    fi
    case "$section" in
      entrypoint) entrypoint+=("$line") ;;
      cmd) cmd+=("$line") ;;
      workdir) workdir="$line" ;;
      env) [[ -n "$line" ]] && envvars+=("$line") ;;
    esac
  done <"$config_file"

  if [[ ${#entrypoint[@]} -eq 0 && ${#cmd[@]} -eq 0 ]]; then
    rm -f "$root/usr/local/lib/naoki/oci-start.sh"
    return 0
  fi

  {
    echo '#!/bin/sh'
    echo 'set -e'
    echo "export PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"
    cat <<'BOOT_ENV'
# Boot-time env arrives over vsock and lives only in tmpfs.
naoki_wait_seconds=0
while [ ! -f /run/naoki/runtime.env.ready ]; do
  if [ "$naoki_wait_seconds" -ge 300 ]; then
    echo 'naoki: timed out after 300s waiting for boot environment' >&2
    echo 'naoki: timed out after 300s waiting for boot environment' >/dev/console 2>/dev/null || true
    exit 1
  fi
  sleep 1
  naoki_wait_seconds=$((naoki_wait_seconds + 1))
done
unset naoki_wait_seconds
BOOT_ENV
    local ev key val
    for ev in "${envvars[@]}"; do
      key="${ev%%=*}"
      val="${ev#*=}"
      if [[ ! "$key" =~ ^[a-zA-Z_][a-zA-Z0-9_]*$ ]]; then
        printf 'warning: dropping invalid image environment name %q\n' "$key" >&2
        continue
      fi
      printf 'export %s=' "$key"
      quote_sh "$val"
      printf '\n'
    done
    echo 'set -a; . /run/naoki/runtime.env; set +a'
    if [[ -n "$workdir" && "$workdir" != "/" ]]; then
      printf 'cd '
      quote_sh "$workdir"
      printf ' 2>/dev/null || cd /\n'
    fi
    printf 'exec'
    local arg
    for arg in "${entrypoint[@]}" "${cmd[@]}"; do
      printf ' '
      quote_sh "$arg"
    done
    printf '\n'
  } >"$root/usr/local/lib/naoki/oci-start.sh"
  chmod 755 "$root/usr/local/lib/naoki/oci-start.sh"
}

# apply_pod_runtime_contract generates a trusted runtime overlay at $1.
apply_pod_runtime_contract() {
  local root="$1"
  local oci_config="$2"

  # proc/sys/dev are init's mount points. docker export always carried them;
  # an image flattened straight from its layers often does not.
  mkdir -p "$root/proc" "$root/sys" "$root/dev" \
    "$root/tmp" "$root/var/tmp" "$root/run" "$root/dev/shm" \
    "$root/usr/local/bin" "$root/usr/local/lib/naoki" "$root/sbin"

  chmod 1777 "$root/tmp" "$root/var/tmp"

  if [[ -n "$NKPOD_BIN" && -f "$NKPOD_BIN" ]]; then
    install -m 755 "$NKPOD_BIN" "$root/usr/local/bin/nkpod"
  fi
  if [[ -n "$MOUNT_EXT4_BIN" && -f "$MOUNT_EXT4_BIN" ]]; then
    install -m 755 "$MOUNT_EXT4_BIN" "$root/usr/local/lib/naoki/mount-ext4"
  fi

  write_oci_start "$root" "$oci_config"

  cat >"$root/usr/local/lib/naoki/pod-prep.sh" <<'EOF'
#!/bin/sh
set -e
export PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin

# Generic link bring-up only. No Docker/iptables preferentialism — the image owns that.
if command -v ip >/dev/null 2>&1; then
  ip link set lo up 2>/dev/null || true
  ip link set eth0 up 2>/dev/null || true
fi
EOF
  chmod 755 "$root/usr/local/lib/naoki/pod-prep.sh"

  # Thin PID1: Naoki control + OCI workload. Never installs packages or picks a distro init.
  cat >"$root/usr/local/lib/naoki/init" <<'EOF'
#!/bin/sh
export PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin

mount -t proc proc /proc 2>/dev/null || true
mount -t sysfs sysfs /sys 2>/dev/null || true
mount -t devtmpfs devtmpfs /dev 2>/dev/null || true
mkdir -p /dev/pts /dev/shm /run /tmp /var/tmp
mount -t devpts devpts /dev/pts 2>/dev/null || true
# Preserve image-seeded /run contents (e.g. /run/mysqld) across tmpfs remount.
if [ -d /run ] && [ -n "$(ls -A /run 2>/dev/null)" ]; then
  mkdir -p /run.naoki-save
  cp -a /run/. /run.naoki-save/ 2>/dev/null || true
fi
mount -t tmpfs tmpfs /run 2>/dev/null || true
if [ -d /run.naoki-save ]; then
  cp -a /run.naoki-save/. /run/ 2>/dev/null || true
  rm -rf /run.naoki-save
fi
mount -t tmpfs -o mode=1777,nosuid,nodev tmpfs /tmp 2>/dev/null || true
mount -t tmpfs -o mode=1777,nosuid,nodev tmpfs /var/tmp 2>/dev/null || true
mount -t tmpfs -o rw,nosuid,nodev,size=1g shm /dev/shm 2>/dev/null || true
# Container-like /dev/fd (postgres initdb and many entrypoints use process substitution).
ln -sf /proc/self/fd /dev/fd 2>/dev/null || true
ln -sf /proc/self/fd/0 /dev/stdin 2>/dev/null || true
ln -sf /proc/self/fd/1 /dev/stdout 2>/dev/null || true
ln -sf /proc/self/fd/2 /dev/stderr 2>/dev/null || true

# Empty modules dir so modprobe does not fail on missing /lib/modules (container runtimes probe optional fs drivers).
mkdir -p /lib/modules
uname_r=$(uname -r 2>/dev/null || true)
[ -n "$uname_r" ] && mkdir -p /lib/modules/"$uname_r"

# cgroup mounts — required by many container runtimes (Devices / unified hierarchy).
# Prefer cgroup2; fall back to classic v1 controllers when unified hierarchy is unavailable.
if [ -d /sys/fs/cgroup ]; then
  if ! mountpoint -q /sys/fs/cgroup 2>/dev/null; then
    mount -t cgroup2 none /sys/fs/cgroup 2>/dev/null \
      || mount -t tmpfs -o mode=755 cgroup_root /sys/fs/cgroup 2>/dev/null \
      || true
  fi
  if ! mountpoint -q /sys/fs/cgroup 2>/dev/null || ! [ -e /sys/fs/cgroup/cgroup.controllers ]; then
    # Ensure tmpfs root for v1 controllers when unified hierarchy is unavailable.
    if ! mountpoint -q /sys/fs/cgroup 2>/dev/null; then
      mount -t tmpfs -o mode=755 cgroup_root /sys/fs/cgroup 2>/dev/null || true
    fi
    for s in blkio cpu cpuacct cpuset devices freezer memory net_cls net_prio perf_event pids; do
      mkdir -p /sys/fs/cgroup/$s
      mountpoint -q /sys/fs/cgroup/$s 2>/dev/null && continue
      mount -t cgroup -o "$s" cgroup /sys/fs/cgroup/$s 2>/dev/null || true
    done
  fi
fi

/usr/local/lib/naoki/pod-prep.sh >/run/naoki-pod-prep.log 2>&1 || true

/usr/local/bin/nkpod >/run/nkpod.log 2>&1 &
echo $! >/run/nkpod.pid

# Brief settle so cgroup/net are usable before any heavy IMAGE.CMD daemon.
sleep 1

# OCI workload: retry a few times if CMD exits early (cold-start races).
# Generic — not tied to a specific daemon. setsid → clean session under thin PID1.
if [ -x /usr/local/lib/naoki/oci-start.sh ]; then
  (
    n=0
    while [ "$n" -lt 5 ]; do
      setsid /usr/local/lib/naoki/oci-start.sh >>/run/oci-workload.log 2>&1
      n=$((n + 1))
      echo "naoki: oci-start exited (attempt $n)" >>/run/oci-workload.log
      sleep 2
    done
  ) &
  echo $! >/run/oci-workload.pid
fi

# Stay PID1; restart nkpod if it dies (control plane must stay up).
while true; do
  if [ -f /run/nkpod.pid ] && kill -0 "$(cat /run/nkpod.pid)" 2>/dev/null; then
    sleep 2
    continue
  fi
  /usr/local/bin/nkpod >/run/nkpod.log 2>&1 &
  echo $! >/run/nkpod.pid
  sleep 1
done
EOF
  chmod 755 "$root/usr/local/lib/naoki/init"
  ln -sfn /usr/local/lib/naoki/init "$root/sbin/init"


}

echo "pulling $IMAGE"
pull "$IMAGE"
IMAGE_ID="$(image_id "$IMAGE")"
STAMP_PAYLOAD="pod-runtime:${POD_RUNTIME_CONTRACT} layout:${POD_LAYOUT_REV} pod-agent:${POD_AGENT_HASH} mount:${MOUNT_HELPER_HASH} image:${IMAGE_ID}"
if [[ "${NAOKI_TEMPLATE_GUEST_DISKS:-}" == 1 ]]; then
  STAMP_PAYLOAD="guest-disks:1 image:${IMAGE_ID}"
  "$NAOKI_NKNODE_BIN" oci start-spec "$IMAGE" >"$OUT.oci.json.tmp"
  mv "$OUT.oci.json.tmp" "$OUT.oci.json"
fi

if [[ -f "$STAMP" && -f "$OUT" && "$(cat "$STAMP" 2>/dev/null || true)" == "$STAMP_PAYLOAD" ]]; then
  echo "rootfs template cache hit: $OUT"
  touch "$STAMP" "$OUT"
  exit 0
fi

rm -rf "$WORKDIR"
mkdir -p "$WORKDIR/mnt"

OCI_CONFIG="$WORKDIR/oci-start.txt"
image_start_config "$IMAGE" >"$OCI_CONFIG"

CID="$(create_container "$IMAGE")"
TAR="$WORKDIR/rootfs.tar"
# A busy unmount (udev/blkid probing right after rsync) clears within seconds.
# The rootfs: event=... lines are the node's metrics for this path.
unmount_retry() {
  local i
  for i in 1 2 3 4 5; do
    if umount "$1" 2>/dev/null; then
      if (( i > 1 )); then echo "rootfs: event=umount_retry attempts=$i path=$1" >&2; fi
      return 0
    fi
    sleep "$i"
  done
  echo "rootfs: event=umount_failed attempts=5 path=$1" >&2
  return 1
}
cleanup() {
  remove_container "$CID" >/dev/null 2>&1 || true
  if grep -qs " $WORKDIR/mnt " /proc/mounts && ! unmount_retry "$WORKDIR/mnt"; then
    return # still mounted: rm -rf would recurse into the template
  fi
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

# Generate platform files in a trusted tree, then install with confined Go I/O.
OVERLAY="$WORKDIR/runtime-overlay"
mkdir -p "$OVERLAY"
if [[ "${NAOKI_TEMPLATE_GUEST_DISKS:-}" != 1 ]]; then
  apply_pod_runtime_contract "$OVERLAY" "$OCI_CONFIG"
  "${NAOKI_NKNODE_BIN:?NAOKI_NKNODE_BIN required}" rootfs-apply "$EXTRACT" "$OVERLAY"
fi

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
if [[ -n "${NAOKI_ROOTFS_MAX_MB:-}" ]] && (( SIZE_MB > NAOKI_ROOTFS_MAX_MB )); then
  echo "rootfs exceeds helper disk limit" >&2
  exit 1
fi
echo "rootfs template size: ${SIZE_MB}M (unpacked $((est_bytes / 1024 / 1024))M)"
truncate -s "${SIZE_MB}M" "$OUT"
mkfs.ext4 -F "$OUT" >/dev/null

if [[ "$(uname -s)" != "Linux" ]]; then
  echo "build-rootfs-from-oci: Linux mount required (run inside Lima VM)" >&2
  exit 1
fi
mount -t ext4 -o nodev,nosuid,noexec "$OUT" "$WORKDIR/mnt"
if ! rsync -aH "$EXTRACT/" "$WORKDIR/mnt/"; then
  echo "rsync into ext4 failed (disk ${SIZE_MB}M, tree $((est_bytes / 1024 / 1024))M):" >&2
  exit 1
fi

unmount_retry "$WORKDIR/mnt"
printf '%s\n' "$STAMP_PAYLOAD" >"$STAMP"
echo "rootfs template ready: $OUT (contract ${POD_RUNTIME_CONTRACT})"
