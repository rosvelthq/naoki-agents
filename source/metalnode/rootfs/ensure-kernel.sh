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
# OWN-12: this artifact lease owns freshness through complete publication.
exec 9>"$DEST.build.lock"
flock -w 120 9
TEMP="$(mktemp "$DEST.tmp.XXXXXX")"
trap 'rm -f "$TEMP"' EXIT

# Prefer Naoki-built guest kernel (NF_TABLES) when present — engine owns kernel contract.
NAOKI_BUILT="${NAOKI_KERNEL_BUILT:-/var/lib/naoki/kernel-build/vmlinux-naoki-6.1.102-nft}"
if [[ -f "$NAOKI_BUILT" ]]; then
  if [[ ! -f "$DEST" ]] || ! cmp -s "$NAOKI_BUILT" "$DEST"; then
    cp -f "$NAOKI_BUILT" "$TEMP"
    chmod 644 "$TEMP"
    mv "$TEMP" "$DEST"
  fi
  echo "kernel present (naoki-nft): $DEST"
  exit 0
fi

if [[ -f "$DEST" ]]; then
  echo "kernel present: $DEST"
  exit 0
fi

if [[ "${NAOKI_GUEST_DISKS:-}" == 1 ]]; then
  echo 'guest-disks requires a preinstalled kernel pinned by NAOKI_KERNEL_SHA256; S3 fallback disabled' >&2
  exit 1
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

curl -fsSL -o "$TEMP" "$S3/$latest_key"
chmod 644 "$TEMP"
mv "$TEMP" "$DEST"
echo "kernel ready: $DEST ($latest_key)"
