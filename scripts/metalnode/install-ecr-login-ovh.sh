#!/usr/bin/env bash
# Install ECR login timer on OVH Rise. Requires /etc/naoki/ecr.env with AWS keys.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
SYSTEMD_DIR="${NAOKI_METALNODE_SYSTEMD:-/opt/naoki/metalnode/systemd}"
if [[ ! -d "$SYSTEMD_DIR" ]]; then
  SYSTEMD_DIR="$(cd "$SCRIPT_DIR/../../source/metalnode/systemd" && pwd)"
fi

if [[ ! -f /etc/naoki/ecr.env ]]; then
  echo "missing /etc/naoki/ecr.env — copy from $SYSTEMD_DIR/ecr.env.example" >&2
  exit 1
fi

sudo mkdir -p /etc/naoki
sudo chmod 600 /etc/naoki/ecr.env
sudo chown root:root /etc/naoki/ecr.env

if ! command -v aws >/dev/null 2>&1; then
  curl -fsSL "https://awscli.amazonaws.com/awscli-exe-linux-x86_64.zip" -o /tmp/awscliv2.zip
  sudo apt-get update
  sudo apt-get install -y unzip
  unzip -q -o /tmp/awscliv2.zip -d /tmp
  sudo /tmp/aws/install
fi

sudo cp "$SYSTEMD_DIR/naoki-ecr-login.service" /etc/systemd/system/
sudo cp "$SYSTEMD_DIR/naoki-ecr-login.timer" /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now naoki-ecr-login.timer
sudo systemctl start naoki-ecr-login.service
sudo systemctl is-active naoki-ecr-login.service || true
sudo systemctl list-timers naoki-ecr-login.timer --no-pager

bash "$SCRIPT_DIR/ecr-login-ovh.sh"
echo "ECR login installed"
