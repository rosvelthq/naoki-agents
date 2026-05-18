# POST /v1/auth/logout

Invalidates the current Supabase session using the bearer access token. Requires authentication.

## Wire

Registered on the **protected** sub-mux, then mounted with middleware:

```go
protected.HandleFunc("POST /v1/auth/logout", authH.Logout)
// ...
mux.Handle("/v1/", middleware.Recovery()(authMw(protected)))
```

Order for this route: **Recovery** → **authMw** → handler.

`authMw` (`internal/middleware/auth.go`):

1. Requires `Authorization: Bearer <token>`.
2. `provider.ValidateToken` — local JWT verify against Supabase JWKS (`adapters/authprovider/supabase/jwt.go`).
3. Injects account into context via `authctx.WithAccount`.

Does **not** run `orgMw` or `requirePerm` (no `X-Organization-Id`).

## Request

- Header: `Authorization: Bearer <accessToken>` (required by middleware).
- No body.

## Handler (`Logout`)

`handlers/auth/logout.go`:

1. `authctx.AccountFromContext` — defensive check → `401` if missing (middleware normally prevents this).
2. Strip `Bearer ` prefix from `Authorization` header for the token passed to logout.
3. `h.auth.Logout(ctx, token)` → Supabase `POST /auth/v1/logout` with that bearer.
4. Error → `500`.
5. Success → `204 No Content`.

## Use case

None — direct `AuthProvider.Logout`.

## Adapters

`supabase/auth.go` `Logout`: expects Supabase `204` on success.

## Effects

- Supabase session revoked for that access token.
- No Postgres changes.
- No jobs.

## Response

| Status | Body |
|--------|------|
| `204` | empty |
| `401` | Missing/invalid token (middleware or handler) |
| `500` | Supabase logout failure |

## Code index

| Piece | Path |
|-------|------|
| Route + middleware mount | `source/service/adapters/httpapi/platform/routes.go` |
| Auth middleware | `source/service/adapters/httpapi/platform/internal/middleware/auth.go` |
| Recovery | `source/service/adapters/httpapi/platform/internal/middleware/recovery.go` |
| Handler | `source/service/adapters/httpapi/platform/handlers/auth/logout.go` |
| Context helper | `source/service/adapters/httpapi/platform/internal/authctx/authctx.go` |
| Supabase logout | `source/service/adapters/authprovider/supabase/auth.go` |
