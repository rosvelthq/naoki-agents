# metalnode / naokipod

| Dir | Binario | Rol |
|-----|---------|-----|
| `source/metalnode/` | `nknode` | Node en metal (Firecracker) |
| `source/naokipod/` | `nkpod` | Agent / futura CLI del Pod |
| `source/metalnode/rootfs/` | — | OCI → ext4 (pod-runtime v3: thin init, no systemd gate) |
| `source/metalnode/systemd/` | — | Units Linux (Rise) |
| `scripts/metalnode/` | — | Deploy / Tailscale / ECR |

```text
naoki-agents ──HTTP──► nknode serve ──► Firecracker Pod
                              └── vmDir/vsock.sock ──vsock:9090──► nkpod
```

## Runtime map (SoT vs publish gate)

**Source of truth:** live Firecracker under `/var/lib/naoki/vms` (config.json,
cmdline PID, taps/bridges, nkpod reachability).

**Publish gate:** `/var/lib/naoki/state.json` (override `NAOKI_METALNODE_STATE`)
overlays metadata only when it matches a live VM — stable `projectId`, TTL,
image, publish ports. JSON alone never resurrects an environment.

On `nknode serve` boot:
1. Discover live Firecracker.
2. Overlay gate metadata onto live VMs.
3. Drop gate entries with no live process.
4. GC host resources that are not live (skip GC only if discovery itself fails).

Boot env secrets stay in RAM only and are not stored in the gate file.

```text
nknode serve     # daemon (systemd ExecStart)
nknode version
nknode status    # read-only: dump gate file
nknode list      # read-only: list gate projects/envs
```

Never run a bare `nknode` expecting a safe CLI — use an explicit subcommand.
`systemctl restart nknode` leaves Firecracker children alive (`KillMode=process`)
and re-attaches from live discovery + gate overlay.

## Limits

Admission is shared by all control planes using this node. Provision, image
build and verification VMs reserve capacity atomically before boot; adopted VMs
count too. Rejections return HTTP 503 with the existing `EXHAUSTED` error code
and log only the capacity reason.

| Knob | Default | Limit |
|------|---------|-------|
| `NAOKI_NODE_MAX_VMS` | `64` | Live and reserved VMs |
| `NAOKI_NODE_MEMORY_BUDGET_PCT` | `85` | Percent of total host RAM committed to guests plus VMM overhead |
| `NAOKI_NODE_DISK_BUDGET_PCT` | `80` | Percent of data filesystem capacity allowed for physical disk usage and in-flight estimates |
| `NAOKI_NODE_BUILD_MAX_BYTES` | `21474836480` (20 GiB) | Used ext4 blocks per build, including base image and BUILD output |
| `NAOKI_NODE_BUILD_MAX_FILES` | `2000000` | Used ext4 inodes per build |
| `NAOKI_NODE_PENDING_BUILD_TTL` | `6h` | Time from build completion to pending-build expiry (Go duration) |

Admission memory overhead is a fixed 128 MiB per VM, including adopted VMs.
Disk admission uses `statfs` physical usage plus in-flight reservations and the
new request's estimate: the template's allocated blocks (`st.Blocks * 512`)
plus 256 MiB per ephemeral mount (including the default `/workspace`). Sparse
holes, apparent disk sizes and requested `RootfsSizeMB` growth do not consume
the physical budget. Uncached templates are remeasured before cloning. Pending
build disks/layouts already count in filesystem usage; build export staging is
reserved using allocated bytes. The expanded-byte build cap remains separate.
Free filesystem inodes must remain at least 5% (fixed).

An unreadable VM config/disk counts as one VM with its known guest memory (or
1 GiB if unknown), plus 128 MiB overhead and zero disk, with one warning per VM.
Unknown host capacity rejects admission. After adoption/restoration, startup
logs numeric VM/memory commitments and physical disk usage against each budget.
Invalid knob values use defaults
(percentages must be 1–100, other numeric limits must be positive).

Build usage is checked on the extracted template before cloning and across the
stopped build VM's rootfs and ephemeral disks before export. Over-limit builds
fail and discard their VM disks. Measurement reads ext4 superblock counters
without host mounts, including when extraction runs in the disk helper.

Pending expiry is checked every minute and before verify/publish. In-flight
verify/publish operations pin their artifacts until completion. Completion time
is persisted in `pending.json`; restarts preserve the original deadline, and
legacy builds use the disk's mtime. Successful publish removes artifacts once
all users finish. VMM CPU/memory cgroup enforcement requires
`NAOKI_FIRECRACKER_JAILER=1`; with the jailer disabled the node logs one startup
warning and preserves the existing launch behavior. The fixed H3 helper limits
below remain in effect.

## Guest control over vsock

New VMs always have a vsock device (CID 3, guest port 9090). Host HTTP and PTY
connections use `<vmDir>/vsock.sock` and the Firecracker `CONNECT 9090` handshake.
The guest agent defaults to AF_VSOCK only. For local development, explicitly run
`nkpod -tcp-listen 127.0.0.1:9090`; the node's thin init never supplies that flag.
OCI template layout revision 15 refreshes both nkpod and its launcher. Explicit
rootfs templates must also contain the new agent/launcher; an old TCP-only
snapshot cannot boot successfully through the new control channel.

`controlTransport: "vsock"` is persisted per VM. Discovery also recognizes the
vsock device in `config.json`, including when state is missing. Only VMs with no
vsock marker in either source retain legacy TCP control. A vsock connection error
never retries the VM's IP. Application networking and published ports are unchanged.

Manual node validation (not covered by unit tests):

1. Keep a pre-upgrade VM alive and record its project/name and Firecracker PID.
   Deploy the updated node, guest sources and rootfs builder together. Create a
   disposable VM from an OCI image using the normal provision API.
2. Check its `config.json` for `vsock`, `nknode status` for
   `controlTransport: "vsock"`, and `test -S <vmDir>/vsock.sock`. With jailer on,
   confirm `readlink <vmDir>/vsock.sock` targets that VM's jail `run/vsock.sock`,
   and `stat -c '%u:%g %a' <jail-root>/run` matches its reserved UID/GID and 700.
3. Through the normal exec API, run `ss -lntp` inside the guest: nkpod must have
   no TCP listener, including :9090. Without `ss`, check `/proc/net/tcp` and
   `/proc/net/tcp6` for LISTEN entries (state `0A`) on hex port `2382`.
   Execute `printf vsock-ok`; open a PTY, run a command and resize the terminal.
4. Verify exec and PTY on the legacy VM too. Restart nknode, confirm both PIDs
   survive and both transports still work. Repeat the disposable-VM check with
   jailer off/on, then delete disposable projects through the normal API.
5. Rollback: stop new provisioning and drain/delete **all vsock VMs** across
   stage and prod while this binary can still control them. Then restore the
   previous node, nkpod source/binary and rootfs builder together and restart.
   Rebuild templates with that version. Do not run a TCP-only node against live
   vsock VMs; its adoption health check cannot reach them. Keep jail reservations
   and use a jailer-aware rollback binary while any jailed legacy VM remains.

Protocol reference: [Firecracker v1.17.0 vsock](https://github.com/firecracker-microvm/firecracker/blob/v1.17.0/docs/vsock.md).

## Firecracker jailer (opt-in)

`NAOKI_FIRECRACKER_JAILER=1` or `true` makes **new** VMs use the official
Firecracker v1.17.0 jailer. Unset/other values retain the legacy launch command,
host config paths, socket and root-owned TAP. There is no fallback to an
unjailed launch when an enabled jailer fails. Existing VMs keep their launch
mode. Discovery handles both modes even when the flag is subsequently disabled.

| Setting | Default | Meaning |
| --- | --- | --- |
| `NAOKI_JAILER_BINARY` | `jailer` on PATH | Official jailer matching Firecracker |
| `NAOKI_JAILER_CHROOT_BASE` | `${NAOKI_METALNODE_DATA_DIR:-/var/lib/naoki}/jailer` | Must share a filesystem with VM disks and kernel |
| `NAOKI_JAILER_UID_MIN` | `200000` | First UID and GID of a dedicated, unused host range |
| `NAOKI_JAILER_UID_COUNT` | `10000` | Number of paired UID/GID identities |

Reserve this UID/GID range for nknode; do not assign it to host accounts or
another node instance. Root and zero-sized/invalid ranges are rejected. Each
boot reserves the first available pair under a mutex in
`<dataDir>/jailer-state/<id>.json` before creating VM resources. The ID is a
128-bit hash of the absolute VM directory. Reservations include the actual
chroot base, executable and cgroup parent, are published atomically, and remain
until cleanup succeeds. Duplicate IDs, duplicate UIDs and malformed records
fail closed. Thus concurrent boots, restart adoption and a changed range do not
reuse an occupied identity. `state.json` also carries the jail metadata, but
cannot invent a live VM. Keep the reservation directory across deployments.

The jail layout is `<base>/<firecracker executable basename>/<id>/root/`:

- `resources/vmlinux`, `resources/config.json`: root-owned, readable hard links.
- `resources/rootfs.ext4`, `resources/ephemeral-N.ext4`: hard links to per-VM
  writable disks, owned by the VM UID/GID with mode 0600. VERIFY also has a
  private `resources/upper.ext4`; its shared `resources/lower.ext4` photo is
  root-owned 0644 and is never chowned. Other shared templates are not linked.
- `run/firecracker.sock`: API socket. `run/vsock.sock`: guest control socket.
  `run/` is private to the VM UID; `<vmDir>/vsock.sock` is a host-side symlink
  to the latter socket. The VMM config uses `/run/vsock.sock` inside the jail.
- The official jailer copies the VMM and creates/owns its required device nodes
  and directories. No recursive chown of the kernel or jail assets is used.

Base directories and binaries must be root-controlled and not writable by
unprivileged users. Nonregular resource files are rejected. Hard-link failures
(e.g. a separate filesystem) fail the boot. Firecracker stays in the host network
namespace, with the existing TAP/bridge policy; only TAP ownership changes.
Neither `--daemonize` nor `--new-pid-ns` is passed, so jailer execs Firecracker
without changing the tracked PID. Discovery checks the exact VMM executable
name, ID, config argument, `/proc/<pid>/root`, UID/GID and cgroup membership.
Ambiguous jail discovery preserves files/state and stops daemon startup for repair.

### Cgroup v2 under systemd

The supplied unit requires **systemd >=254** for `DelegateSubgroup=supervisor`
when enabling jailer. `Delegate=yes` exposes controllers within the service;
`KillMode=process` remains unchanged. The subtree is:

```text
system.slice/nknode.service/          (empty; cpu and memory enabled)
├── supervisor/                     (nknode, helpers, legacy VMs; unbounded)
└── microvms/                       (empty; cpu and memory enabled)
    └── <id>/                       (one jailed Firecracker)
```

On the first flag-on start, nknode moves any surviving legacy processes from
the service root to `supervisor` without signalling them, then enables the
controllers. This satisfies cgroup v2's no-internal-process rule. Subsequent
starts are placed directly in `supervisor` by systemd. The parent is derived
from `/proc/self/cgroup`, not assumed to be a global `/firecracker` cgroup.

Each jailer gets `--cgroup-version 2 --parent-cgroup <service>/microvms` and:

- `cpu.max = vcpu_count * 100000` with a 100000 µs period (quota, not CPU pinning).
- `memory.max = (guest MiB + max(128 MiB, guest MiB / 4)) * 1048576`.
  The margin covers VMM overhead and charged disk cache; it is not guest RAM.
- `memory.swap.max = 0`.

Explicit deletion, TTL, failed boot and startup orphan GC remove the jail and
its cgroup. Cleanup retries a busy cgroup briefly after killing an adopted VM;
if removal fails, it logs the error and keeps the UID reserved for a later GC.
Do not remove live reservations or chroots manually.

The deploy script downloads the release archive and its published
`.sha256.txt` over HTTPS, verifies SHA-256 before extraction, and installs only
the matching jailer beside the existing Firecracker. It checks both versions
and leaves the service stop/restart sequence unchanged. The checksum is fetched
from the same official release; it is not an independently pinned signature.

Before enabling: confirm systemd version, cgroup v2, both binary versions, an
unused UID/GID range and shared device IDs (`stat -c %d`) for data/chroot paths.
Keep a legacy VM alive, enable the flag in a systemd drop-in, restart nknode and
create two disposable VMs. Check distinct nonzero users with `ps`, root and
ownership via `/proc/<pid>/root`, `/run/firecracker.sock`, and the three cgroup
limit files. For a 2-vCPU/512-MiB VM expect `200000 100000`, `671088640`, `0`.
Restart nknode again and verify both legacy and jailed VMs retain their PIDs
and endpoints. Delete disposable VMs and check that their jail, cgroup and
reservation disappear. A missing jailer or invalid resource must fail boot
without leaving a TAP, jail or reservation.

Rollback: set `NAOKI_FIRECRACKER_JAILER=0` and restart **this jailer-aware binary**;
existing jailed VMs remain adopted and new VMs use the legacy launch path.
Keep delegation and reservations while any jailed VM exists. Reverting to an
older binary requires draining the jailed VMs first. Linux/KVM execution,
controller enforcement and mixed-population restart must be validated on the
node; the portable unit tests do not emulate the kernel or systemd.

References: [Firecracker v1.17.0 jailer](https://github.com/firecracker-microvm/firecracker/blob/v1.17.0/docs/jailer.md),
[systemd delegation](https://www.freedesktop.org/software/systemd/man/latest/systemd.resource-control.html#DelegateSubgroup=).

## H3: disposable disk helper

`NAOKI_DISK_HELPER=1` (or `true`) enables the new path; the default is **OFF**.
OFF retains the existing host disk/image pipeline. ON requires H1's jailer;
missing assets, errors or limits reject the operation, with **no host fallback**.
Existing tenant VMs are neither restarted nor rewritten. H2's recorded transport
continues to control live legacy TCP and vsock VMs independently of this flag.

The helper boots a separate, operator-built trusted root image, pinned by
`NAOKI_DISK_HELPER_IMAGE_SHA256`, at the absolute `NAOKI_DISK_HELPER_IMAGE` path.
The image must be root-owned, regular, at most 2 GiB and not group/world writable;
its directories must be root-controlled, as must the kernel and jailer assets.
No customer image is ever booted as a helper. Each operation clones that trusted
image, gets a fresh 128-GiB sparse scratch disk, and uses the existing H1 UID/GID
allocator, jail, cgroup and H2 vsock transport. There is **no NIC, TAP, network
configuration, registry credential, host filesystem share or general exec API**
in a helper. `nkpod -disk-helper` exposes only health and a single-use disk job;
normal nkpod does not expose the disk endpoint. Helper disks are never reused.

The host resolves registry credentials and downloads **compressed** OCI blobs.
It streams those blobs and bounded metadata to the helper without tar extraction
or decompression. The helper verifies blobs and DiffIDs, flattens/extracts layers,
applies the existing confined runtime overlay, formats disks, repairs/resizes
ext4, and exports OCI. Boot environment values are never sent to the helper. Export retains the existing runtime
environment exclusions. Preparation upgrades the cloned disk's nkpod from the
trusted helper image, so an old pending build can start over H2 vsock when ON.
No code from the customer disk is executed during preparation. The helper may
still be compromised by a filesystem parser bug; it is always treated as an
untrusted producer by the host and destroyed after the job.

The return protocol is fixed-name, length-prefixed files with SHA256 trailers,
not tar extraction. The host rejects unknown paths, links, duplicates, truncated
streams, extra trailing bytes, oversized frames and incorrect hashes. OCI output
also requires blob hashes matching filenames, a complete single-image descriptor
graph with matching sizes, supported media types and no external URLs. Raw disks
remain opaque bytes: hashes do **not** establish that their filesystems are safe.
Private staging is installed only after complete validation and helper shutdown.
Failed preparation preserves the original disk; failed exports are not published.

Limits are deliberately fixed for this first version: one helper at a time per
node daemon (shared stage/prod), 2 vCPUs, 2048 MiB guest RAM / 2560 MiB VMM cgroup,
no swap, a 2-minute boot deadline within a 30-minute job deadline, 32 GiB per raw
customer disk, 64 GiB aggregate transfer in each direction, 1024 files, 4 KiB frame
headers and 1 MiB request/OCI metadata documents. Scratch ENOSPC, cgroup OOM and
oversized images fail the job. Admission waits observe request cancellation.
Templates use a separate `-helper.ext4` cache namespace and a stamp covering the
resolved OCI manifest, trusted helper image pin and configured rootfs size.
`NAOKI_ROOTFS_SIZE_MB` is honored up to 32768. ON bypasses Docker and the host
uncompressed OCI layer cache; it needs registry access even if a Docker-only
local image exists. Turn OFF for images outside these limits; there is no silent
compatibility bypass when ON.

Helpers live under `dataDir/disk-helpers/op-*/vm`, outside tenant discovery.
Before normal reconciliation, startup finds helper reservations, verifies process
identity using H1, kills abandoned helpers and removes their scratch/jails. This
also runs with the flag OFF. Ambiguous identity or failed cleanup retains the
reservation and fails startup rather than risking a tenant process. Completed
artifacts use ordinary ext4/OCI formats, with no dependency on a live helper.

Pending builds are recovered from the existing `image-builds/<fingerprint>`
artifacts on restart, with or without the flag. New builds add `pending.json`
with the version, fingerprint, workdir, build time, disk backend, and whether
a boot environment was supplied. Verification reads boot environment values
from tmpfs inside the workload VM. Rebuild restored artifacts that had boot
environment values before VERIFY. Supply `workdir` for legacy artifacts that
omit it. The default is `/`. Both bare and `sha256:` fingerprints resolve. Incomplete staging directories
are ignored. For recovered pending builds, VERIFY upgrades only its disposable clone's nkpod
before boot: inside the helper when ON, with the existing confined host mount
pattern when OFF. Pre-H2 completed builds without boot environment values can
still be verified with H3 OFF.
Their original disk and running tenant VMs are untouched. Other explicit rootfs
templates must include a vsock-capable agent supporting `/boot-env` for new boots.

Limitations: registry metadata parsing, authentication, hashing and writing opaque
blobs remain on the host. This does not eliminate Firecracker/jailer vulnerabilities,
provide registry signatures, or solve general build concurrency/leases. Sparse disk
limits are not a shared filesystem quota: reserve capacity for up to 128 GiB helper
scratch + 2 GiB boot disk + 64 GiB received output, on top of tenant disks and cache.
Raw disk transfers currently send zero ranges too (receivers retain all-zero
chunks as sparse holes), so preparation time can increase substantially. The trusted
helper image must be rebuilt/pinned with every relevant nknode, nkpod, mount helper
or runtime-script update. In-flight jobs interrupted by a daemon restart must be
retried; completed pending builds and running workload VMs remain available.

### Boot env (M4, pod layout 15)

Legacy and H3 boots receive the unit’s environment through `PUT /boot-env` on the
host-to-guest vsock control listener, after nkpod health succeeds and before
nknode reports readiness. The legacy payload is `{}` for an empty environment.
Guest-disks boots send `PUT /boot-spec` with the environment and OCI boot
configuration. nkpod
validates names and rejects NUL values, atomically writes root-owned mode-0600
`/run/naoki/runtime.env` on tmpfs, then creates `runtime.env.ready`. If `/run`
is not tmpfs, nkpod mounts tmpfs at `/run/naoki`; failure rejects the PUT.
The launcher waits up to 300 seconds for the marker, then sources the file;
timeout exits non-zero and reports to the console. Exec and PTY read the guest
file beneath request overrides, so live VMs retain their environment across an
nknode restart. BUILD/VERIFY use the same tmpfs path. New VM disks, retained build
disks, durable node state and exported layers do not receive boot env secrets.
A retained build rebooted after the node loses its in-memory environment cannot
recover those values from disk. Already-running adopted VMs keep their original
agent/layout and disks; this change does not erase legacy disk copies. Export
continues excluding the old `usr/local/lib/naoki/runtime.env` and all of `run/`.

**M4 rollout with H3 enabled:** the trusted helper bundles both nkpod and the
launcher generator, and `prepare` installs its bundled nkpod into workload disks.
Rebuilding only the host binary is insufficient. Keep new provisioning paused
while staging this upgrade, and preserve the previous binary, scripts, helper
image and pin for rollback:

1. Build the new trusted helper image **on the node**, using matching M4 Linux
   binaries and this checkout's launcher generator, via the command below. Use a
   new image filename; do not overwrite the helper currently in use.
2. Compute its SHA256 with `sha256sum /path/to/new-helper.ext4`.
3. Update the systemd pin drop-in's `NAOKI_DISK_HELPER_IMAGE` and
   `NAOKI_DISK_HELPER_IMAGE_SHA256` to that exact image and hash.
4. Deploy the matching new nknode, nkpod and rootfs scripts, then apply the new
   binary and helper configuration **in the same restart** (`systemctl daemon-reload`
   followed by `systemctl restart nknode`). Do not allow an intermediate restart
   with the new nknode and old helper. Confirm the startup log
   `disk-helper image pin sha256=<12-character prefix>` matches the new hash.
   Resume provisioning after a disposable boot/exec/PTY smoke test succeeds.

Layout revision **15** invalidates host-built templates; the new helper pin
invalidates helper-built templates. A guest returning HTTP 404 on `/boot-env`
fails boot immediately with an explicit helper image/pin mismatch diagnostic.
There is no fallback to disk injection or an old-agent readiness success.
**M4 rollback:** restore the previous nknode binary and matching runtime sources,
plus the **previous helper image and SHA256 pin together**, in one restart while
new provisioning is paused. Never mix releases. Existing live VMs are adopted
without disk edits; reverting to the previous release restores its disk-env
behavior for new boots. The broader H3/H2 rollback prerequisites below still apply.

### H3 node runbook (operator actions, not performed by this change)

1. On a **Linux provisioning machine**, prepare a trusted root tree for the node's
   architecture with GNU bash/tar/coreutils, util-linux (including loop mounts),
   rsync and e2fsprogs. Do not use a customer image or a tree containing credentials.
   Build static matching binaries with `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build`
   from `source/metalnode`, `source/naokipod` and `source/metalnode/rootfs/naoki-mount-ext4`
   (`-o` to separate output files). Package using:
   ```sh
   sudo source/metalnode/rootfs/build-disk-helper.sh \
     /trusted/root /artifacts/disk-helper.ext4 \
     /artifacts/nknode /artifacts/nkpod /artifacts/naoki-mount-ext4
   ```
   Keep its printed SHA256. The script uses `mkfs.ext4 -d` on trusted input and never
   mounts a customer disk. Install the image root-owned, mode 0600, on the node.
   Verify the guest kernel has built-in EXT4_FS, BLK_DEV_LOOP, DEVTMPFS,
   VIRTIO_BLK and VIRTIO_VSOCKETS; a stock kernel lacking loop devices is insufficient.
   The helper init accepts `/dev` already mounted by CONFIG_DEVTMPFS_MOUNT;
   otherwise it mounts devtmpfs before preparing scratch. Images built before
   this check must be rebuilt and their SHA256 pin updated: the original init
   failed with `mount: /dev: devtmpfs already mounted on /dev.`, then
   `Kernel panic - not syncing: Attempted to kill init! exitcode=0x00002000`
   on the node's 6.1.102 kernel, before nkpod could listen on vsock.
   Verify H1's systemd/cgroups and matching jailer/Firecracker prerequisites too.
2. Deploy the matching binaries/scripts with H3 **OFF**. Record stage and prod VM
   PIDs with `nknode list`; exercise their exec/PTY after restart. Inventory completed
   pending build fingerprints before deployment. After restart, verify and publish
   a disposable pending build without boot environment values. Supply the original
   workdir for legacy artifacts. Keep backups of binaries, scripts, and build
   artifacts. Keep existing templates and disks.
3. Reserve the capacity above and enable a separate systemd drop-in, for example
   `/etc/systemd/system/nknode.service.d/disk-helper.conf`:
   ```ini
   [Service]
   Environment=NAOKI_DISK_HELPER=1
   Environment=NAOKI_DISK_HELPER_IMAGE=/var/lib/naoki/disk-helper.ext4
   Environment=NAOKI_DISK_HELPER_IMAGE_SHA256=<sha256-from-provisioning>
   ```
   Keep `NAOKI_FIRECRACKER_JAILER=1`. Run `systemctl daemon-reload` and
   `systemctl restart nknode`. A bad pin must make new disk operations fail,
   without preventing adoption or reverting to host mounts.
4. Create a disposable OCI workload with env, a larger rootfs and an ephemeral
   volume through the normal API. Check exec/PTY, variables and capacity inside
   the workload. Exercise BUILD → VERIFY → PUBLISH, pull the result, and verify
   the exported image excludes `runtime.env`. Repeat using a preexisting pending
   build without boot environment values, including one predating H2 if present.
   Rebuild restored artifacts that had boot environment values before VERIFY.
   During each operation, inspect `journalctl -u nknode` for `disk-helper: started`, the helper's `config.json`
   (vsock, two disks, **no** network interfaces), `ps -o pid,uid,gid,args -p <pid>`,
   `/proc/<pid>/root`, and its cgroup limits (`200000 100000`, `2684354560`, `0`).
   Observe the **host** mount table and process execution tracing: no customer
   ext4 loop mount, `e2fsck`, `resize2fs`, `mkfs.ext4` or tar extraction should run
   there for these operations. Kernel/loop/parser smoke tests are mandatory;
   portable Go tests cannot substitute for them.
5. Cancel a disposable job and restart nknode during another helper operation.
   Check abandoned helper PID, reservation, chroot and scratch are removed, retry
   succeeds, and preexisting stage/prod VM PIDs and completed pending builds survive.
   In a lab, repeat with malformed filesystem images, insufficient scratch and
   helper OOM/timeout; require failure without host fallback or partial installation.
6. **Flag rollback:** remove only `disk-helper.conf` (or set the flag to `0`),
   `daemon-reload`, restart this binary. Startup cleans abandoned helpers; workload
   VMs, new pending builds and normal H2 control remain usable. New disk work goes
   back to the host pipeline, reopening findings 1/4. Leave the helper image/cache
   available until verification completes. **Binary rollback to H2:** first turn
   H3 OFF and confirm no helper PID/reservation remains; finish/publish pending
   builds before reverting, since the H2 binary cannot restore their in-memory map.
   Rollback further than H2 also requires the existing vsock/jailer drain procedures.

## API auth

`NAOKI_NODE_API_AUTH` controls bearer authentication on the node HTTP API
(default `127.0.0.1:8090`, or `:8090` when `required`), including the terminal WebSocket upgrade. `GET /healthz`
always remains open.

- `off` (default): no credentials are checked. The API can boot machines and run
  commands in them, so keep it on loopback or a private network in this mode. The
  node logs a warning when it listens elsewhere without `required`.
- `optional`: accept missing Authorization headers and log
  `api auth: unauthenticated caller` once per route pattern and remote IP per
  hour. A present but invalid header receives HTTP 401.
- `required`: missing or invalid credentials receive HTTP 401 with the existing
  JSON error envelope and code `UNAUTHENTICATED`.

Set `NAOKI_NODE_API_TOKENS_FILE` to a root-owned regular file with mode `0600`
(or `0400`). One `label:token` per line; blank lines and lines starting with `#`
are ignored. For example (placeholders only):

```text
# Separate credentials for the shared node's callers
stage:<stage-token>
prod:<prod-token>
local:<local-development-token>
```

Tokens cannot contain whitespace. Comparisons use constant-time checks of
fixed-size hashes against every configured token. Successful authentication
logs only the matched label at debug level, limited to once per label, route
pattern and remote IP per hour. Caller IP comes from the connection, not
forwarding headers. Token values are never logged.

If the file is missing, unreadable, group/world readable, not root-owned,
empty or malformed, the result depends on the mode. `optional` logs
`WARNING: api auth: DISABLED (behaving as off)` and serves as `off`. `required`,
or a mode the node does not understand, logs
`WARNING: api auth: REJECTING ALL API REQUESTS until fixed` and answers 401 to
everything but `GET /healthz`. Either way the node keeps adopting existing
microVMs: adoption does not go through the API.

Roll out in this order:

1. Install the file with distinct stage, prod and local credentials. Set
   `NAOKI_METALNODE_ADDR` if callers are on other hosts: `off` and `optional`
   listen on loopback by default. Start the node with `optional` and confirm the startup log reports that mode.
2. Deploy each control plane with its own
   `INTERNAL__ENVIRONMENT__MICROVM__NODE_TOKEN`. This key supplies both the
   ecosystem driver (including terminal) and the microVM image builder. An empty
   token sends no Authorization header. Direct remote-driver users can set
   `remote.WithBearerToken(token)`; the opt-in live tests use the same config key.
3. Watch the optional-mode logs until there are no unauthenticated callers.
   Exercise stage, prod, local development, terminal and image-build flows;
   include infrequent callers in the observation window.
4. Restart the node with `required`, confirming its startup log reports that
   mode rather than the fallback warning.

For rotation, add a new labeled token line while retaining the old line and
restart the node to load both. Deploy callers with the new token, verify their
traffic, then remove the old line and restart again. Token files are loaded at
startup; SIGHUP reload is not implemented. Keep both credentials accepted until
all callers have switched. Returning to `optional` or `off` also takes a
restart.

### Guest-owned images (`NAOKI_GUEST_DISKS=1`)

Build on a trusted Linux host of **each target architecture** (amd64 or arm64;
`build-initramfs.sh` selects the host architecture). From the repo root:

```sh
ARCH=arm64 # amd64 on the x86 build host
GOCACHE=$PWD/.gocache GOTOOLCHAIN=go1.27.3 CGO_ENABLED=0 GOOS=linux GOARCH=$ARCH \
  go build -C source/naokipod -o /tmp/nkpod-$ARCH .
source/metalnode/rootfs/build-initramfs.sh /tmp/nkpod-$ARCH /tmp/guest-disks-artifacts
sha256sum /path/to/vmlinux
```

The script needs Python 3, binutils, e2fsprogs and gzip, and prints the cpio's
SHA256. Install the cpio and matching kernel root-owned/read-only on the node;
set `NAOKI_INITRAMFS` to its absolute path, `NAOKI_INITRAMFS_SHA256` to the
printed digest and `NAOKI_KERNEL_SHA256` to the installed kernel's digest.
The kernel is `$NAOKI_METALNODE_DATA_DIR/vmlinux`. Both pins are mandatory and verified
once; changing an artifact or pin requires a daemon restart. This path never
uses the unpinned kernel download fallback. Build with `rootfs/build-naoki-kernel.sh`;
`CONFIG_BLK_DEV_INITRD`, `CONFIG_EXT4_FS`, `CONFIG_VIRTIO_BLK`,
`CONFIG_VIRTIO_VSOCKETS` and `CONFIG_DEVTMPFS` must all be `y`.

Require **Firecracker and jailer v1.17.0**, including for H3/legacy boots; the
deploy script checks and installs both. On amd64 every new VM masks AMD SVM
(CPUID `0x80000001`, ECX bit 2) and Intel VMX (`0x1`, ECX bit 5) through
`cpu-config.cpuid_modifiers`, preserving other bits. `NAOKI_EXPOSE_NESTED_VIRT=1`
opts out; arm64 has no CPU modifier. Guest-disks boot args include `quiet` and
omit arm64 `keep_bootcon`. Each launched VM keeps only a 64 KiB RAM console tail;
boot failures log up to 4 KiB, sanitized and quoted as untrusted guest output.
Console contents are never returned by the API.

| `NAOKI_GUEST_DISKS` | `NAOKI_DISK_HELPER` | New VMs/images |
| --- | --- | --- |
| `1` | any | Trusted initramfs, guest import/export; no helper |
| unset/other | `1` or `true` | Existing H3 disk helper |
| unset/other | unset/other | Legacy host disk path |

Rollback: unset `NAOKI_GUEST_DISKS` and restart nknode, retaining the data directory,
kernel/initramfs and pins. No drain is needed: running VMs are readopted using
persisted backend and live config evidence, without disk preparation or another
`/boot-spec`; exec/PTY and destruction keep using their existing transport.
Pending builds retain their backend. After a restart, VERIFY of a build that had
env requires rebuilding because resolved env is deliberately not persisted.
Keep the pins until pending guest-disks builds have finished or expired.

Legacy templates use `rootfs/templates/image-*.ext4`, H3 uses
`image-*-helper.ext4`, and guest import uses the revision/arch namespace below.
Private verify photos are `image-builds/<repository-scoped-key>/template.ext4`.
Running VMs retain template references; active VERIFY/publish references protect
pending photos from expiry. Cache budgets may temporarily be exceeded while in use.

`NAOKI_VERIFY_PARALLEL` bounds concurrent VERIFY steps per request (default `8`, range `1`–`16`; `1` runs sequentially; invalid values log a warning and use `8`).

Every VM drive and interface gets a generous Firecracker rate limiter, so one VM cannot take the node's whole disk or uplink: `NAOKI_VM_DISK_MBPS` (default `1000`), `NAOKI_VM_DISK_IOPS` (default `50000`) and `NAOKI_VM_NET_MBITPS` (default `500`, each direction). Each allows a one-time burst of twice its rate; `0` disables that limit.

`NAOKI_OCI_DOCKERHUB_MIRROR` (for example `<account>.dkr.ecr.us-east-1.amazonaws.com/ecr-public`) pulls Docker official images (`library/*`, such as `alpine:3.20`) through the ECR pull-through cache for ECR Public with the node's ECR login, instead of anonymously from Docker Hub. Digests are identical, so existing templates stay valid; the cache refreshes tags at most daily. A failed mirror pull falls back to Docker Hub. The node's IAM policy needs the `ecr-public/*` statement in `scripts/metalnode/create-ovh-ecr-iam-user.sh`. The Terraform file is outside the published repository.

Phase timings are nknode log records `phase op=… id=… name=… ms=…` (service
journal or foreground stderr): resolve/pull, clone/import/photo, VMM start,
trusted-init-ready, export-quiesce, export-stream, gzip-digest, verify and total.
The two export stream timings overlap.

For the Lima lab, use the existing Linux/KVM lab and a **separate data directory**
(e.g. `/var/lib/naoki-guest-disks`, not the stock lab directory). Build nkpod and
the cpio inside that VM, install the matching pinned kernel there, and start the
lab nknode with `NAOKI_METALNODE_DATA_DIR=/var/lib/naoki-guest-disks`, the two SHA256
pins, `NAOKI_INITRAMFS`, `NAOKI_GUEST_DISKS=1`, and the usual jailer configuration.
Verify `firecracker --version` and `jailer --version` both report v1.17.0 first:
v1.11's jailer panics on Lima hosts missing
`/sys/devices/system/cpu/cpu0/cache/index0/size`. Exercise a cold import, warm boot,
build/export/verify/publish, then restart with the flag off while a VM is running.


**Second instance on one host.** Set `NAOKI_METALNODE_INSTANCE=g` (one lowercase
letter `g`–`z` except `n`; unset/empty keeps all existing names). Before startup,
a named instance requires explicit non-default `NAOKI_METALNODE_DATA_DIR`,
`NAOKI_METALNODE_STATE`, `NAOKI_METALNODE_ADDR`, `NAOKI_METALNODE_SUBNET_PREFIX`,
`NAOKI_JAILER_CHROOT_BASE`, `NAOKI_JAILER_UID_MIN`,
`NAOKI_NODE_PUBLISH_PORT_MIN`/`NAOKI_NODE_PUBLISH_PORT_MAX`, and
`NAOKI_OCI_CACHE_DIR`. Keep paths, addresses, subnets and UID/publish-port ranges
distinct and non-overlapping with the other instance's actual configuration;
the startup guard compares against stock defaults, not another daemon's env.
Named bridges, TAPs, firewall chains and jumps are isolated even from an older
nknode binary. Each instance applies its configured limits to host-wide
commitments tracked by the shared admission ledger. Network setup manages a
separate dnsmasq process for each project bridge.


Deploy a named OVH instance with `NAOKI_NODE_INSTANCE=gd`. This deploy name must
match `[a-z][a-z0-9-]{0,15}`; it is separate from `NAOKI_METALNODE_INSTANCE=g`.
First copy [the instance example](systemd/nknode-instance.env.example) to
`/etc/naoki/nknode-gd.env` on the host (root-owned, mode `0640`), preserve the
stage mirror value and tokens-file path, and adjust the isolated settings.
The data dir must be `/var/lib/naoki-gd`. Install a trusted Linux-built kernel
at the example's `NAOKI_KERNEL_SOURCE` path, or omit that input and provision
`/var/lib/naoki-gd/vmlinux` with its `NAOKI_KERNEL_SHA256` yourself. The host
needs the initramfs builder's Python 3, binutils, e2fsprogs and gzip dependencies.
From the repo root, run:

```sh
NAOKI_NODE_INSTANCE=gd NAOKI_OVH_HOST=ubuntu@naoki-node-1 \
  bash scripts/metalnode/deploy-ovh-node.sh
```

The deploy stages sources under `/opt/naoki/instances/gd` (or
`$NAOKI_OVH_REMOTE_BASE/instances/gd`), builds and checks the pinned Go binaries,
verifies a private Firecracker/jailer v1.17.0 pair under the instance's `bin/`,
and replaces `nknode-gd` and `nkpod` by rename. It copies `rootfs/` into
`/var/lib/naoki-gd/rootfs-src/rootfs`, builds the trusted initramfs on the Linux
host from the installed static nkpod, and installs it as `0444` under `art/`.
Only its two initramfs pins are rewritten in the env file; when
`NAOKI_KERNEL_SOURCE` is set, the kernel is also installed as `0444` by rename
and its pin updated. Other env settings are preserved. Finally it installs
`nknode@.service`, enables/starts `nknode@gd` (restarting an active instance),
and prints its status and log tail. The default deploy path remains unchanged
when `NAOKI_NODE_INSTANCE` is unset.

To migrate the inline-env `nknode-gd.service`, copy its `Environment=` assignments
into `/etc/naoki/nknode-gd.env`: remove the `Environment=` prefix and any outer
systemd quoting so each line is `KEY=value`. Keep the daemon instance letter
`g`, data/state paths, subnet, UID range and publish range unchanged so readoption
finds the existing VMs. Merge the example's private binary paths and artifact
settings, then stop and disable the old unit before running the deploy above:

```sh
sudo systemctl stop nknode-gd.service
sudo systemctl disable nknode-gd.service
# Run the named deploy from the repo root as shown above; it starts the template.
# If the template and artifacts are already installed, start it on the host:
sudo systemctl daemon-reload
sudo systemctl enable --now nknode@gd
```

Readoption keeps the running VMs; no drain is needed. The old unit must retain
`KillMode=process` for those VMs to survive its stop. The named deploy never
stops or changes the default `nknode.service`, its env file or its data dir.


The booting VM imports a cold image itself; no helper VM is used. The host
resolves the Linux manifest, reads bounded config JSON, and verifies/caches only
compressed blob bytes. The template key is the manifest digest, architecture
and import revision (currently 2), independent of nkpod. Templates occupy the
`rootfs/templates/guest-import-2/<arch>/<key>/` namespace. The existing per-template
lock spans import and photo publication, so concurrent misses wait and clone.

A cold root is sparse and fixed at `NAOKI_GUEST_IMPORT_ROOT_MB` (default
8192 MiB, range 64–32768), independent of the requester. Requests above 32768 MiB
fail on both cold imports and cached clones. Admission resolves the manifest
digest and reserves the logical work disk and photo sizes before a cache miss. Its boot descriptor marks the root `import`. Trusted init
writes the seed, grows ext4, and connects to host CID 2, vsock port **10001**.
The host listens at `<vsock UDS>_10001`; with the jailer this is
`<jail root>/run/vsock.sock_10001`. Existing control and `/export` remain on
vsock **9090**. The importer TAP is up for kernel `ip=` carrier detection but
detached from the project bridge until `photo-taken`; only then is it attached.

Each import record is a four-byte big-endian JSON length, at most 4096 JSON
bytes, then exactly `size` bytes for a `layer` record. Layer JSON includes
`type`, `mediaType`, `digest`, `size`, and `diffID`. Gzip, zstd and uncompressed OCI
layers are supported. An `end` record terminates the layers. The guest verifies
compressed SHA256 and uncompressed DiffID while extracting through `os.Root`,
without staging layers. Limits are 4096 layers, 32 GiB compressed input, 32 GiB
uncompressed tar bytes, 32 GiB extracted file bytes (including sparse expansion),
1,000,000 entries (including implicit directories), 1 MiB tar header metadata,
a 64 MiB zstd decoder memory/window limit, and ten minutes. Symlink xattrs are
skipped; `security.capability` and `user.*` are preserved for ordinary files and
directories. Failures send a final `error` frame with a sanitized reason capped
at 512 bytes; the host quotes it as untrusted diagnostic text.

After sync and a clean unmount, the guest sends `import-done` with advisory
`bytes` and `files`. The host sparse-copies the disk into a staging directory,
writes start-spec and photo metadata (manifest, revision, architecture, logical
size), syncs the files, and atomically renames the directory. It does not parse
the disk. `photo-taken` lets the guest remount and finish normal boot. Cache hits
use `cp --sparse=always` and truncate to the larger of template/requested size.

For builds, trusted nkpod's `POST /export` asks PID 1 to stop restarting the
workload, kills remaining userspace processes (30-second limit), syncs, and
remounts `/` read-only. A busy remount fails the build. Tar export stays on the
root filesystem and excludes work mounts, `/proc`, `/sys`, `/dev`, `/run`,
`/tmp`, `/var/tmp`, `/.naoki`, `lost+found`, and the legacy runtime environment
(including its resolved location). The host requests `Accept-Encoding: identity`, disables HTTP decompression,
and rejects any `Content-Encoding` or a content type other than `application/x-tar`.
The raw stream cap is the minimum of the build byte limit, output reservation,
and allocated root bytes × 1.1 plus 1 KiB per allowed file. M3 filesystem
headroom is checked before and throughout copying; the root and output allocation
are rechecked before retention and after the VM stops. Failures remove partial
outputs. Raw bytes determine the DiffID; BestSpeed gzip produces the blob hash.
It writes OCI JSON directly from base image metadata plus IMAGE.CMD and a default
PATH only when missing; build environment variables never enter the config.

After successful export the host stops that VM and retains its sparse root as
a verify-only photo, root-owned 0644 in a root-owned 0700 host directory. Each
VERIFY step shares that photo as read-only vda and gets a fresh, truncate-only
sparse vdb of the same logical size, reserved like a new work disk. Existing
work disks follow at vdc onward. Trusted init mounts vda at `/lower` with `ro`
(no `noload`, no resize; journal recovery fails on the read-only device), seeds
and grows vdb at `/upper`, creates `upper` and `work` directories there (0755),
and mounts overlayfs at `/newroot`. Work disks and trusted tmpfs follow as usual.
Switch-root cleanup skips the lower/upper device IDs and leaves those mounts on
the old initramfs; only `/newroot` is moved, followed by chroot, cwd reset and
exec, with no old-root directory descriptors retained. Thus the private backing
mounts are outside the workload root and cannot be reached through `/lower` or
`/upper` there. IMAGE.ENV/WORKDIR are reapplied. The photo stays read-locked during
setup and reference-counted while in use; jail staging hardlinks it read-only
without changing ownership. Interrupted overlay VERIFY VMs are stopped during
restart reconciliation and their private disks/jails are garbage-collected.
Expiry or successful publication removes the photo after its users finish. Publication uses the existing OCI uploader; later boots of the
published image use the normal guest import path. With the flag off, the legacy
and H3 paths retain their existing behavior.
