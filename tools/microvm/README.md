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
| `boot-smoke/` | Integration test module (phases + microvm; not in CI unit suite) |
| `images/boot-spike/` | Linux guest image for boot-path smoke (git + curl) |

## Architecture

```text
naoki-agents (Go) ──HTTP──► node-agent ──► Firecracker microVM(s)
                              ▲
                    EnvironmentsProvider adapter `microvm`
                    Shared boot path: `phases.BootService` (same as docker / aws-lambda)
```

Platform-only steps (git push, PR materialize) stay in orchestration use cases — **not** in this adapter.

## Local spikes

Requires: Docker (registry on `:11032`), Lima `firecracker-naoki`, Go 1.25+.

```bash
chmod +x tools/microvm/scripts/*.sh
./tools/microvm/scripts/run-provision-spike.sh   # adapter smoke ~3s
./tools/microvm/scripts/run-boot-spike.sh        # boot group path ~8s
```

## Service wiring

Overlay `.env` (see `.env.microvm.local.example`):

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

## v0 limitations (this PR)

- One microVM per environment group (multi-service bridge next)
- `CopyPath` unsupported
- Guest egress NAT enabled in lab (`NAOKI_MICROVM_DISABLE_GUEST_EGRESS=1` to disable)
- Node-agent has no auth/TLS (lab only)

## Next: Cloud + OVH

1. **OVH** — RISE-1 64GB, Ubuntu, `/dev/kvm`, install node-agent + Firecracker
2. **Tunnel** — Tailscale spike (AWS ↔ OVH), then WireGuard + Terraform
3. **Stage** — `INTERNAL__ENVIRONMENT__MICROVM__NODE_URL` → Tailscale IP of node
4. **Images** — rootfs cache on node NVMe from NAOKIFILE builds (week 2)
5. **Multi-VM** — bridge + DNS aliases per JobID

Planning: `workspace/scoped/ovh-investigation/planning-nodes-pods-ovh.md`

Install log: `.context.scoped/local-machine-install-log.md`
