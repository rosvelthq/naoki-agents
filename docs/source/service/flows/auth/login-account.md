# POST /v1/auth/login

> **Off by default.** Registered when `INTERNAL__AUTH__PASSWORD_LOGIN_ENABLED=true`. See [otp-only-production](./otp-only-production.md).

Authenticates email/password via Supabase and returns session tokens. Runs the same account/org provisioning finalize step as [register-account](./register-account.md) when the Supabase user exists in auth but has no Naoki account row yet.

## Wire

Public route on the root mux (no `authMw`, no `orgMw`, no `Recovery` wrapper):

```go
if authRoutes.PasswordLoginEnabled {
    mux.HandleFunc("POST /v1/auth/login", authH.Login)
}
```

Wiring matches [register-account](./register-account.md): `signin.NewUseCase(auth, authprovision)` in bootstrap wire, handler field `h.signin`.

## Request

JSON (`LoginRequest`): `email`, `password` — both required after decode. Same `DecodeBody` rules as [register-account](./register-account.md).

## Handler (`Login`)

`handlers/auth/login.go`:

1. Decode → `400`.
2. Validate email/password → `400`.
3. `h.signin.Execute(ctx, signin.Command{...})`.
4. Error → `401` (unlike register-account which returns `400` for the same class of error).
5. Success → `200` + `toLoginResponse` (`SessionResponse` with `user.id`).

## Use case — `identity/capabilities/authentication/signin`

`usecases/identity/capabilities/authentication/signin/signin_execute.go`:

1. `auth.Login` → Supabase `POST /auth/v1/token?grant_type=password`.
2. `authprovision.FinalizeSession` — see [register-account](./register-account.md) provisioning section (`Exists`, optional Personal org transaction).

Invalid Supabase credentials wrap as error → handler `401`.

## Adapters

| Port | Implementation | Calls |
|------|----------------|-------|
| `AuthProvider.Login` | `adapters/authprovider/supabase/auth.go` | HTTP to Supabase Auth API |
| `AccountRepository` | `adapters/repositories/accountrepository/postgresql` | `Exists`, `Create` |
| `OrganizationRepository` | `adapters/repositories/organizationrepository/postgresql` | `Create`, `AddMember`, `UpdateMember` |
| `TxManager` | `adapters/txmanager/postgresql` | `Begin` / `Commit` / `Rollback` |

Account/org repos and TxManager are only touched on first-time Naoki provision (via finalize).

## Effects

- Supabase session issued.
- Postgres provision only when `accounts.Exists` is false for `session.User.ID`.
- No jobs.

## Response

| Status | Body |
|--------|------|
| `200` | Session JSON (tokens + `user.id`) |
| `400` | Bad body / missing fields |
| `401` | Login or auth failure message |

## Code index

| Piece | Path |
|-------|------|
| Route | `source/service/adapters/httpapi/platform/routes.go` |
| Handler | `source/service/adapters/httpapi/platform/handlers/auth/login.go` |
| Signin UC | `source/service/core/application/usecases/identity/capabilities/authentication/signin/` |
| Auth provision | `source/service/core/application/services/authprovision/` |
| Supabase login | `source/service/adapters/authprovider/supabase/auth.go` — `Login` |
