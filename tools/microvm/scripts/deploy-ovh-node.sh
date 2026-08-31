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

# Prebuild guest-agent so boots under systemd never need a cold `go` toolchain path.
sudo mkdir -p /var/lib/naoki
sudo env CGO_ENABLED=0 GOOS=linux \
  HOME=/var/lib/naoki/go \
  GOPATH=/var/lib/naoki/go/gopath \
  GOMODCACHE=/var/lib/naoki/go/pkg/mod \
  GOCACHE=/var/lib/naoki/go/cache \
  go build -C /opt/naoki/microvm/guest-agent -o /var/lib/naoki/guest-agent .
sudo chmod 755 /var/lib/naoki/guest-agent

if [[ -f /opt/naoki/microvm/ovh/naoki-node-agent.service ]]; then
  sudo install -m 644 /opt/naoki/microvm/ovh/naoki-node-agent.service /etc/systemd/system/naoki-node-agent.service
  sudo systemctl daemon-reload
fi
sudo systemctl restart naoki-node-agent
sudo systemctl --no-pager --full status naoki-node-agent | head -20
curl -fsS --connect-timeout 3 http://100.64.0.10:8090/healthz || curl -fsS --connect-timeout 3 http://127.0.0.1:8090/healthz
echo
EOF

echo "Deploy OK → $HOST:$REMOTE_DIR"
