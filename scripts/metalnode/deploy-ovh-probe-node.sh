#!/usr/bin/env bash
# A second nknode on the OVH Rise, beside the live one and touching none of it.
#
# Why this is not deploy-ovh-node.sh with different arguments: that script stops
# nknode, kills whatever holds 8090, removes /opt/naoki trees and overwrites
# /usr/local/bin/nknode. It is a cutover. This is a probe.
#
# Everything a node owns is duplicated, because the two nodes share a host and
# nothing else:
#
#   port          8091            (live: 8090)
#   binary        nknode-probe    (live: nknode)
#   unit          nknode-probe    (live: nknode)
#   env file      nknode-probe.env
#   source tree   /opt/naoki-probe
#   data dir      /var/lib/naoki-probe   ← vms/, rootfs templates, state.json
#   subnets       10.58.x.0/24    (live: 10.57.x.0/24)
#   host ports    19000-19999     (live: default range)
#
# The last three are the ones that bite. The reconciler removes directories
# under <data dir>/vms it does not recognise, so a shared data dir means each
# node tears down the other's machines. And each node allocates subnet octets
# from its own in-memory view, so a shared prefix hands the same /24 to two
# bridges and the second `ip addr add` loses.
#
#   deploy-ovh-probe-node.sh            install / update the probe
#   deploy-ovh-probe-node.sh --teardown remove it, leaving the live node alone
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
HOST="${NAOKI_OVH_HOST:-ubuntu@naoki-node-1}"
SSH_KEY="${NAOKI_OVH_SSH_KEY:-$HOME/.ssh/id_ed25519_example_stage_ca}"

PROBE_BASE=/opt/naoki-probe
PROBE_DATA=/var/lib/naoki-probe
PROBE_PORT="${NAOKI_PROBE_PORT:-8091}"
PROBE_SUBNET="${NAOKI_PROBE_SUBNET:-10.58}"
PROBE_PORT_MIN="${NAOKI_PROBE_PORT_MIN:-19000}"
PROBE_PORT_MAX="${NAOKI_PROBE_PORT_MAX:-19999}"

if [[ "$PROBE_PORT" == "8090" || "$PROBE_SUBNET" == "10.57" ]]; then
  echo "refusing: those are the live node's port and subnet" >&2
  exit 1
fi

SSH=(ssh -i "$SSH_KEY" -o StrictHostKeyChecking=accept-new "$HOST")
RSYNC_SSH="ssh -i ${SSH_KEY} -o StrictHostKeyChecking=accept-new"

if [[ "${1:-}" == "--teardown" ]]; then
  "${SSH[@]}" bash -s <<'EOF'
set -euo pipefail
sudo systemctl stop nknode-probe 2>/dev/null || true
sudo systemctl disable nknode-probe 2>/dev/null || true
sudo rm -f /etc/systemd/system/nknode-probe.service /etc/naoki/nknode-probe.env
sudo rm -f /usr/local/bin/nknode-probe
sudo rm -rf /opt/naoki-probe /var/lib/naoki-probe
sudo systemctl daemon-reload
echo "probe removed; live node untouched:"
systemctl is-active nknode || true
EOF
  exit 0
fi

echo "==> rsync sources into $PROBE_BASE (the live /opt/naoki is not an rsync target)"
"${SSH[@]}" "sudo mkdir -p $PROBE_BASE/services/ecosystem $PROBE_DATA && sudo chown -R ubuntu:ubuntu $PROBE_BASE $PROBE_DATA"
rsync -az --delete -e "$RSYNC_SSH" --exclude '*.test' \
  "$ROOT/source/metalnode/" "$HOST:$PROBE_BASE/metalnode/"
rsync -az --delete -e "$RSYNC_SSH" \
  "$ROOT/source/naokipod/" "$HOST:$PROBE_BASE/naokipod/"
# metalnode and naokipod replace naokiagents/services/ecosystem with ../services/ecosystem,
# so the contract has to sit beside them in the probe tree too.
rsync -az --delete -e "$RSYNC_SSH" --exclude 'testdata' \
  "$ROOT/source/services/ecosystem/" "$HOST:$PROBE_BASE/services/ecosystem/"

"${SSH[@]}" env \
  PROBE_PORT="$PROBE_PORT" PROBE_SUBNET="$PROBE_SUBNET" \
  PROBE_PORT_MIN="$PROBE_PORT_MIN" PROBE_PORT_MAX="$PROBE_PORT_MAX" \
  bash -s <<'EOF'
set -euo pipefail
PROBE_BASE=/opt/naoki-probe
PROBE_DATA=/var/lib/naoki-probe

# Never the live binary name, never the live unit, never the live env file.
cd "$PROBE_BASE/metalnode"
GOTOOLCHAIN=go1.27.3 go build -o /tmp/nknode-probe .
sudo install -m 755 /tmp/nknode-probe /usr/local/bin/nknode-probe

sudo mkdir -p "$PROBE_DATA" /etc/naoki

# The kernel is the one thing a fresh data dir cannot build for itself. Copy it;
# never move it, and never symlink into the live tree.
if [[ ! -f "$PROBE_DATA/vmlinux" ]]; then
  sudo cp /var/lib/naoki/vmlinux "$PROBE_DATA/vmlinux"
fi

ADDR_HOST="$(tailscale ip -4 2>/dev/null || echo 127.0.0.1)"
sudo tee /etc/naoki/nknode-probe.env >/dev/null <<ENV
NAOKI_METALNODE_DATA_DIR=$PROBE_DATA
NAOKI_METALNODE_STATE=$PROBE_DATA/state.json
NAOKI_METALNODE_SUBNET_PREFIX=$PROBE_SUBNET
NAOKI_METALNODE_ROOTFS=$PROBE_BASE/metalnode/rootfs
NAOKI_NAOKIPOD_SRC=$PROBE_BASE/naokipod
NAOKI_METALNODE_ADDR=${ADDR_HOST}:$PROBE_PORT
NAOKI_NODE_PUBLISH_HOST=${ADDR_HOST}
NAOKI_NODE_PUBLISH_PORT_MIN=$PROBE_PORT_MIN
NAOKI_NODE_PUBLISH_PORT_MAX=$PROBE_PORT_MAX
NAOKI_ROOTFS_TEMPLATE_MAX_COUNT=4
NAOKI_ROOTFS_TEMPLATE_MAX_BYTES=17179869184
ENV
sudo chmod 640 /etc/naoki/nknode-probe.env

sudo tee /etc/systemd/system/nknode-probe.service >/dev/null <<'UNIT'
[Unit]
Description=Naoki nknode PROBE (second instance; not the live node)
After=network-online.target docker.service
Wants=network-online.target

[Service]
Type=simple
EnvironmentFile=-/etc/naoki/nknode-probe.env
ExecStart=/usr/local/bin/nknode-probe serve
KillMode=process
Restart=on-failure
RestartSec=3
LimitNOFILE=65536

[Install]
WantedBy=multi-user.target
UNIT

sudo systemctl daemon-reload
sudo systemctl enable nknode-probe
sudo systemctl restart nknode-probe
sleep 2

echo "--- probe ---"
sudo systemctl --no-pager --full status nknode-probe | head -12
curl -fsS --connect-timeout 3 "http://127.0.0.1:${PROBE_PORT}/healthz" && echo
echo "--- the live node, which this run must not have touched ---"
systemctl is-active nknode
curl -fsS --connect-timeout 3 http://127.0.0.1:8090/healthz && echo
ls -la /usr/local/bin/nknode /usr/local/bin/nknode-probe
EOF

echo "Probe deployed → $HOST  (probe :$PROBE_PORT, live :8090 untouched)"
