# Naoki microVM spike (ovh-investigation)

Firecracker-based sandbox path for Naoki environments. **Lab:** Lima on Mac. **Target:** OVH dedicated bare metal + AWS tunnel.

Guest OS scope today: **Linux** workloads only. Windows and Mac guests are future; APIs use neutral names (`EnvironmentsProvider`, workspace mount paths from NAOKIFILE).

## Layout

| Path | Purpose |
|------|---------|
| `lima/firecracker-naoki.yaml` | Lima VM with nested virt + Firecracker |
| `node-agent/` | HTTP daemon on the Node (boot/exec/destroy) |
| `guest-agent/` | In-guest exec server |
| `scripts/` | rootfs build, kernel fetch, spike runners |
| `boot-smoke/` | Integration tests (phases, preview HTTP, bridge DNS) |
| `images/boot-spike/` | Linux guest image for boot-path smoke (git + curl + nc) |

## Architecture

```text
naoki-agents (Go) ──HTTP──► node-agent ──► Firecracker microVM(s)
                              │                    │
                    per-job linux bridge ◄── tap ──┘
                    host port publish (socat) ──► preview/proxy upstream
                    dnsmasq on bridge ──► service DNS (api, web, …)
```

Platform-only steps (git push, PR materialize) stay in orchestration use cases — **not** in this adapter.

## Local spikes

Requires: Docker (registry on `:11032`), Lima `firecracker-naoki`, Go 1.25+.

```bash
chmod +x tools/microvm/scripts/*.sh
./tools/microvm/scripts/run-provision-spike.sh   # adapter smoke ~3s
./tools/microvm/scripts/run-boot-spike.sh        # phases boot path ~8s
./tools/microvm/scripts/run-preview-spike.sh     # host HTTP + bridge DNS ~20s
```

Lima forwards `8090` (node-agent) and `18000-18100` (published preview ports).

## Service wiring

Overlay `.env` (see commented block in `.env.example`):

```bash
INTERNAL__ENVIRONMENT__PROVIDER=microvm
INTERNAL__ENVIRONMENT__MICROVM__NODE_URL=http://127.0.0.1:8090
```

Optional tuning: `INTERNAL__ENVIRONMENT__MICROVM__{REQUEST_TIMEOUT,POLL_INTERVAL,PROVISION_TIMEOUT,DELETE_TIMEOUT,TTL_MINUTES}`.

Adapter-only smoke:

```bash
cd source/service/adapters/environments/microvm
NAOKI_MICROVM_SMOKE=1 go test -v -run TestSmokeLocalNodeAgent
```

## v0 limits (this PR — local complete)

| Done locally | Still Cloud + OVH |
|--------------|-------------------|
| Job bridge + dnsmasq service DNS | Tailscale / WireGuard tunnel |
| Host port publish → `ContainerReachableAddr` | Stage `MICROVM__NODE_URL` on remote node |
| Multi-service boot coalescing | Rootfs cache pipeline (ECR → NVMe) |
| Preview HTTP from host (socat) | Public `*.environments.<domain>` via tunnel |
| `CopyPath` unsupported | node-agent mTLS, egress allowlist |

## Next: Cloud + OVH

1. **OVH** — RISE-1 64GB, Ubuntu, `/dev/kvm`, install node-agent + Firecracker
2. **Tunnel** — Tailscale spike (AWS ↔ OVH), then WireGuard + Terraform
3. **Stage** — `INTERNAL__ENVIRONMENT__MICROVM__NODE_URL` → Tailscale IP; `NAOKI_NODE_PUBLISH_HOST` → node reachable from API
4. **Images** — rootfs cache on node NVMe from NAOKIFILE builds
5. **Hardening** — nftables egress allowlist, rootfs RO, node-agent auth

Planning: `workspace/scoped/ovh-investigation/planning-nodes-pods-ovh.md`

## Pod runtime contract v2

Rootfs templates from `build-rootfs-from-oci.sh` stamp `pod-runtime:v2`. Every Pod must boot as **Linux with systemd**:

| Layer | Responsibility |
|-------|----------------|
| **systemd (PID1)** | Boot, tmpfs, registered `.service` units |
| **naoki-pod-prep.service** | Link up `eth0`, optional docker prerequisites (iptables-legacy, daemon.json) |
| **docker.service** | Enabled when present in rootfs (e.g. supabase / compose stacks) |
| **naoki-pod-agent.service** | HTTP exec API on `:9090` (`guest-agent` binary) |
| **SETUP / NAOKIFILE** | Dev only — same role as `check-service-e2e` on `ubuntu-latest` |

OCI images **must include systemd** (Debian/Ubuntu base). Alpine-only images fail template build with a clear error.

Kernel boot args include `systemd.unified_cgroup_hierarchy=0` for docker.io on Debian in Firecracker.

Log: `workspace/scoped/ovh-investigation/log-202608311633-architecture-reset.md`

