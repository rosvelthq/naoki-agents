#!/usr/bin/env bash
# Image build via microVM: BASE → guest IMAGE.BUILD → capture → local registry.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../../.." && pwd)"
REGISTRY="${NAOKI_OCI_REGISTRY:-127.0.0.1:11032}"
PUSH_REGISTRY="${NAOKI_OCI_PUSH_REGISTRY:-host.lima.internal:11032}"
NODE_URL="${NAOKI_MICROVM_NODE_URL:-http://127.0.0.1:8090}"
LIMA="${LIMA_INSTANCE:-firecracker-naoki}"
FP="$(python3 -c 'print("a"*64)')" # disposable spike fingerprint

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

echo "==> 2) Redeploy node-agent (image-build API)"
limactl shell "$LIMA" -- bash -lc '
  set -euo pipefail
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
  if pgrep -x naoki-node-agen >/dev/null 2>&1 || pgrep -f /usr/local/bin/naoki-node-agent >/dev/null 2>&1; then
    sudo fuser -k 8090/tcp 2>/dev/null || true
    sleep 1
  fi
  sudo env NAOKI_MICROVM_SCRIPTS=/naoki/ovh-investigation/tools/microvm/scripts NAOKI_NODE_AGENT_ADDR=":8090" \
    sh -c "nohup /usr/local/bin/naoki-node-agent >> /var/lib/naoki/node-agent.log 2>&1 & echo \$! | sudo tee /var/lib/naoki/node-agent.pid >/dev/null"
  sleep 1
  curl -fsS http://127.0.0.1:8090/healthz
'

echo "==> 3) Build alpine + touch marker inside microVM"
BUILD_BODY=$(cat <<EOF
{
  "base": "alpine:3.20",
  "workdir": "/",
  "steps": ["apk add --no-cache curl", "touch /naoki-built && echo built > /naoki-built"]
}
EOF
)
curl -fsS -X POST "${NODE_URL}/v1/image-builds/${FP}/build" \
  -H 'Content-Type: application/json' \
  -d "$BUILD_BODY" | tee /tmp/naoki-ib-build.json
DIGEST="$(python3 -c 'import json; print(json.load(open("/tmp/naoki-ib-build.json"))["digest"])')"
echo "digest=$DIGEST"

echo "==> 4) Verify marker"
curl -fsS -X POST "${NODE_URL}/v1/image-builds/${FP}/verify" \
  -H 'Content-Type: application/json' \
  -d '{"steps":["test -f /naoki-built && grep -q built /naoki-built"]}'

echo "==> 5) Publish to registry"
PUB_BODY=$(cat <<EOF
{
  "registryHost": "${PUSH_REGISTRY}",
  "advertisedHost": "${PUSH_REGISTRY}",
  "repository": "naoki/dev/naoki-build",
  "tag": "${FP}"
}
EOF
)
curl -fsS -X POST "${NODE_URL}/v1/image-builds/${FP}/publish" \
  -H 'Content-Type: application/json' \
  -d "$PUB_BODY" | tee /tmp/naoki-ib-publish.json

echo "==> 6) Exists via registry API (Mac)"
curl -fsSI -H 'Accept: application/vnd.oci.image.manifest.v1+json, application/vnd.docker.distribution.manifest.v2+json' \
  "http://${REGISTRY}/v2/naoki/dev/naoki-build/manifests/${FP}" | head -n 15

echo "==> OK — microVM image build spike passed"
