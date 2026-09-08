# GET /healthz

Liveness probe for load balancers and orchestrators. Answers whether the HTTP server process is up; it does not check Postgres, Supabase, or workers.

## Wire

`presentation/service/main.go` builds `http.NewServeMux()` and calls `platform.RegisterRoutes`. `bootstrap.Bootstrap` runs first (DB pool, auth provider, use cases) but health does not use any of that.

In `routes.go`, `GET /healthz` is registered on the **root** mux as a public route:

```go
mux.HandleFunc("GET /healthz", handleHealth)
```

It is **not** behind `authMw`, `orgMw`, `requirePerm`, or `middleware.Recovery()`. Only routes mounted at `/v1/` get `Recovery()(authMw(protected))`; panics in `handleHealth` are not recovered by that stack.

## Handler

`handleHealth` in `routes.go`:

1. Default: `{"status":"ok"}`.
2. `?meta=signature`: same status plus `signature` — base64(XOR(json(build meta))). Obfuscation only (key is in the binary); not a real secret channel.
3. No other query flags. The sealed payload is always the full meta object so the blob does not change shape per request.

Build imprint fields are linked via `-ldflags -X` on `internal/buildmeta`
(Docker `BUILD_*` args). Prefer:

```bash
go run -C scripts/service/build-docker . -t <image>:<tag>
```

That wrapper auto-collects commit/branch/author/`built-at`/`origin`/
`dirty-worktree` from git + host (`origin=GHA` when `GITHUB_ACTIONS=true`).
Author is collected as `Name <email>` and passed through Docker as base64 so
`go -X` does not split on spaces; the sealed JSON shows the decoded form.
CI (`builld-and-push.yml`) and manual builds should use the same command.
`process-started-at` is when this process booted (UTC RFC3339), not image
build or terraform apply. `origin` is link-time only (`unknown` if the image
was built without imprint). `dirty-worktree` is true when
`git status --porcelain` was non-empty at image build.

## Response

| Request | Status | Body |
|---------|--------|------|
| `GET /healthz` | `200` | `{"status":"ok"}` |
| `GET /healthz?meta=signature` | `200` | `{"status":"ok","signature":"<base64>"}` |

Sealed JSON shape:

```json
{
  "process-started-at": "…",
  "built-at": "…",
  "commit-head": "…",
  "branch-head": "…",
  "author": "…",
  "origin": "GHA",
  "dirty-worktree": false
}
```

Decode (same XOR key as `buildmeta.Open`):

```bash
python3 -c "import base64,sys; k=b'naoki-healthz-meta-v1'; d=base64.b64decode(sys.argv[1]); print(bytes(b^k[i%len(k)] for i,b in enumerate(d)).decode())" "$SIGNATURE"
```

## Code index

| Piece | Path |
|-------|------|
| Route registration | `source/service/adapters/httpapi/platform/routes.go` — `RegisterRoutes`, `handleHealth` |
| Build meta + seal | `source/service/adapters/httpapi/platform/internal/buildmeta` |
| JSON helper | `source/service/adapters/httpapi/platform/internal/httputil/responses.go` — `WriteJSON` |
| Server startup | `source/service/presentation/service/main.go` |
| Image ldflags | `Dockerfile` (`BUILD_*` args); `scripts/service/build-docker`; `.github/workflows/builld-and-push.yml` |
