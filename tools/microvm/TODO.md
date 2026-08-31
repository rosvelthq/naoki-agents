# microVM / OVH — TODO

**Rama:** `fix/ovh-investigation` · **Último log:** `workspace/scoped/ovh-investigation/log-202608302027.md`  
**Runbook Cloud:** `workspace/scoped/ovh-investigation/cloud-cutover-runbook.md`

---

## Hecho (2026-08-30)

- [x] OVH Rise `naoki-node-1` — Firecracker + node-agent
- [x] Mac local E2E — template Next, boot, preview iframe (SSH spike)
- [x] Bridge intra-job, DNS guest, rootfs 4 GB, `resolvePullRef` para session boot
- [x] systemd `naoki-node-agent` en Rise (modo spike `127.0.0.1`)
- [x] Scripts: `deploy-ovh-node.sh`, `install-ovh-node-agent.sh`, `install-tailscale-ovh.sh`, `ssh-tunnel-mac-spike.sh`
- [x] Tailscale **paquete** instalado en Rise (falta login)

---

## Pendiente

### 1. Tailscale en Rise (~5 min)

```bash
# Cuenta gratis: https://tailscale.com
ssh -i ~/.ssh/id_ed25519_example_stage_ca ubuntu@node.example.com \
  'sudo tailscale up --hostname=naoki-node-1 --accept-routes'
# Abrir URL → login → anotar IP:
ssh -i ~/.ssh/id_ed25519_example_stage_ca ubuntu@node.example.com 'tailscale ip -4'
```

### 2. Modo cloud en el Rise

```bash
ssh -i ~/.ssh/id_ed25519_example_stage_ca ubuntu@node.example.com \
  'sudo bash /opt/naoki/microvm/scripts/install-ovh-node-agent.sh cloud'
```

(Pasame el `100.x.x.x` y seguimos UFW + stage.)

### 3. Mac spike (si sigues probando local)

```bash
./tools/microvm/scripts/ssh-tunnel-mac-spike.sh
# API: INTERNAL__ENVIRONMENT__PROVIDER=microvm, NODE_URL=http://127.0.0.1:8091
```

---

## Cloud (stage AWS) — siguiente hito

- [ ] Tailscale en host/task AWS que corre API + workers (misma tailnet)
- [ ] Stage `.env`: `INTERNAL__ENVIRONMENT__PROVIDER=microvm`, `MICROVM__NODE_URL=http://100.x.x.x:8090`
- [ ] UFW Rise: allow `8090` + `18000-18100` solo en `tailscale0` (no internet público)
- [ ] Preview E2E **sin** `ssh-tunnel-mac-spike.sh`
- [x] Registry ECR en Rise — IAM `naoki-ovh-ecr-pull` + timer `naoki-ecr-login` (6h)
- [ ] `aws login` / deploy stage cuando toque

**Env plantilla cloud** (copiar a `.env` stage):

```bash
INTERNAL__ENVIRONMENT__PROVIDER=microvm
INTERNAL__ENVIRONMENT__MICROVM__NODE_URL=http://TAILSCALE_NODE_IP:8090
```

---

## Prod (después del spike)

- [ ] WireGuard + Terraform (reemplazar Tailscale SaaS — ver `planning-nodes-pods-ovh.md`)
- [ ] node-agent mTLS / auth
- [ ] Egress allowlist (nftables)
- [ ] Rootfs cache pipeline en NVMe del Rise
- [ ] `CopyPath` en adapter microvm
- [ ] Multi-node / segundo Rise

---

## Comandos rápidos

```bash
./tools/microvm/scripts/deploy-ovh-node.sh
curl -fsS http://127.0.0.1:8091/healthz && curl -fsS http://127.0.0.1:18000/ | head
./tools/microvm/scripts/run-provision-spike.sh   # Lima regresión
```
