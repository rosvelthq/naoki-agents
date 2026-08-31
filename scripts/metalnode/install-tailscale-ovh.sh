#!/usr/bin/env bash
# Install Tailscale on Ubuntu Rise. Requires ONE interactive auth (URL) unless auth key provided.
set -euo pipefail

AUTH_KEY="${TAILSCALE_AUTHKEY:-}"
HOSTNAME="${TAILSCALE_HOSTNAME:-naoki-node-1}"

if ! command -v tailscale >/dev/null 2>&1; then
  curl -fsSL https://tailscale.com/install.sh | sh
fi

if tailscale status >/dev/null 2>&1; then
  echo "Tailscale already up:"
  tailscale status
  tailscale ip -4
  exit 0
fi

ARGS=(--hostname="$HOSTNAME" --accept-routes)
if [[ -n "$AUTH_KEY" ]]; then
  ARGS+=(--auth-key="$AUTH_KEY")
fi

echo "Starting tailscale (auth may be required once)…"
if [[ -n "$AUTH_KEY" ]]; then
  sudo tailscale up "${ARGS[@]}"
else
  set +e
  OUT="$(timeout 12 sudo tailscale up "${ARGS[@]}" 2>&1)"
  RC=$?
  set -e
  echo "$OUT"
  if [[ $RC -ne 0 ]] && ! tailscale status >/dev/null 2>&1; then
    echo ""
    echo "Complete login in browser, then re-run: sudo tailscale up --hostname=${HOSTNAME} --accept-routes"
    exit 2
  fi
fi
tailscale ip -4 2>/dev/null || tailscale status
