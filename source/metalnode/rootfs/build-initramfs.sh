#!/usr/bin/env bash
# Trusted Linux build host only. Usage: build-initramfs.sh <static-nkpod> [out-dir]
set -euo pipefail
export LC_ALL=C TZ=UTC
[[ "$(uname -s)" == Linux ]] || { echo 'Linux build host required' >&2; exit 1; }
NKPOD="${1:?static nkpod required}"
OUT="${2:-.}"
case "$(uname -m)" in
  x86_64|amd64) ARCH=amd64 ;;
  aarch64|arm64) ARCH=arm64 ;;
  *) echo 'unsupported architecture' >&2; exit 1 ;;
esac
# Reject an interpreter or dynamic dependencies; the guest has no userspace yet.
if readelf -l "$NKPOD" | grep -q INTERP || readelf -d "$NKPOD" | grep -q NEEDED; then
  echo 'nkpod must be static (CGO_ENABLED=0)' >&2; exit 1
fi
readelf -h "$NKPOD" >/dev/null
mkdir -p "$OUT"
WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT
export E2FSPROGS_FAKE_TIME=1700000000
truncate -s 64M "$WORK/seed.ext4"
mke2fs -t ext4 -b 4096 -i 16384 -I 256 -F -q -m 0 \
  -U 66d564ba-b05d-4710-b3dd-5d85bfe2fa01 -O resize_inode \
  -E lazy_itable_init=1,lazy_journal_init=1,nodiscard,root_owner=0:0,hash_seed=66d564ba-b05d-4710-b3dd-5d85bfe2fa02 \
  "$WORK/seed.ext4"
dumpe2fs -h "$WORK/seed.ext4" 2>/dev/null | grep '^Filesystem features:' | grep -qw resize_inode \
  || { echo 'seed requires resize_inode' >&2; exit 1; }
gzip -n -9 -c "$WORK/seed.ext4" >"$WORK/seed-ext4.gz"
# Encode newc ourselves: fixed inode numbers, ownership, timestamps and padding.
# No host cpio implementation, directory traversal order or compression header
# can leak build-time metadata into the pinned artifact.
python3 - "$NKPOD" "$WORK/seed-ext4.gz" "$OUT" "$ARCH" <<'PY'
import hashlib, pathlib, sys
nkpod, seed, output, arch = sys.argv[1:]
archive = bytearray()
def entry(name, mode, data, ino):
    encoded = name.encode() + b'\0'
    fields = (ino, mode, 0, 0, 1, 0, len(data), 0, 0, 0, 0, len(encoded), 0)
    archive.extend(b'070701' + ''.join(f'{v:08x}' for v in fields).encode())
    archive.extend(encoded)
    archive.extend(b'\0' * (-len(archive) % 4))
    archive.extend(data)
    archive.extend(b'\0' * (-len(archive) % 4))
entry('init', 0o100755, pathlib.Path(nkpod).read_bytes(), 1)
entry('seed-ext4.gz', 0o100444, pathlib.Path(seed).read_bytes(), 2)
entry('TRAILER!!!', 0, b'', 3)
archive.extend(b'\0' * (-len(archive) % 512))
digest = hashlib.sha256(archive).hexdigest()
path = pathlib.Path(output) / f'naoki-initramfs-{arch}-{digest[:12]}.cpio'
path.write_bytes(archive)
path.chmod(0o444)
print(f'{digest}  {path}')
PY
