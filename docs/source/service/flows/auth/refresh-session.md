# POST /v1/auth/refresh

Exchanges a Supabase refresh token for a new access/refresh pair. Does **not** run the register/login finalize helper — no account or organization provisioning on this path.

## Wire

Public route on the root mux (no `authMw`, no `orgMw`, no `Recovery` wrapper):

```go
mux.HandleFunc("POST /v1/auth/refresh", authH.Refresh)
```

Handler holds `auth output.AuthProvider` directly (not a dedicated use case). Bootstrap sets `deps.AuthProvider` to the Supabase adapter.

## Request

JSON (`RefreshRequest`):

| Field | Required |
|-------|----------|
| `refreshToken` | yes — empty → `400` |

## Handler (`Refresh`)

`handlers/auth/refresh.go`:

1. Decode body → `400`.
2. Require `refreshToken` → `400`.
3. `h.auth.RefreshToken(ctx, req.RefreshToken)`.
4. Error → `401`.
5. Success → `200` + `toSessionResponse(session)` — includes `user.id` and `user.email` from Supabase session payload.

## Use case

None. Port call only.

## Adapters

`AuthProvider.RefreshToken` in `adapters/authprovider/supabase/auth.go`:

- `POST /auth/v1/token?grant_type=refresh_token` with body `{"refresh_token": "..."}`.
- Decodes session via `decodeSession`.

## Effects

- Supabase token rotation only.
- No Postgres writes.
- No jobs.

## Response

| Status | Body |
|--------|------|
| `200` | `{ accessToken, refreshToken, expiresIn, user: { id, email } }` |
| `400` | Missing/invalid body |
| `401` | Invalid or expired refresh token |

## Code index

| Piece | Path |
|-------|------|
| Route | `source/service/adapters/httpapi/platform/routes.go` |
| Handler | `source/service/adapters/httpapi/platform/handlers/auth/refresh.go` |
| Port | `source/service/core/ports/output/authprovider.go` |
| Supabase | `source/service/adapters/authprovider/supabase/auth.go` — `RefreshToken` |
