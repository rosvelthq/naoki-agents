#!/usr/bin/env bash
# Rsync microvm tree to the OVH Rise and rebuild node-agent.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../../.." && pwd)"
HOST="${NAOKI_OVH_HOST:-ubuntu@node.example.com}"
SSH_KEY="${NAOKI_OVH_SSH_KEY:-$HOME/.ssh/id_ed25519_example_stage_ca}"
REMOTE_DIR="${NAOKI_OVH_REMOTE_DIR:-/opt/naoki/microvm}"

RSYNC_SSH="ssh -i ${SSH_KEY} -o StrictHostKeyChecking=accept-new"

ssh -i "$SSH_KEY" -o StrictHostKeyChecking=accept-new "$HOST" \
  'sudo mkdir -p /opt/naoki && sudo chown ubuntu:ubuntu /opt/naoki'

rsync -az --delete -e "$RSYNC_SSH" \
  "$ROOT/tools/microvm/" \
  "$HOST:$REMOTE_DIR/"

ssh -i "$SSH_KEY" "$HOST" bash -s <<'EOF'
set -euo pipefail
cd /opt/naoki/microvm/node-agent
go build -o /tmp/naoki-node-agent .
sudo install -m 755 /tmp/naoki-node-agent /usr/local/bin/naoki-node-agent
echo "node-agent $(/usr/local/bin/naoki-node-agent 2>&1 | head -1 || true) installed"
EOF

echo "Deploy OK → $HOST:$REMOTE_DIR"
