# Naoki microVM spike (ovh-investigation)

Firecracker-based sandbox path for Naoki environments. Runs locally via Lima; targets OVH bare metal later.

## Layout

| Path | Purpose |
|------|---------|
| `lima/firecracker-naoki.yaml` | Lima VM with nested virt + Firecracker |
| `node-agent/` | HTTP daemon on the Node (boot/exec/destroy) |
| `guest-agent/` | In-guest exec server |
| `scripts/` | rootfs build, kernel fetch, spike runner |

## Quick spike (one case, local registry)

```bash
chmod +x tools/microvm/scripts/*.sh
./tools/microvm/scripts/run-provision-spike.sh
```

Requires: Docker (host registry), Lima VM `firecracker-naoki`, Go 1.25+.

Boot-path spike (1 workspace, Linux guest):

```bash
./tools/microvm/scripts/run-boot-spike.sh
```

## Adapter

Set in `.env`:

```bash
INTERNAL__ENVIRONMENT__PROVIDER=microvm
INTERNAL__ENVIRONMENT__MICROVM__NODE_URL=http://127.0.0.1:8090
```

Smoke only:

```bash
cd source/service/adapters/environments/microvm
NAOKI_MICROVM_SMOKE=1 go test -v -run TestSmokeLocalNodeAgent
```

Install log: `.context.scoped/local-machine-install-log.md`
