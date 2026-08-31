#!/usr/bin/env bash
# Install systemd unit + env file for node-agent on the OVH Rise.
# Run ON the server (or via: ssh … 'bash -s' < install-ovh-node-agent.sh)
set -euo pipefail

MODE="${1:-spike}" # spike | cloud
SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
OVH_DIR="$(cd "$SCRIPT_DIR/../ovh" && pwd)"

sudo mkdir -p /etc/naoki
if [[ ! -f /etc/naoki/node-agent.env ]]; then
  sudo cp "$OVH_DIR/node-agent.env.example" /etc/naoki/node-agent.env
  sudo chmod 640 /etc/naoki/node-agent.env
fi

if [[ "$MODE" == "cloud" ]]; then
  TS_IP="$(tailscale ip -4 2>/dev/null || true)"
  if [[ -z "$TS_IP" ]]; then
    echo "error: tailscale has no IPv4 — run install-tailscale-ovh.sh first" >&2
    exit 1
  fi
  sudo sed -i "s|^NAOKI_NODE_AGENT_ADDR=.*|NAOKI_NODE_AGENT_ADDR=${TS_IP}:8090|" /etc/naoki/node-agent.env
  sudo sed -i "s|^NAOKI_NODE_PUBLISH_HOST=.*|NAOKI_NODE_PUBLISH_HOST=${TS_IP}|" /etc/naoki/node-agent.env
  echo "cloud mode: agent + publish on ${TS_IP}"
fi

# Stop manual spike process if present
if [[ -f /var/lib/naoki/node-agent.pid ]]; then
  sudo kill "$(cat /var/lib/naoki/node-agent.pid)" 2>/dev/null || true
fi
sudo fuser -k 8090/tcp 2>/dev/null || true
sleep 1

sudo cp "$OVH_DIR/naoki-node-agent.service" /etc/systemd/system/naoki-node-agent.service
sudo systemctl daemon-reload
sudo systemctl enable naoki-node-agent
sudo systemctl restart naoki-node-agent
sleep 1
sudo systemctl is-active naoki-node-agent
AGENT_ADDR="$(grep '^NAOKI_NODE_AGENT_ADDR=' /etc/naoki/node-agent.env | cut -d= -f2)"
curl -fsS "http://${AGENT_ADDR}/healthz" && echo
