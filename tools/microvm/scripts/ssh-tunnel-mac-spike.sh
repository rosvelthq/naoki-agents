#!/usr/bin/env bash
# Mac scaffolding: reach OVH node-agent, preview ports, and reverse registry.
# NOT production — replace with Tailscale + real publish host.
set -euo pipefail

SSH_KEY="${NAOKI_OVH_SSH_KEY:-$HOME/.ssh/id_ed25519_example_stage_ca}"
HOST="${NAOKI_OVH_HOST:-ubuntu@node.example.com}"

# Kill prior spike tunnel to same host (best effort)
pgrep -f "ssh -i ${SSH_KEY}.*${HOST}" | xargs kill 2>/dev/null || true
sleep 0.3

exec ssh -i "$SSH_KEY" \
  -o StrictHostKeyChecking=accept-new \
  -o ExitOnForwardFailure=yes \
  -o ServerAliveInterval=30 \
  -o ServerAliveCountMax=3 \
  -f -N \
  -L 8091:127.0.0.1:8090 \
  -L 18000:127.0.0.1:18000 \
  -L 18001:127.0.0.1:18001 \
  -L 18002:127.0.0.1:18002 \
  -L 18003:127.0.0.1:18003 \
  -L 18004:127.0.0.1:18004 \
  -R 11032:127.0.0.1:11032 \
  "$HOST"
