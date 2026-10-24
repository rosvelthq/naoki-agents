#!/usr/bin/env bash
# Build Naoki guest kernel: Firecracker CI config + NF_TABLES (dockerd nft path).
# Run on the metal/Lima host (same arch as Firecracker guests).
set -euo pipefail

KVER="${NAOKI_KERNEL_VERSION:-6.1.102}"
FC_CI_PREFIX="${NAOKI_FC_CI_PREFIX:-v1.11}"
ARCH="$(uname -m)"
case "$ARCH" in
  aarch64|arm64) FC_ARCH=aarch64; MAKE_TARGET=Image; IMAGE_PATH=arch/arm64/boot/Image ;;
  # Firecracker x86_64 boots an ELF vmlinux, not bzImage.
  x86_64|amd64) FC_ARCH=x86_64; MAKE_TARGET=vmlinux; IMAGE_PATH=vmlinux ;;
  *) echo "unsupported arch $ARCH" >&2; exit 1 ;;
esac

BUILD_ROOT="${NAOKI_KERNEL_BUILD:-/var/lib/naoki/kernel-build}"
OUT="${NAOKI_KERNEL_OUT:-$BUILD_ROOT/vmlinux-naoki-${KVER}-nft}"
SRC="$BUILD_ROOT/linux-$KVER"

mkdir -p "$BUILD_ROOT"
cd "$BUILD_ROOT"

if [[ ! -f "linux-${KVER}.tar.xz" ]]; then
  curl -fsSL -o "linux-${KVER}.tar.xz" "https://cdn.kernel.org/pub/linux/kernel/v6.x/linux-${KVER}.tar.xz"
fi
if [[ ! -d "$SRC" ]]; then
  tar -xf "linux-${KVER}.tar.xz"
fi

cd "$SRC"
curl -fsSL -o .config \
  "https://s3.amazonaws.com/spec.ccfc.min/firecracker-ci/${FC_CI_PREFIX}/${FC_ARCH}/vmlinux-${KVER}.config"

./scripts/config --enable NF_TABLES
./scripts/config --enable NF_TABLES_INET
./scripts/config --enable NF_TABLES_IPV4
./scripts/config --enable NF_TABLES_IPV6
./scripts/config --enable NF_TABLES_NETDEV
./scripts/config --enable NFT_NUMGEN
./scripts/config --enable NFT_CT
./scripts/config --enable NFT_COUNTER
./scripts/config --enable NFT_CONNLIMIT
./scripts/config --enable NFT_LOG
./scripts/config --enable NFT_LIMIT
./scripts/config --enable NFT_MASQ
./scripts/config --enable NFT_REDIR
./scripts/config --enable NFT_NAT
./scripts/config --enable NFT_TUNNEL
./scripts/config --enable NFT_QUOTA
./scripts/config --enable NFT_REJECT
./scripts/config --enable NFT_REJECT_IPV4
./scripts/config --enable NFT_REJECT_IPV6
./scripts/config --enable NFT_COMPAT
./scripts/config --enable NFT_HASH
./scripts/config --enable NFT_FIB_IPV4
./scripts/config --enable NFT_FIB_IPV6
./scripts/config --enable NFT_FIB_INET
./scripts/config --enable NFT_SOCKET
./scripts/config --enable NFT_XFRM
./scripts/config --enable NFT_TPROXY
./scripts/config --enable NF_FLOW_TABLE
./scripts/config --enable NETFILTER_NETLINK
# Keep Firecracker CI virtio discovery (do NOT enable VIRTIO_MMIO_CMDLINE_DEVICES on x86_64 —
# FC 1.11 stock config leaves it off; forcing it can make virtio_blk probe fail with -22).
./scripts/config --enable SYSGENID || true

make olddefconfig
# Re-assert after olddefconfig (some options get flipped by deps).
./scripts/config --enable SYSGENID || true
./scripts/config --disable VIRTIO_MMIO_CMDLINE_DEVICES || true
make olddefconfig
# Initramfs and all boot-critical drivers must be built in, never modules.
for option in BLK_DEV_INITRD EXT4_FS VIRTIO_BLK VIRTIO_VSOCKETS DEVTMPFS; do
  grep -qx "CONFIG_${option}=y" .config || {
    echo "required CONFIG_${option}=y missing after olddefconfig" >&2
    exit 1
  }
done
make -j"$(nproc)" "$MAKE_TARGET"

cp -f "$IMAGE_PATH" "$OUT"
chmod 644 "$OUT"
echo "kernel ready: $OUT"
grep -E '^CONFIG_NF_TABLES=|^CONFIG_OVERLAY_FS=|^CONFIG_VIRTIO_MMIO_CMDLINE_DEVICES=|^CONFIG_SYSGENID=' .config || true
