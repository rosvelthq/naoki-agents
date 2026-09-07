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
                              └── :9090/exec ──► nkpod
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

Lab: `.context/.development/scripts/`.
