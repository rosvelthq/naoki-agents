#!/usr/bin/env bash
# Refresh Docker login to ECR (tokens expire ~12h). Source /etc/naoki/ecr.env first.
set -euo pipefail

ENV_FILE="${NAOKI_ECR_ENV:-/etc/naoki/ecr.env}"
if [[ -f "$ENV_FILE" ]]; then
  # shellcheck disable=SC1090
  set -a && source "$ENV_FILE" && set +a
fi

: "${AWS_ACCESS_KEY_ID:?set in $ENV_FILE}"
: "${AWS_SECRET_ACCESS_KEY:?set in $ENV_FILE}"
: "${AWS_DEFAULT_REGION:=us-east-1}"
: "${NAOKI_ECR_REGISTRY:=111111111111.dkr.ecr.us-east-1.amazonaws.com}"

export AWS_ACCESS_KEY_ID AWS_SECRET_ACCESS_KEY AWS_DEFAULT_REGION

if ! command -v aws >/dev/null 2>&1; then
  echo "aws CLI required" >&2
  exit 1
fi

PASSWORD="$(aws ecr get-login-password --region "$AWS_DEFAULT_REGION")"
if docker info >/dev/null 2>&1; then
  echo "$PASSWORD" | docker login --username AWS --password-stdin "$NAOKI_ECR_REGISTRY"
else
  echo "$PASSWORD" | sudo docker login --username AWS --password-stdin "$NAOKI_ECR_REGISTRY"
fi
echo "ecr login ok: $NAOKI_ECR_REGISTRY"
