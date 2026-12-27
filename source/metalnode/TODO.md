# metalnode — TODO

**Binario:** `nknode`  
**Hoy:** daemon Linux en bare metal (OVH / Lima) que orquesta Firecracker Pods.

## No es un “service” multi-OS todavía

No tirarse de lleno a packaging de servicio (launchd / Windows Service / systemd unit matrix) hasta que el binario sea **el mismo contrato** en los tres hosts.

**Razón:** `nknode` / `nkpod` deben poder **servir como servicio** en:

| OS | Forma de servicio (objetivo) |
|----|------------------------------|
| Linux | systemd (`nknode.service`) — parcial hoy en Rise |
| Darwin | launchd / `nknode serve` como daemon de lab |
| Windows | Windows Service / `nknode serve` |

Hoy el runtime de Pods es **Linux+KVM+Firecracker**. Darwin/Windows en `nknode` = control plane / lab client hacia un Node Linux, no hiper-visor local (salvo spikes).

## Siguiente (cuando toque)

- [x] `nknode serve` como entrypoint único (flags/env), units solo wrappers — durable `state.json` + reconcile-on-boot
- [ ] build tags / GOOS matrix CI para el binario
- [ ] Documentar qué hace `nknode` en Darwin/Windows vs Linux metal
- [x] En la ruta de guest disks, arrancar `nkpod` desde el initramfs sin modificar la imagen OCI y usar vsock (ver [TODO de naokipod](../naokipod/TODO.md))
