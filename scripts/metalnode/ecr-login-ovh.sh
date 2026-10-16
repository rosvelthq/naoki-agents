#!/usr/bin/env bash
# Refresh Docker login(s) to ECR (tokens expire ~12h).
#
# Backward compatible:
#   AWS_ACCESS_KEY_ID + AWS_SECRET_ACCESS_KEY + NAOKI_ECR_REGISTRY
#
# Multi-account (shared OVH node serving stage + prod):
#   NAOKI_ECR_LOGIN_N_REGISTRY / _AWS_ACCESS_KEY_ID / _AWS_SECRET_ACCESS_KEY
#   for N=1,2,... (also accepts STAGE/PROD suffixes as aliases for 1/2).
set -euo pipefail

ENV_FILE="${NAOKI_ECR_ENV:-/etc/naoki/ecr.env}"
if [[ -f "$ENV_FILE" ]]; then
  # shellcheck disable=SC1090
  set -a && source "$ENV_FILE" && set +a
fi

: "${AWS_DEFAULT_REGION:=us-east-1}"
export AWS_DEFAULT_REGION

if ! command -v aws >/dev/null 2>&1; then
  echo "aws CLI required" >&2
  exit 1
fi

docker_login() {
  local registry="$1" access_key="$2" secret_key="$3"
  if [[ -z "$registry" || -z "$access_key" || -z "$secret_key" ]]; then
    return 0
  fi
  local password
  password="$(
    AWS_ACCESS_KEY_ID="$access_key" AWS_SECRET_ACCESS_KEY="$secret_key" \
      aws ecr get-login-password --region "$AWS_DEFAULT_REGION"
  )"
  if ! command -v docker >/dev/null 2>&1; then
    write_registry_auth "$registry" "$password"
  elif docker info >/dev/null 2>&1; then
    echo "$password" | docker login --username AWS --password-stdin "$registry"
  else
    echo "$password" | sudo docker login --username AWS --password-stdin "$registry"
  fi
  echo "ecr login ok: $registry"
}

# write_registry_auth stores the login the way `docker login` does without a
# credential store: base64("AWS:<token>") under .auths in config.json. nknode
# reads that file for its pulls, so the node needs no Docker for ECR auth.
# systemd sets no HOME, so the directory falls back to the user database.
write_registry_auth() {
  local registry="$1" password="$2" dir home cfg tmp auth
  home="${HOME:-$(getent passwd "$(id -un)" | cut -d: -f6)}"
  dir="${DOCKER_CONFIG:-$home/.docker}"
  cfg="$dir/config.json"
  command -v jq >/dev/null 2>&1 || { echo "jq required to write $cfg" >&2; return 1; }
  mkdir -p "$dir" && chmod 700 "$dir"
  auth="$(printf 'AWS:%s' "$password" | base64 | tr -d '\n')"
  tmp="$(mktemp "$dir/.config.json.XXXXXX")"
  if [[ -s "$cfg" ]]; then
    jq --arg r "$registry" --arg a "$auth" '.auths = (.auths // {}) | .auths[$r] = {auth: $a}' "$cfg" >"$tmp"
  else
    jq -n --arg r "$registry" --arg a "$auth" '{auths: {($r): {auth: $a}}}' >"$tmp"
  fi
  chmod 600 "$tmp" && mv -f "$tmp" "$cfg"
}

# Legacy single-registry path (stage default historically).
if [[ -n "${AWS_ACCESS_KEY_ID:-}" && -n "${AWS_SECRET_ACCESS_KEY:-}" ]]; then
  : "${NAOKI_ECR_REGISTRY:=111111111111.dkr.ecr.us-east-1.amazonaws.com}"
  docker_login "$NAOKI_ECR_REGISTRY" "$AWS_ACCESS_KEY_ID" "$AWS_SECRET_ACCESS_KEY"
fi

# Named aliases used by ops docs / prod handoff.
if [[ -n "${NAOKI_ECR_REGISTRY_STAGE:-}" && -n "${AWS_ACCESS_KEY_ID_STAGE:-}" && -n "${AWS_SECRET_ACCESS_KEY_STAGE:-}" ]]; then
  docker_login "$NAOKI_ECR_REGISTRY_STAGE" "$AWS_ACCESS_KEY_ID_STAGE" "$AWS_SECRET_ACCESS_KEY_STAGE"
fi
if [[ -n "${NAOKI_ECR_REGISTRY_PROD:-}" && -n "${AWS_ACCESS_KEY_ID_PROD:-}" && -n "${AWS_SECRET_ACCESS_KEY_PROD:-}" ]]; then
  docker_login "$NAOKI_ECR_REGISTRY_PROD" "$AWS_ACCESS_KEY_ID_PROD" "$AWS_SECRET_ACCESS_KEY_PROD"
fi

# Indexed logins: NAOKI_ECR_LOGIN_1_*, NAOKI_ECR_LOGIN_2_*, ...
for i in 1 2 3 4 5; do
  reg_var="NAOKI_ECR_LOGIN_${i}_REGISTRY"
  key_var="NAOKI_ECR_LOGIN_${i}_AWS_ACCESS_KEY_ID"
  sec_var="NAOKI_ECR_LOGIN_${i}_AWS_SECRET_ACCESS_KEY"
  docker_login "${!reg_var:-}" "${!key_var:-}" "${!sec_var:-}"
done
