# naokipod — TODO

**Binario:** `nkpod`  
**Hoy:** agent HTTP `:9090` **dentro del Pod Linux** (Firecracker). Bakeado en rootfs template (sucio; temporal).

## No es un service/CLI multi-OS todavía

No convertir esto en “producto service” completo hasta que el **mismo binario** pueda:

1. **`nkpod serve`** — daemon en el Pod (Linux hoy; contrato estable).
2. **`nkpod` CLI** — conectar/exec/logs desde Linux, Darwin, Windows hacia un Pod.

The Windows `/pty` implementation uses ConPTY and is kept cross-compiled in CI,
but it has not yet been exercised end-to-end because preview workloads currently
run on Linux.
3. Empaquetarse como servicio de host solo donde tenga sentido (raro en el laptop; sí en el Pod).

**Razón:** los binarios deben servir como servicio en **linux / windows / darwin**. El nombre `nkpod` es la superficie Pod de Naoki (daemon + CLI), no un script one-off de guest.

## Siguiente (cuando toque)

- [ ] Subcomandos: `serve` | `exec` | `health` (CLI + daemon unificado)
- [ ] Canal de control: vsock (o socket) en lugar de TCP en el bridge del job
- [ ] Entrega sin ensuciar OCI: sidecar mount / disco RO desde `metalnode`
- [ ] GOOS matrix para el CLI cliente (el `serve` in-Pod sigue siendo Linux)
