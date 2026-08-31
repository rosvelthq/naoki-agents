#!/usr/bin/env bash
set -euo pipefail

FC_VERSION="${NAOKI_FC_VERSION:-v1.11.0}"
# Firecracker CI artifacts use major.minor prefixes (v1.11), not patch (v1.11.0).
CI_PREFIX="${NAOKI_FC_CI_PREFIX:-${FC_VERSION%.*}}"
ARCH="$(uname -m)"
case "$ARCH" in
  aarch64|arm64) FC_ARCH=aarch64 ;;
  x86_64|amd64) FC_ARCH=x86_64 ;;
  *) echo "unsupported arch $ARCH" >&2; exit 1 ;;
esac

DEST="${NAOKI_KERNEL:-/var/lib/naoki/vmlinux}"
mkdir -p "$(dirname "$DEST")"

if [[ -f "$DEST" ]]; then
  echo "kernel present: $DEST"
  exit 0
fi

S3="https://s3.amazonaws.com/spec.ccfc.min"
LIST_URL="http://spec.ccfc.min.s3.amazonaws.com/?prefix=firecracker-ci/${CI_PREFIX}/${FC_ARCH}/vmlinux-&list-type=2"
latest_key="$(
  curl -fsSL "$LIST_URL" \
    | grep -o '<Key>firecracker-ci/[^<]*</Key>' \
    | sed -e 's/<Key>//' -e 's/<\/Key>//' \
    | grep "firecracker-ci/${CI_PREFIX}/${FC_ARCH}/vmlinux-" \
    | grep -v '\.config$' \
    | sort -V \
    | tail -1
)"
if [[ -z "$latest_key" ]]; then
  echo "no kernel found under firecracker-ci/${CI_PREFIX}/${FC_ARCH}/vmlinux-*" >&2
  exit 1
fi

curl -fsSL -o "$DEST.tmp" "$S3/$latest_key"
chmod 644 "$DEST.tmp"
mv "$DEST.tmp" "$DEST"
echo "kernel ready: $DEST ($latest_key)"
