#!/usr/bin/env bash
# Clean deploy: metalnode + naokipod → OVH Rise; install nknode/nkpod; drop legacy paths.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
HOST="${NAOKI_OVH_HOST:-ubuntu@naoki-node-1}"
SSH_KEY="${NAOKI_OVH_SSH_KEY:-$HOME/.ssh/id_ed25519_example_stage_ca}"
REMOTE_BASE="${NAOKI_OVH_REMOTE_BASE:-/opt/naoki}"
MODE="${1:-cloud}" # cloud | spike

INSTANCE="${NAOKI_NODE_INSTANCE-}"
if [[ "${NAOKI_NODE_INSTANCE+x}" == x ]]; then
  if [[ ! "$INSTANCE" =~ ^[a-z][a-z0-9-]{0,15}$ ]]; then
    echo 'NAOKI_NODE_INSTANCE must match [a-z][a-z0-9-]{0,15}' >&2
    exit 1
  fi
  REMOTE_BASE="$REMOTE_BASE/instances/$INSTANCE"
fi
printf -v REMOTE_BASE_QUOTED '%q' "$REMOTE_BASE"

RSYNC_SSH="ssh -i ${SSH_KEY} -o StrictHostKeyChecking=accept-new"

if [[ -n "$INSTANCE" ]]; then
  ssh -i "$SSH_KEY" -o StrictHostKeyChecking=accept-new "$HOST" \
    "env INSTANCE=$INSTANCE REMOTE_BASE=$REMOTE_BASE_QUOTED bash -s" <<'PREFLIGHT_EOF'
set -euo pipefail
if ! sudo test -f "/etc/naoki/nknode-$INSTANCE.env"; then
  echo "Missing /etc/naoki/nknode-$INSTANCE.env; copy and edit source/metalnode/systemd/nknode-instance.env.example first" >&2
  exit 1
fi
sudo mkdir -p "$REMOTE_BASE"
sudo chown "$(id -un):$(id -gn)" "$REMOTE_BASE"
PREFLIGHT_EOF
else
ssh -i "$SSH_KEY" -o StrictHostKeyChecking=accept-new "$HOST" \
  'sudo mkdir -p /opt/naoki && sudo chown ubuntu:ubuntu /opt/naoki'
fi

echo "==> rsync metalnode / naokipod / metalnode-scripts"
rsync -az --delete -e "$RSYNC_SSH" \
  --exclude '*.test' \
  "$ROOT/source/metalnode/" "$HOST:$REMOTE_BASE/metalnode/"
rsync -az --delete -e "$RSYNC_SSH" \
  "$ROOT/source/naokipod/" "$HOST:$REMOTE_BASE/naokipod/"
rsync -az --delete -e "$RSYNC_SSH" \
  "$ROOT/scripts/metalnode/" "$HOST:$REMOTE_BASE/metalnode-scripts/"
# metalnode and naokipod both `replace naokiagents/services/ecosystem => ../services/ecosystem`.
if [[ -n "$INSTANCE" ]]; then
ssh -i "$SSH_KEY" "$HOST" "mkdir -p $REMOTE_BASE_QUOTED/services"
else
ssh -i "$SSH_KEY" "$HOST" "mkdir -p $REMOTE_BASE/services"
fi
rsync -az --delete -e "$RSYNC_SSH" \
  "$ROOT/source/services/ecosystem/" "$HOST:$REMOTE_BASE/services/ecosystem/"

if [[ -n "$INSTANCE" ]]; then
  echo "==> remote instance build + cutover (instance=$INSTANCE)"
  ssh -i "$SSH_KEY" "$HOST" \
    "env INSTANCE=$INSTANCE REMOTE_BASE=$REMOTE_BASE_QUOTED bash -s" <<'INSTANCE_EOF'
set -euo pipefail
DATA_DIR="/var/lib/naoki-$INSTANCE"
ENV_FILE="/etc/naoki/nknode-$INSTANCE.env"
UNIT="nknode@$INSTANCE"
if ! sudo test -f "$ENV_FILE"; then
  echo "Missing $ENV_FILE; see source/metalnode/systemd/nknode-instance.env.example" >&2
  exit 1
fi

# Read values as data: systemd EnvironmentFile syntax is not a shell script.
read_env_value() {
  sudo python3 - "$ENV_FILE" "$1" <<'READ_ENV_PY'
import pathlib, re, shlex, sys
path, key = sys.argv[1:]
value = ''
for line in pathlib.Path(path).read_text().splitlines():
    match = re.match(r'\s*' + re.escape(key) + r'\s*=(.*)', line)
    if match:
        value = match[1].strip()
        if value.startswith(('"', "'")):
            parts = shlex.split(value)
            if len(parts) != 1:
                raise SystemExit(f'{key} must be a single path')
            value = parts[0]
print(value)
READ_ENV_PY
}

rewrite_pin() {
  sudo python3 - "$ENV_FILE" "$1" "$2" <<'REWRITE_PIN_PY'
import os, pathlib, re, tempfile, sys
path, key, value = sys.argv[1:]
if key not in ('NAOKI_INITRAMFS', 'NAOKI_INITRAMFS_SHA256', 'NAOKI_KERNEL_SHA256'):
    raise SystemExit('not an artifact pin')
p = pathlib.Path(path)
lines = p.read_bytes().splitlines(keepends=True)
pattern = re.compile(rb'[ \t]*' + key.encode() + rb'[ \t]*=')
replacement = f'{key}={value}'.encode()
found = False
for i, line in enumerate(lines):
    if pattern.match(line):
        ending = b'\r\n' if line.endswith(b'\r\n') else b'\n' if line.endswith(b'\n') else b''
        lines[i] = replacement + ending
        found = True
if not found:
    if lines and not lines[-1].endswith(b'\n'):
        lines[-1] += b'\n'
    lines.append(replacement + b'\n')
info = p.stat()
fd, tmp = tempfile.mkstemp(dir=p.parent, prefix=p.name + '.')
try:
    with os.fdopen(fd, 'wb') as out:
        out.write(b''.join(lines))
        os.fchown(out.fileno(), info.st_uid, info.st_gid)
        os.fchmod(out.fileno(), info.st_mode & 0o7777)
    os.replace(tmp, p)
finally:
    if os.path.exists(tmp):
        os.unlink(tmp)
REWRITE_PIN_PY
}

[[ "$(read_env_value NAOKI_METALNODE_DATA_DIR)" == "$DATA_DIR" ]] || {
  echo "NAOKI_METALNODE_DATA_DIR must be $DATA_DIR in $ENV_FILE" >&2
  exit 1
}
WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT
GO_TOOLCHAIN=go1.27.3
cd "$REMOTE_BASE/metalnode"
GOTOOLCHAIN=$GO_TOOLCHAIN go build -o "$WORK/nknode" .
sudo mkdir -p "$DATA_DIR/bin" "$DATA_DIR/art" "$DATA_DIR/rootfs-src"
sudo env CGO_ENABLED=0 GOOS=linux \
  GOTOOLCHAIN=$GO_TOOLCHAIN \
  HOME="$DATA_DIR/go" \
  GOPATH="$DATA_DIR/go/gopath" \
  GOMODCACHE="$DATA_DIR/go/pkg/mod" \
  GOCACHE="$DATA_DIR/go/cache" \
  go build -C "$REMOTE_BASE/naokipod" -o "$WORK/nkpod" .
for bin in "$WORK/nknode" "$WORK/nkpod"; do
  built=$(GOTOOLCHAIN=$GO_TOOLCHAIN go version "$bin" | awk '{print $2}')
  [ "$built" = "$GO_TOOLCHAIN" ] || { echo "$bin built with $built, want $GO_TOOLCHAIN" >&2; exit 1; }
done

(
  FC_VERSION=v1.17.0
  case "$(uname -m)" in
    x86_64|amd64) FC_ARCH=x86_64 ;;
    aarch64|arm64) FC_ARCH=aarch64 ;;
    *) echo "unsupported Firecracker architecture" >&2; exit 1 ;;
  esac
  FC_BIN="$DATA_DIR/bin/firecracker"
  if "$FC_BIN" --version 2>/dev/null | grep -qx "Firecracker ${FC_VERSION}" &&
     "$(dirname "$FC_BIN")/jailer" --version 2>/dev/null | grep -qx "Jailer ${FC_VERSION}"; then exit 0; fi
  FC_RELEASE_TMP="$(mktemp -d)"
  trap 'rm -rf "$FC_RELEASE_TMP"' EXIT
  cd "$FC_RELEASE_TMP"
  FC_ARCHIVE="firecracker-${FC_VERSION}-${FC_ARCH}.tgz"
  FC_RELEASE="https://github.com/firecracker-microvm/firecracker/releases/download/${FC_VERSION}"
  curl --proto '=https' --tlsv1.2 -fsSL "$FC_RELEASE/$FC_ARCHIVE" -o "$FC_ARCHIVE"
  curl --proto '=https' --tlsv1.2 -fsSL "$FC_RELEASE/$FC_ARCHIVE.sha256.txt" -o checksum.txt
  read -r FC_SHA FC_CHECKSUM_NAME < checksum.txt
  [[ "$FC_SHA" =~ ^[0-9a-fA-F]{64}$ ]]
  printf '%s  %s\n' "$FC_SHA" "$FC_ARCHIVE" | sha256sum -c -
  tar -xzf "$FC_ARCHIVE"
  FC_JAILER="release-${FC_VERSION}-${FC_ARCH}/jailer-${FC_VERSION}-${FC_ARCH}"
  "$FC_JAILER" --version | grep -qx "Jailer ${FC_VERSION}"
  FC_VMM="release-${FC_VERSION}-${FC_ARCH}/firecracker-${FC_VERSION}-${FC_ARCH}"
  "$FC_VMM" --version | grep -qx "Firecracker ${FC_VERSION}"
  sudo install -o root -g root -m 755 "$FC_VMM" "$FC_BIN.new"
  sudo mv -f "$FC_BIN.new" "$FC_BIN"
  # Rename on the destination filesystem; never overwrite an executing inode.
  sudo install -o root -g root -m 755 "$FC_JAILER" "$(dirname "$FC_BIN")/jailer.new"
  sudo mv -f "$(dirname "$FC_BIN")/jailer.new" "$(dirname "$FC_BIN")/jailer"
  "$FC_BIN" --version | grep -qx "Firecracker ${FC_VERSION}"
  "$(dirname "$FC_BIN")/jailer" --version | grep -qx "Jailer ${FC_VERSION}"
)

sudo install -o root -g root -m 755 "$WORK/nknode" "/usr/local/bin/nknode-$INSTANCE.new"
sudo mv -f "/usr/local/bin/nknode-$INSTANCE.new" "/usr/local/bin/nknode-$INSTANCE"
sudo install -o root -g root -m 755 "$WORK/nkpod" "$DATA_DIR/nkpod.new"
sudo mv -f "$DATA_DIR/nkpod.new" "$DATA_DIR/nkpod"
sudo cp -a "$REMOTE_BASE/metalnode/rootfs" "$DATA_DIR/rootfs-src/"

"$DATA_DIR/rootfs-src/rootfs/build-initramfs.sh" "$DATA_DIR/nkpod" "$WORK/art"
artifacts=("$WORK"/art/naoki-initramfs-*.cpio)
[[ ${#artifacts[@]} == 1 && -f "${artifacts[0]}" ]]
INITRAMFS="$DATA_DIR/art/$(basename "${artifacts[0]}")"
INITRAMFS_SHA="$(sha256sum "${artifacts[0]}" | awk '{print $1}')"
sudo install -o root -g root -m 444 "${artifacts[0]}" "$INITRAMFS.new"
sudo mv -f "$INITRAMFS.new" "$INITRAMFS"
rewrite_pin NAOKI_INITRAMFS "$INITRAMFS"
rewrite_pin NAOKI_INITRAMFS_SHA256 "$INITRAMFS_SHA"

KERNEL_SOURCE="$(read_env_value NAOKI_KERNEL_SOURCE)"
if [[ -n "$KERNEL_SOURCE" ]]; then
  sudo install -o root -g root -m 444 "$KERNEL_SOURCE" "$DATA_DIR/vmlinux.new"
  KERNEL_SHA="$(sudo sha256sum "$DATA_DIR/vmlinux.new" | awk '{print $1}')"
  sudo mv -f "$DATA_DIR/vmlinux.new" "$DATA_DIR/vmlinux"
  rewrite_pin NAOKI_KERNEL_SHA256 "$KERNEL_SHA"
fi

sudo install -m 644 "$REMOTE_BASE/metalnode/systemd/nknode@.service" /etc/systemd/system/nknode@.service
sudo systemctl daemon-reload
WAS_ACTIVE=0
if sudo systemctl is-active --quiet "$UNIT"; then WAS_ACTIVE=1; fi
sudo systemctl enable --now "$UNIT"
if [[ "$WAS_ACTIVE" == 1 ]]; then sudo systemctl restart "$UNIT"; fi
sudo systemctl --no-pager --full status "$UNIT" | head -25 || true
sudo tail -n 40 "$DATA_DIR/nknode.log" || true
INSTANCE_EOF
  echo "Deploy OK → $HOST (instance=$INSTANCE)"
  exit 0
fi

echo "==> remote build + cutover (mode=$MODE)"
ssh -i "$SSH_KEY" "$HOST" env MODE="$MODE" bash -s <<'EOF'
set -euo pipefail
MODE="${MODE:-cloud}"

# Build first: a failed build must not leave the running node stopped.
# The host's apt Go only bootstraps: GOTOOLCHAIN pins the toolchain that compiles what we ship.
GO_TOOLCHAIN=go1.27.3
cd /opt/naoki/metalnode
GOTOOLCHAIN=$GO_TOOLCHAIN go build -o /tmp/nknode .
sudo mkdir -p /var/lib/naoki /etc/naoki
sudo env CGO_ENABLED=0 GOOS=linux \
  GOTOOLCHAIN=$GO_TOOLCHAIN \
  HOME=/var/lib/naoki/go \
  GOPATH=/var/lib/naoki/go/gopath \
  GOMODCACHE=/var/lib/naoki/go/pkg/mod \
  GOCACHE=/var/lib/naoki/go/cache \
  go build -C /opt/naoki/naokipod -o /tmp/nkpod .
for bin in /tmp/nknode /tmp/nkpod; do
  built=$(GOTOOLCHAIN=$GO_TOOLCHAIN go version "$bin" | awk '{print $2}')
  [ "$built" = "$GO_TOOLCHAIN" ] || { echo "$bin built with $built, want $GO_TOOLCHAIN" >&2; exit 1; }
done

# Verify the official, architecture-specific release before the existing cutover.
# Replace both binaries by rename; running VMs retain their executing inode.
(
  FC_VERSION=v1.17.0
  case "$(uname -m)" in
    x86_64|amd64) FC_ARCH=x86_64 ;;
    aarch64|arm64) FC_ARCH=aarch64 ;;
    *) echo "unsupported Firecracker architecture" >&2; exit 1 ;;
  esac
  FC_BIN="$(command -v firecracker || printf /usr/local/bin/firecracker)"
  if "$FC_BIN" --version 2>/dev/null | grep -qx "Firecracker ${FC_VERSION}" &&
     "$(dirname "$FC_BIN")/jailer" --version 2>/dev/null | grep -qx "Jailer ${FC_VERSION}"; then exit 0; fi
  FC_RELEASE_TMP="$(mktemp -d)"
  trap 'rm -rf "$FC_RELEASE_TMP"' EXIT
  cd "$FC_RELEASE_TMP"
  FC_ARCHIVE="firecracker-${FC_VERSION}-${FC_ARCH}.tgz"
  FC_RELEASE="https://github.com/firecracker-microvm/firecracker/releases/download/${FC_VERSION}"
  curl --proto '=https' --tlsv1.2 -fsSL "$FC_RELEASE/$FC_ARCHIVE" -o "$FC_ARCHIVE"
  curl --proto '=https' --tlsv1.2 -fsSL "$FC_RELEASE/$FC_ARCHIVE.sha256.txt" -o checksum.txt
  read -r FC_SHA FC_CHECKSUM_NAME < checksum.txt
  [[ "$FC_SHA" =~ ^[0-9a-fA-F]{64}$ ]]
  printf '%s  %s\n' "$FC_SHA" "$FC_ARCHIVE" | sha256sum -c -
  tar -xzf "$FC_ARCHIVE"
  FC_JAILER="release-${FC_VERSION}-${FC_ARCH}/jailer-${FC_VERSION}-${FC_ARCH}"
  "$FC_JAILER" --version | grep -qx "Jailer ${FC_VERSION}"
  FC_VMM="release-${FC_VERSION}-${FC_ARCH}/firecracker-${FC_VERSION}-${FC_ARCH}"
  "$FC_VMM" --version | grep -qx "Firecracker ${FC_VERSION}"
  sudo install -o root -g root -m 755 "$FC_VMM" "$FC_BIN.new"
  sudo mv -f "$FC_BIN.new" "$FC_BIN"
  # Rename on the destination filesystem; never overwrite an executing inode.
  sudo install -o root -g root -m 755 "$FC_JAILER" "$(dirname "$FC_BIN")/jailer.new"
  sudo mv -f "$(dirname "$FC_BIN")/jailer.new" "$(dirname "$FC_BIN")/jailer"
  "$FC_BIN" --version | grep -qx "Firecracker ${FC_VERSION}"
  "$(dirname "$FC_BIN")/jailer" --version | grep -qx "Jailer ${FC_VERSION}"
)

# Stop anything on 8090 / legacy units.
for old in naoki-node-agent wspnode nknode; do
  sudo systemctl stop "$old" 2>/dev/null || true
  sudo systemctl disable "$old" 2>/dev/null || true
done
sudo fuser -k 8090/tcp 2>/dev/null || true
sleep 1
for pidf in /var/lib/naoki/node-agent.pid /var/lib/naoki/wspnode.pid /var/lib/naoki/nknode.pid; do
  if [[ -f "$pidf" ]]; then
    sudo kill "$(cat "$pidf")" 2>/dev/null || true
    sudo rm -f "$pidf"
  fi
done

# Drop legacy trees (product now lives under metalnode/naokipod).
sudo rm -rf /opt/naoki/microvm /opt/naoki/wsp
# Old binaries
sudo rm -f /usr/local/bin/naoki-node-agent /usr/local/bin/wspnode /usr/local/bin/wsppod
sudo rm -f /var/lib/naoki/guest-agent /var/lib/naoki/wsppod

sudo install -m 755 /tmp/nknode /usr/local/bin/nknode
sudo install -m 755 /tmp/nkpod /var/lib/naoki/nkpod


# Env: migrate legacy → nknode.env, then refresh paths from example keys we care about.
if [[ -f /etc/naoki/node-agent.env && ! -f /etc/naoki/nknode.env ]]; then
  sudo mv /etc/naoki/node-agent.env /etc/naoki/nknode.env
fi
if [[ ! -f /etc/naoki/nknode.env ]]; then
  sudo cp /opt/naoki/metalnode/systemd/nknode.env.example /etc/naoki/nknode.env
  sudo chmod 640 /etc/naoki/nknode.env
fi
# Ensure rootfs / naokipod src paths point at new layout (idempotent).
sudo sed -i \
  -e 's|^NAOKI_MICROVM_SCRIPTS=.*|NAOKI_METALNODE_ROOTFS=/opt/naoki/metalnode/rootfs|' \
  -e 's|^NAOKI_WSPNODE_ROOTFS=.*|NAOKI_METALNODE_ROOTFS=/opt/naoki/metalnode/rootfs|' \
  -e 's|^NAOKI_METALNODE_ROOTFS=.*|NAOKI_METALNODE_ROOTFS=/opt/naoki/metalnode/rootfs|' \
  -e 's|^NAOKI_WSPPOD_SRC=.*|NAOKI_NAOKIPOD_SRC=/opt/naoki/naokipod|' \
  -e 's|^NAOKI_NAOKIPOD_SRC=.*|NAOKI_NAOKIPOD_SRC=/opt/naoki/naokipod|' \
  -e 's|^NAOKI_NODE_AGENT_ADDR=|NAOKI_METALNODE_ADDR=|' \
  -e 's|^NAOKI_WSPNODE_ADDR=|NAOKI_METALNODE_ADDR=|' \
  /etc/naoki/nknode.env
sudo grep -q '^NAOKI_METALNODE_ROOTFS=' /etc/naoki/nknode.env || \
  echo 'NAOKI_METALNODE_ROOTFS=/opt/naoki/metalnode/rootfs' | sudo tee -a /etc/naoki/nknode.env >/dev/null
sudo grep -q '^NAOKI_NAOKIPOD_SRC=' /etc/naoki/nknode.env || \
  echo 'NAOKI_NAOKIPOD_SRC=/opt/naoki/naokipod' | sudo tee -a /etc/naoki/nknode.env >/dev/null

if [[ "$MODE" == "cloud" ]]; then
  TS_IP="$(tailscale ip -4 2>/dev/null || true)"
  if [[ -z "$TS_IP" ]]; then
    echo "warn: no Tailscale IPv4 — leaving NAOKI_METALNODE_ADDR as in env file" >&2
  else
    if sudo grep -q '^NAOKI_METALNODE_ADDR=' /etc/naoki/nknode.env; then
      sudo sed -i "s|^NAOKI_METALNODE_ADDR=.*|NAOKI_METALNODE_ADDR=${TS_IP}:8090|" /etc/naoki/nknode.env
    else
      echo "NAOKI_METALNODE_ADDR=${TS_IP}:8090" | sudo tee -a /etc/naoki/nknode.env >/dev/null
    fi
    if sudo grep -q '^NAOKI_NODE_PUBLISH_HOST=' /etc/naoki/nknode.env; then
      sudo sed -i "s|^NAOKI_NODE_PUBLISH_HOST=.*|NAOKI_NODE_PUBLISH_HOST=${TS_IP}|" /etc/naoki/nknode.env
    else
      echo "NAOKI_NODE_PUBLISH_HOST=${TS_IP}" | sudo tee -a /etc/naoki/nknode.env >/dev/null
    fi
    echo "cloud: nknode on ${TS_IP}:8090"
  fi
fi

# The env file is 0640 root: the checks above used to run grep without sudo, always "miss",
# and append the keys again on every deploy. Keep the last value of each key (idempotent).
sudo sh -c "awk '/^[A-Z_][A-Z0-9_]*=/ { split(\$0, kv, \"=\"); last[kv[1]] = NR; key[NR] = kv[1] } { line[NR] = \$0 }
  END { for (i = 1; i <= NR; i++) if (!(i in key) || last[key[i]] == i) print line[i] }' /etc/naoki/nknode.env > /etc/naoki/nknode.env.dedup &&
  cat /etc/naoki/nknode.env.dedup > /etc/naoki/nknode.env && rm -f /etc/naoki/nknode.env.dedup"

sudo install -m 644 /opt/naoki/metalnode/systemd/nknode.service /etc/systemd/system/nknode.service
# Docker no longer feeds rootfs templates; keep what is left of it from growing.
if command -v docker >/dev/null 2>&1; then
  sudo install -m 644 /opt/naoki/metalnode/systemd/naoki-docker-gc.service /etc/systemd/system/naoki-docker-gc.service
  sudo install -m 644 /opt/naoki/metalnode/systemd/naoki-docker-gc.timer /etc/systemd/system/naoki-docker-gc.timer
fi
# Point EnvironmentFile correctly (already in unit); remove legacy unit files if present.
sudo rm -f /etc/systemd/system/naoki-node-agent.service /etc/systemd/system/wspnode.service
sudo systemctl daemon-reload
sudo systemctl enable nknode
if [[ -f /etc/systemd/system/naoki-docker-gc.timer ]]; then
  sudo systemctl enable --now naoki-docker-gc.timer
fi
sudo systemctl restart nknode
sleep 1
sudo systemctl --no-pager --full status nknode | head -25 || true # head closes the pipe early (SIGPIPE under pipefail)

echo "--- env ---"
sudo grep -E '^(NAOKI_METALNODE_|NAOKI_NAOKIPOD_|NAOKI_NODE_PUBLISH)' /etc/naoki/nknode.env || true
echo "--- healthz ---"
ADDR="$(sudo grep '^NAOKI_METALNODE_ADDR=' /etc/naoki/nknode.env | tail -1 | cut -d= -f2-)"
HEALTHZ_DEADLINE=$((SECONDS + 60))
while true; do
  HEALTHZ_REMAINING=$((HEALTHZ_DEADLINE - SECONDS))
  if (( HEALTHZ_REMAINING <= 0 )); then
    echo "nknode healthz did not become ready within 60 seconds" >&2
    exit 1
  fi
  if (( HEALTHZ_REMAINING > 3 )); then HEALTHZ_REMAINING=3; fi
  if curl -fsS --connect-timeout 3 --max-time "$HEALTHZ_REMAINING" "http://${ADDR}/healthz"; then
    break
  fi
  HEALTHZ_REMAINING=$((HEALTHZ_DEADLINE - SECONDS))
  if (( HEALTHZ_REMAINING > 3 )); then HEALTHZ_REMAINING=3; fi
  if (( HEALTHZ_REMAINING > 0 )) && curl -fsS --connect-timeout 3 --max-time "$HEALTHZ_REMAINING" http://127.0.0.1:8090/healthz; then
    break
  fi
  if (( SECONDS < HEALTHZ_DEADLINE )); then
    HEALTHZ_REMAINING=$((HEALTHZ_DEADLINE - SECONDS))
    if (( HEALTHZ_REMAINING > 2 )); then HEALTHZ_REMAINING=2; fi
    sleep "$HEALTHZ_REMAINING"
  fi
done
echo
echo "--- layout ---"
ls -la /opt/naoki/
command -v nknode; ls -la /usr/local/bin/nknode /var/lib/naoki/nkpod
EOF

echo "Deploy OK → $HOST ($MODE)"
