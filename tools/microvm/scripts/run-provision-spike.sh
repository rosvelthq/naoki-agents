#!/usr/bin/env bash
# One-case provisioning spike: local registry image -> node-agent -> microvm adapter smoke.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../../.." && pwd)"
REGISTRY="${NAOKI_OCI_REGISTRY:-127.0.0.1:11032}"
IMAGE="${NAOKI_MICROVM_SMOKE_IMAGE:-${REGISTRY}/naoki/dev/naoki-build:spike}"
NODE_URL="${NAOKI_MICROVM_NODE_URL:-http://127.0.0.1:8090}"
LIMA="${LIMA_INSTANCE:-firecracker-naoki}"

echo "==> 1) Local registry"
cd "$ROOT"
docker compose up -d compose-registry
for i in $(seq 1 30); do
  if curl -fsS "http://${REGISTRY}/v2/" >/dev/null 2>&1; then
    break
  fi
  sleep 1
done
curl -fsS "http://${REGISTRY}/v2/" >/dev/null

echo "==> 2) Push spike image to registry"
docker pull alpine:3.20
docker tag alpine:3.20 "$IMAGE"
docker push "$IMAGE"

echo "==> 3) Ensure Lima VM"
if ! limactl list | awk '{print $1}' | grep -qx "$LIMA"; then
  limactl start --name="$LIMA" --tty=false "$ROOT/tools/microvm/lima/firecracker-naoki.yaml"
fi
if ! limactl list | awk '$1=="'"$LIMA"'" {print $2}' | grep -qx Running; then
  limactl start "$LIMA"
fi

echo "==> 4) Start node-agent inside Lima"
limactl shell "$LIMA" -- bash -lc '
  set -euo pipefail
  sudo apt-get install -y dnsmasq socat iproute2 iptables 2>/dev/null || true
  sudo systemctl disable --now dnsmasq 2>/dev/null || true
  export NAOKI_MICROVM_SCRIPTS=/naoki/ovh-investigation/tools/microvm/scripts
  cd /naoki/ovh-investigation/tools/microvm/node-agent
  go build -o /tmp/naoki-node-agent .
  sudo install -m 755 /tmp/naoki-node-agent /usr/local/bin/naoki-node-agent
  sudo mkdir -p /var/lib/naoki /etc/docker
  if ! grep -q host.lima.internal:11032 /etc/docker/daemon.json 2>/dev/null; then
    echo "{\"insecure-registries\":[\"host.lima.internal:11032\",\"127.0.0.1:11032\"]}" | sudo tee /etc/docker/daemon.json >/dev/null
    sudo systemctl restart docker
    sleep 2
  fi
  if pgrep -x naoki-node-agen >/dev/null 2>&1; then
    sudo fuser -k 8090/tcp 2>/dev/null || true
    sleep 1
  fi
  sudo env NAOKI_MICROVM_SCRIPTS=/naoki/ovh-investigation/tools/microvm/scripts NAOKI_NODE_AGENT_ADDR=":8090" \
    sh -c "nohup /usr/local/bin/naoki-node-agent >> /var/lib/naoki/node-agent.log 2>&1 & echo \$! | sudo tee /var/lib/naoki/node-agent.pid >/dev/null"
  sleep 1
  curl -fsS http://127.0.0.1:8090/healthz
'

echo "==> 5) microvm adapter smoke (registry image)"
cd "$ROOT/source/service/adapters/environments/microvm"
NAOKI_MICROVM_SMOKE=1 \
NAOKI_MICROVM_NODE_URL="$NODE_URL" \
NAOKI_MICROVM_SMOKE_IMAGE="host.lima.internal:11032/naoki/dev/naoki-build:spike" \
go test -count=1 -v -run TestSmokeLocalNodeAgent

echo "==> OK — provisioning spike passed"
