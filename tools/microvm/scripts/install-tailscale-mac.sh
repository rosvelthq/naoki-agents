#!/usr/bin/env bash
# Tailscale on Mac — same tailnet as naoki-node-1 (OVH Rise).
# Requires one interactive sudo (daemon + login).
set -euo pipefail

if ! command -v tailscale >/dev/null 2>&1; then
  brew install tailscale
fi

echo "Starting tailscaled (sudo)…"
sudo brew services start tailscale
sleep 2

echo "Join tailnet (browser login if prompted)…"
sudo tailscale up --accept-routes --hostname="${TAILSCALE_HOSTNAME:-dev-mac}"

echo "Mac Tailscale IP:"
tailscale ip -4
echo "Ping node:"
ping -c 2 100.64.0.10 || true
curl -fsS http://100.64.0.10:8090/healthz && echo " node-agent OK"
