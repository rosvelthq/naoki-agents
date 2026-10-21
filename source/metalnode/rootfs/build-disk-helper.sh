#!/usr/bin/env bash
# Operator-only provisioning. Input is a TRUSTED, offline Linux root tree, never
# a customer image. No registry access or customer filesystem mounts here.
# usage: build-disk-helper.sh <trusted-root-dir> <new-output.ext4> <nknode-linux> <nkpod-linux> <mount-ext4-linux>
set -euo pipefail
[[ $# == 5 ]] || { echo "usage: $0 trusted-root new-output.ext4 nknode nkpod mount-ext4" >&2; exit 2; }
[[ $(id -u) == 0 ]] || { echo "run as root on a Linux provisioning machine" >&2; exit 1; }
[[ $(uname -s) == Linux && -d $1 && ! -e $2 ]] || exit 1
for binary in "$3" "$4" "$5"; do [[ -f "$binary" && -x "$binary" ]] || exit 1; done
script_dir="$(cd "$(dirname "$0")" && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
mkdir "$work/root"
rsync -aH "$1/" "$work/root/"
root="$work/root"
# The trusted base must supply GNU userspace and e2fsprogs. Test the commands in
# that base so a missing dynamic loader/dependency is caught before packaging.
chroot "$root" /bin/sh -ec 'for c in bash tar rsync mount umount mountpoint mkfs.ext4 e2fsck resize2fs truncate sha256sum du awk grep tail sleep sync; do command -v "$c" >/dev/null; done'
mkdir -p "$root"/{sbin,proc,sys,dev,run,work,tmp,opt/naoki,usr/local/bin,usr/local/lib/naoki}
install -m 755 "$3" "$root/usr/local/bin/nknode"
install -m 755 "$4" "$root/usr/local/bin/nkpod"
install -m 755 "$5" "$root/usr/local/lib/naoki/mount-ext4"
install -m 755 "$script_dir/build-rootfs-from-oci.sh" "$script_dir/export-rootfs-to-oci.sh" "$root/opt/naoki/"
cat >"$root/sbin/disk-helper-init" <<'INIT'
#!/bin/sh
set -eu
export PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin
mount -t proc proc /proc
mount -t sysfs sysfs /sys
# CONFIG_DEVTMPFS_MOUNT kernels populate /dev before starting PID 1. A second
# mount fails with util-linux and set -e would kill init before nkpod starts.
if ! mountpoint -q /dev; then
    mount -t devtmpfs devtmpfs /dev
fi
mount -t tmpfs -o nosuid,nodev,size=16m tmpfs /run
# The root image is trusted; vdb is a newly created, empty bounded sparse file.
mkfs.ext4 -F -q -m 0 /dev/vdb
mount -t ext4 -o nodev,nosuid,noexec /dev/vdb /work
export TMPDIR=/work
# All descendants remain in this disposable VM; no workload init ever runs.
/usr/local/bin/nkpod -disk-helper &
wait
# A failed helper cannot restart and accept another request.
while :; do sleep 3600; done
INIT
chmod 755 "$root/sbin/disk-helper-init"
# A bounded boot disk; mkfs -d copies the trusted root without mounting it.
truncate -s 2G "$work/helper.ext4"
mkfs.ext4 -F -q -m 0 -d "$root" "$work/helper.ext4"
chmod 600 "$work/helper.ext4"
# Refuse overwrite and publish only a completely built image.
cp --sparse=always --no-clobber "$work/helper.ext4" "$2"
chmod 600 "$2"
sha256sum "$2"
