# Kata Containers — local dev environment

This page covers how to get the Kata-backed container runtime adapter
(IP-183) running locally on **macOS**, **Linux**, and **Windows (WSL 2)**.

## TL;DR for job-flow work

1. In `source/service/presentation/service/.env`, set `NAOKI_JOBS_ENABLED=true`.
2. Run the server:

   ```bash
   go run -C scripts/service/start .
   ```

   This brings the Kata Lima VM up automatically (idempotent — fast if it's already up) and sets `NAOKI_CONTAINERD_ADDRESS` for the server.

3. If you're on a host with containerd installed natively and want to skip Lima, pass `--nolima`:

   ```bash
   go run -C scripts/service/start . --nolima
   ```

`service-start` picks the right Lima template for your host automatically:

| OS | Template | Backend |
|---|---|---|
| macOS | `scripts/kata/$lima/darwin.yaml` | Apple Virtualization.framework + nested virt |
| Linux | `scripts/kata/$lima/linux.yaml` | QEMU + nested virt (host kernel must enable nested KVM) |
| Windows | `scripts/kata/$lima/wsl2.yaml` | WSL 2 (experimental in Lima; needs Windows 11 22H2+) |

> **Validation status**: the macOS template is validated end-to-end. The Linux and Windows templates are implemented but have not yet been booted on real hardware — they may need small tweaks (image URLs, WSL 2 socket forwarding). File issues / patch the YAML when you first run them.

## How it works (all platforms)

The Go adapter dials a containerd socket and runs containers under the
`io.containerd.kata.v2` runtime handler. Kata launches each container
inside its own micro-VM (QEMU), giving strong process/filesystem/network
isolation.

Kata requires hardware-assisted virtualization (KVM on Linux). The setup
path depends on your OS:

| OS | KVM available? | What you need |
|---|---|---|
| Linux | Yes, natively | Install containerd + Kata directly. |
| macOS | No (Apple hw has no KVM) | Lima VM wraps a Linux guest that has KVM via nested virt. |
| Windows | Yes, inside WSL 2 (Win 11 22H2+) | Set up WSL 2 with Ubuntu 24.04, then follow the Linux path. |

---

## macOS

### What this sets up

- A Lima-managed Ubuntu 24.04 VM called `naoki-kata`.
- Inside the VM: `containerd` with the `io.containerd.kata.v2` runtime
  handler registered.
- On the host: the guest's containerd socket forwarded to
  `/tmp/naoki-containerd.sock`.

The Go adapter (and `ctr` from the host, if you install it) talks to
that forwarded socket. The adapter itself runs natively on macOS — you
do not need Go inside the VM.

#### Prereqs (macOS)

- macOS on Apple Silicon or Intel.
- ≥ 8 GiB of RAM free for the VM (configurable in `scripts/kata/$lima/darwin.yaml`).
- Lima installed: `brew install lima` (validated against `limactl 2.1.1`;
  if you are on a newer version and something misbehaves, note it in the
  PR that bumps this doc).

### Prereqs (Linux)

- Host kernel with **nested virtualization** enabled:
  ```bash
  # Intel
  cat /sys/module/kvm_intel/parameters/nested   # must print Y
  # AMD
  cat /sys/module/kvm_amd/parameters/nested     # must print 1
  ```
  If off, enable persistently:
  ```bash
  echo "options kvm_intel nested=1" | sudo tee /etc/modprobe.d/kvm-nested.conf
  # or kvm_amd for AMD
  sudo modprobe -r kvm_intel && sudo modprobe kvm_intel
  ```
- Lima installed (`brew install lima` via Homebrew-on-Linux, your distro package, or the release tarball).
- ≥ 8 GiB of free RAM.

### Prereqs (Windows)

- Windows 11 22H2+ (build 22621) with WSL 2 updated: `wsl --update`.
- `/dev/kvm` available inside WSL 2 (verify after first boot).
- Lima installed: `winget install --id=canonical.limactl` or Scoop.
- Go toolchain on `PATH` (lifecycle commands under `scripts/kata/` are Go
  programs — no POSIX shell required on Windows).

### Bring it up

```bash
go run -C scripts/kata/start .
```

First run downloads the Ubuntu cloud image and installs the Kata static
release; expect ~5 minutes. Subsequent starts are fast.

Verify it worked:

```bash
go run -C scripts/kata/status .
go run -C scripts/kata/smoke .
```

`smoke` must print `hello from kata` and exit 0. If it does, the
runtime handler is registered and the socket forward is live.

### Using the socket

```bash
export NAOKI_CONTAINERD_ADDRESS=/tmp/naoki-containerd.sock
```

Example with `ctr` if you have it installed on the host:

```bash
ctr --address /tmp/naoki-containerd.sock --namespace naoki \
  run --rm --runtime io.containerd.kata.v2 \
  docker.io/library/alpine:3.20 demo echo hi
```

### Day-to-day (macOS)

| Command | What it does |
|---|---|
| `go run -C scripts/kata/start .` | Start (or create) the VM. |
| `go run -C scripts/kata/stop .` | Stop the VM; preserves disk. |
| `go run -C scripts/kata/status .` | Show VM state and socket presence. |
| `go run -C scripts/kata/shell .` | Open a shell inside the VM (extra args forwarded to `limactl shell`). |
| `go run -C scripts/kata/smoke .` | Run the end-to-end Kata smoke test. |
| `limactl delete naoki-kata` | Wipe the VM (use when bumping Kata or the base image). |

### Bumping the pinned Kata version

Edit `KATA_VERSION` in `scripts/kata/$lima/darwin.yaml`, then:

```bash
limactl delete naoki-kata
go run -C scripts/kata/start .
go run -C scripts/kata/smoke .
```

The provisioning script only runs on first boot, so the delete + recreate
is required.

---

## Linux

Kata runs natively — no VM wrapper needed.

### Prereqs

- A distro with KVM support (verify: `ls /dev/kvm` should exist).
- `containerd` ≥ 2.0.
- Kata Containers installed. The quickest path is `kata-deploy`:

```bash
kubectl apply -f https://raw.githubusercontent.com/kata-containers/kata-containers/main/tools/packaging/kata-deploy/kata-deploy/base/kata-deploy.yaml
```

Or install the static release manually (same approach as the Lima
provisioner in `scripts/kata/$lima/darwin.yaml` — adapt the
`KATA_VERSION` and architecture vars for your host).

- Register the runtime handler with containerd by adding to
  `/etc/containerd/config.toml`:

```toml
version = 2
[plugins."io.containerd.grpc.v1.cri".containerd.runtimes.kata]
  runtime_type = "io.containerd.kata.v2"
```

Then `sudo systemctl restart containerd`.

### Using the socket

The containerd socket is already on the host at the default location:

```bash
export NAOKI_CONTAINERD_ADDRESS=/run/containerd/containerd.sock
```

You may need `sudo` or to add your user to the `containerd` socket group
depending on your distro's permissions.

Verify end-to-end:

```bash
sudo ctr image pull docker.io/library/alpine:3.20
sudo ctr run --rm --runtime io.containerd.kata.v2 \
  docker.io/library/alpine:3.20 kata-test \
  /bin/sh -c 'echo "hello from kata"'
```

---

## Windows (WSL 2)

WSL 2 runs a real Linux kernel and exposes `/dev/kvm` on Windows 11
22H2 (build 22621) or later. Older Windows versions do not have nested
virt in WSL 2 and cannot run Kata.

### Prereqs

- Windows 11 22H2+ with WSL 2 (`wsl --version` to check; update with
  `wsl --update`).
- Ubuntu 24.04 WSL distro: `wsl --install -d Ubuntu-24.04`.
- Verify KVM is available inside WSL: `ls /dev/kvm` should exist.

### Setup (inside the WSL 2 shell)

Follow the Linux steps above from inside your WSL 2 Ubuntu shell — the
procedure is identical. Install containerd and Kata, register the
runtime handler, restart containerd.

The socket lives at `/run/containerd/containerd.sock` inside WSL 2.

### Using the socket from Go / the terminal

**Option A — work entirely inside WSL 2:** Run `go test` and the adapter
from the WSL 2 shell pointing at the local socket:

```bash
export NAOKI_CONTAINERD_ADDRESS=/run/containerd/containerd.sock
go test -C source/service/adapters/container/kata -tags=integration_kata -count=1 ./...
```

**Option B — access the socket from Windows:** WSL 2 sockets are not
directly accessible from native Windows processes. Run the Go toolchain
inside WSL 2 (option A) rather than from a Windows terminal.

---

## Integration tests (Go adapter)

The `integration_kata` build tag runs the acceptance suite under
`source/service/adapters/container/kata/` (including `integration_test.go`
and `runtime_integration_test.go`).

Set the socket for your platform, then from the repo root:

```bash
# macOS
export NAOKI_CONTAINERD_ADDRESS=/tmp/naoki-containerd.sock

# Linux / WSL 2
export NAOKI_CONTAINERD_ADDRESS=/run/containerd/containerd.sock

go test -C source/service/adapters/container/kata -tags=integration_kata -count=1 ./...
```

The first run pulls a pinned Alpine image by digest; expect several
minutes and a working network from the VM. Linux CI runs the same tests
in `.github/workflows/kata-integration.yml`.

---

## Troubleshooting

- **`/tmp/naoki-containerd.sock` missing (macOS).** VM may not be up, or the
  port-forward is still being established — give it a few seconds after
  `start` returns, then re-check with `status`.
- **Permission denied on the socket.** The macOS provisioner `chmod 666`'s the
  guest socket; if you rebuilt containerd, re-run via
  `go run -C scripts/kata/shell . -- sudo chmod 666 /run/containerd/containerd.sock`.
  On Linux/WSL 2, add your user to the socket group or use `sudo`.
- **Nested-virt errors / `kata` workloads hang (macOS).** Confirm both `vmType: vz`
  and `nestedVirtualization: true` are set in `$lima/darwin.yaml`. `vmType: vz`
  selects Apple Virtualization.framework, but without `nestedVirtualization: true`
  it does not expose `/dev/kvm` to the guest, and Kata's QEMU fails to
  initialize with `failed to initialize kvm: No such file or directory`.
- **`/dev/kvm` missing (Linux / WSL 2).** On Linux: check that your kernel
  has KVM modules loaded (`lsmod | grep kvm`). On WSL 2: you need Windows
  11 22H2+ and a fully updated WSL 2 kernel (`wsl --update`); older
  versions do not expose KVM.
- **Stale snapshot blocks container creation.** If you see
  `snapshot "name": already exists`, a previous container wasn't cleaned
  up. Remove it: `sudo ctr containers rm <name>` then retry.
- **Inspect guest state (macOS).** `go run -C scripts/kata/shell .` then
  `sudo journalctl -u containerd -n 200`, or
  `sudo ctr --namespace naoki containers ls`.
- **Kata release URL 404s.** The GitHub release asset naming has changed
  in the past. If the version we pin is gone, read the latest Kata
  release page and adjust the URL in `$lima/darwin.yaml`.

---

## Isolation caveat — read this before drawing security conclusions

On macOS, local Kata runs inside a Lima VM using nested virtualization
(QEMU inside Apple Virtualization.framework). On WSL 2, it runs under
Microsoft's hypervisor. Both are functional but materially weaker than
native hardware virtualization in prod: slower, with a larger attack
surface, and not all CPU features passthrough the same way.

**Do not treat a passing isolation test on your laptop as evidence that
the same isolation holds in prod.** CI (on Linux) is the authority for
Kata isolation claims. Local is for iterating on the adapter code, not
for security evaluation.
