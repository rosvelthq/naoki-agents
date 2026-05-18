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

1. Ignores the request body and query.
2. Calls `httputil.WriteJSON` with status `200` and `{"status":"ok"}`.

No use case, repository, or external call.

## Response

| Status | Body |
|--------|------|
| `200` | `{"status":"ok"}` (`Content-Type: application/json`) |

## Code index

| Piece | Path |
|-------|------|
| Route registration | `source/service/adapters/httpapi/platform/routes.go` — `RegisterRoutes`, `handleHealth` |
| JSON helper | `source/service/adapters/httpapi/platform/internal/httputil/responses.go` — `WriteJSON` |
| Server startup | `source/service/presentation/service/main.go` |
