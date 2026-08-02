# nkfile

Local presentation of Naoki environments: the NAOKIFILE cycle without DB or jobs.

```bash
go run -C source/service/presentation/nkfile . <command> ...
# or
go build -C source/service/presentation/nkfile -o /tmp/nkfile .
```

```text
lint → plan → build → up (SETUP) → exec | script run → down
```

| Command | Role |
|---------|------|
| `lint` / `yamlfmt` / `plan` | Offline: validate, format, dry-run wiring |
| `script lint` / `script run` | Ad-hoc NSCRIPT outside a NAOKIFILE |
| `build` | `IMAGE.BUILD` → `VERIFY` (local daemon unless `--publish`) |
| `up` | Boot group → `SETUP` → return (never auto `RUN`/`SERVE`) |
| `exec` | One `WORKFLOWS.SCRIPTS` entry (`-t` or whole project) |
| `down` | Destroy the project |

Documents are content, not paths: `--path`, `--text`, `-` (stdin), or a bare path. A directory resolves to `<dir>/.naoki/NAOKIFILE`.

Services pair a NAOKIFILE source with a work tree (`--service … dir|repo …`). Optional `--proxy [h[:p]]` adds a local edge: apex index on the port, `{slug}.{host}` per `${nki.service.<slug>.port}`.

`ps` / `logs` / a shell are Docker’s — nkfile keeps no runtime state of its own. Run with no args for full usage.
