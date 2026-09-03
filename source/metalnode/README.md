# metalnode / naokipod

| Dir | Binario | Rol |
|-----|---------|-----|
| `source/metalnode/` | `nknode` | Node en metal (Firecracker) |
| `source/naokipod/` | `nkpod` | Agent / futura CLI del Pod |
| `source/metalnode/rootfs/` | — | OCI → ext4 (pod-runtime v3: thin init, no systemd gate) |
| `source/metalnode/systemd/` | — | Units Linux (Rise) |
| `scripts/metalnode/` | — | Deploy / Tailscale / ECR |

Ver `TODO.md` en cada dir: **aún no** service multi-OS; binarios deben poder servir en linux/windows/darwin.

```text
naoki-agents ──HTTP──► nknode ──► Firecracker Pod
                          └── :9090/exec ──► nkpod
```

Lab: `.context/.development/scripts/`.
