# GET /healthz

Liveness probe for load balancers and orchestrators. Answers whether the HTTP server process is up; it does not check Postgres, Supabase, or workers.

## Wire

`main.go` creates the HTTP mux. `source/service/presentation/service/internal/bootstrap/mux.go` calls `platform.RegisterRoutes`. `bootstrap.Bootstrap` runs first (DB pool, auth provider, use cases) but health does not use any of that.

In `routes.go`, `GET /healthz` is registered on the **root** mux as a public route:

```go
mux.HandleFunc("GET /healthz", handleHealth)
```

It is **not** behind `authMw`, `orgMw`, `requirePerm`, or `middleware.Recovery()`. Only routes mounted at `/v1/` get `Recovery()(authMw(protected))`; panics in `handleHealth` are not recovered by that stack.

## Handler

`handleHealth` in `routes.go`:

1. Default: `{"status":"ok"}`.
2. `?meta=signature` reads package vars in `buildmeta` (set once via `init`):
   - default (no gen file): `{"status":"ok","signature":404}`
   - generated ok: `{"status":"ok","signature":"<pre-sealed base64>"}` with `metaSignatureStatus=200`
3. HTTP status stays **200** (ALB-safe). Missing meta signature is `signature: 404` in the body.

### MetaSignature injection

Committed defaults in `buildmeta`:

```go
var metaSignature = ""
var metaSignatureStatus = 404
```

`go run -C scripts/service/build-docker . -t …` collects git meta (`Name <email>`, etc.), seals it, writes gitignored `zz_meta_signature_gen.go` whose `init` sets `metaSignature` + `metaSignatureStatus=200`, runs `docker build`, then deletes the gen file.

## Response

| Request | Body `signature` |
|---------|------------------|
| no query | (absent) |
| `?meta=signature` missing gen | `404` |
| `?meta=signature` ok | sealed string |

Sealed plaintext JSON (no `process-started-at` — sealed at image build):

```json
{
  "built-at": "…",
  "commit-head": "…",
  "branch-head": "…",
  "author": "マイノル <…@…>",
  "origin": "GHA",
  "dirty-worktree": false
}
```

Decode with:

```bash
go run -C scripts/service/healthz-meta . api.stg.rosvelt.com
# → {"status":"ok","signature":{ …MetaSignature… }}  (or signature: 404)

go run -C scripts/service/healthz-meta . --signature "$SIGNATURE"
# → { …MetaSignature… } only
```

## Code index

| Piece | Path |
|-------|------|
| Route | `routes.go` — `handleHealth` |
| Defaults + Seal/Open | `internal/buildmeta` |
| Gen init (gitignored) | `internal/buildmeta/zz_meta_signature_gen.go` |
| Writer + docker | `scripts/service/build-docker` |
| Image | The default `Dockerfile` is outside the published repository. |
