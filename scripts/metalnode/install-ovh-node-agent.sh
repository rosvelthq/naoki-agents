#!/usr/bin/env bash
# Install systemd unit + env file for nknode on the OVH Rise.
# Run ON the server (or via: ssh … 'bash -s' < install-ovh-node-agent.sh)
set -euo pipefail

MODE="${1:-spike}" # spike | cloud
SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
# Prefer deployed tree; fall back to repo checkout path used by rsync layout.
SYSTEMD_DIR="${NAOKI_METALNODE_SYSTEMD:-/opt/naoki/metalnode/systemd}"
if [[ ! -d "$SYSTEMD_DIR" ]]; then
  SYSTEMD_DIR="$(cd "$SCRIPT_DIR/../../source/metalnode/systemd" && pwd)"
fi

sudo mkdir -p /etc/naoki
if [[ ! -f /etc/naoki/nknode.env ]]; then
  sudo cp "$SYSTEMD_DIR/nknode.env.example" /etc/naoki/nknode.env
  sudo chmod 640 /etc/naoki/nknode.env
fi
# Migrate legacy env filename once.
if [[ -f /etc/naoki/node-agent.env && ! -f /etc/naoki/nknode.env ]]; then
  sudo mv /etc/naoki/node-agent.env /etc/naoki/nknode.env
fi

if [[ "$MODE" == "cloud" ]]; then
  TS_IP="$(tailscale ip -4 2>/dev/null || true)"
  if [[ -z "$TS_IP" ]]; then
    echo "error: tailscale has no IPv4 — run install-tailscale-ovh.sh first" >&2
    exit 1
  fi
  sudo sed -i "s|^NAOKI_METALNODE_ADDR=.*|NAOKI_METALNODE_ADDR=${TS_IP}:8090|" /etc/naoki/nknode.env
  sudo sed -i "s|^NAOKI_NODE_PUBLISH_HOST=.*|NAOKI_NODE_PUBLISH_HOST=${TS_IP}|" /etc/naoki/nknode.env
  echo "cloud mode: nknode + publish on ${TS_IP}"
fi

if [[ -f /var/lib/naoki/node-agent.pid ]]; then
  sudo kill "$(cat /var/lib/naoki/node-agent.pid)" 2>/dev/null || true
fi
sudo fuser -k 8090/tcp 2>/dev/null || true
sleep 1

sudo cp "$SYSTEMD_DIR/nknode.service" /etc/systemd/system/nknode.service
sudo systemctl daemon-reload
sudo systemctl disable --now naoki-node-agent 2>/dev/null || true
sudo systemctl enable nknode
sudo systemctl restart nknode
sleep 1
sudo systemctl is-active nknode
AGENT_ADDR="$(grep '^NAOKI_METALNODE_ADDR=' /etc/naoki/nknode.env | cut -d= -f2)"
curl -fsS "http://${AGENT_ADDR}/healthz" && echo
