# POST /v1/auth/signup

> **Off by default.** Registered when `INTERNAL__AUTH__SIGNUP_ENABLED=true`. See [otp-only-production](./otp-only-production.md).

Creates a Supabase user with email/password and returns session tokens. On first successful auth for that Supabase user id, provisions a Naoki account row and a default **Personal** organization inside a DB transaction.

## Wire

Public route on the root mux (no `authMw`, no `orgMw`, no `Recovery` wrapper):

```go
if authRoutes.SignupEnabled {
    mux.HandleFunc("POST /v1/auth/signup", authH.Signup)
}
```

`source/service/presentation/service/internal/bootstrap/mux.go` constructs the auth handler with `platform.NewAuthHandler`. Bootstrap wires the auth provider and signup use case in `wire/infra.go`:

- `auth` → `supabase.New` (`EXTERNALS__SUPABASE__URL` and `EXTERNALS__SUPABASE__PUBLISHABLE_KEY`)
- `signup` → `signup.NewUseCase(auth, authprovision)` in bootstrap wire
- Repos: `accountrepository/postgresql`, `organizationrepository/postgresql`

## Request

JSON body (`SignupRequest` in `handlers/auth/dto.go`):

| Field | Required |
|-------|----------|
| `email` | yes |
| `password` | yes |

`httputil.DecodeBody` enforces max 1 MiB and `DisallowUnknownFields`. Handler rejects empty email or password with `400`.

## Handler (`Signup`)

`handlers/auth/signup.go`, dependency: `signup *signup.UseCase`.

1. Decode body → `400` on failure.
2. Validate email/password present → `400`.
3. `h.signup.Execute(ctx, signup.Command{Email, Password})`.
4. On error → `400` with message text.
5. On success → `201` + `toRegisterResponse` (`SessionResponse`: tokens + `user.id` only; email omitted in signup mapping).

## Use case — `identity/capabilities/authentication/signup`

`usecases/identity/capabilities/authentication/signup/signup_execute.go`:

1. `auth.Signup(ctx, Credentials{Email, Password})` — Supabase `POST /auth/v1/signup`.
2. `authprovision.FinalizeSession(ctx, session)` via injected `authprovision.Service`.

### First-login provisioning (`services/authprovision`)

1. `accounts.Exists(ctx, session.User.ID)`.
2. If missing: `provisionAccount` in one transaction:
   - `accounts.Create` — row in accounts table
   - `organizations.Create` — org name `Personal`, namespace `personal-{accountId}`
   - `organizations.AddMember`
   - `organizations.UpdateMember` — owner flag, `ACTIVE`
   - `tx.Commit`
3. Return access/refresh tokens, `expiresIn`, `accountID` (Supabase `sub`).

[Login](./login-account.md) and [verify-otp](./verify-otp.md) share this same finalize path; register-account always calls Supabase signup first.

## Adapters

| Port | Implementation | Calls |
|------|----------------|-------|
| `AuthProvider.Signup` | `adapters/authprovider/supabase/auth.go` | HTTP to Supabase Auth API |
| `AccountRepository` | `adapters/repositories/accountrepository/postgresql` | `Exists`, `Create` |
| `OrganizationRepository` | `adapters/repositories/organizationrepository/postgresql` | `Create`, `AddMember`, `UpdateMember` |
| `TxManager` | `adapters/txmanager/postgresql` | `Begin` / `Commit` / `Rollback` |

## Effects

- Supabase: new auth user (if email not already taken — errors surface as `400` from handler).
- Postgres (first login only for that id): `accounts` insert, `org_organizations` + `org_members` for Personal org.
- No job enqueue.

## Response

| Status | Body |
|--------|------|
| `201` | `{ "accessToken", "refreshToken", "expiresIn", "user": { "id" } }` |
| `400` | `{ "error": "..." }` — validation, decode, signup, or finalize failure |

## Code index

| Piece | Path |
|-------|------|
| Route | `source/service/adapters/httpapi/platform/routes.go` |
| Handler / DTO | `source/service/adapters/httpapi/platform/handlers/auth/signup.go`, `dto.go` |
| Signup UC | `source/service/core/application/usecases/identity/capabilities/authentication/signup/` |
| Auth provision | `source/service/core/application/services/authprovision/` |
| Bootstrap | `source/service/presentation/service/internal/bootstrap/mux.go` |
| Supabase adapter | `source/service/adapters/authprovider/supabase/auth.go` |
