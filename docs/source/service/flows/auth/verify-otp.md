# POST /v1/auth/otp/verify

Verifies the email OTP from [send-otp](./send-otp.md) and returns session tokens. Uses the same `finalize` provisioning as [register-account](./register-account.md) and [login-account](./login-account.md) when the user has no Naoki account row yet.

## Wire

Public route on the root mux (no `authMw`, no `orgMw`, no `Recovery` wrapper):

```go
mux.HandleFunc("POST /v1/auth/otp/verify", authH.VerifyOTP)
```

`verifyotp.NewUseCase(auth, txMgr, accounts, organizations)` in bootstrap.

## Request

JSON (`VerifyOTPRequest`): `email` and `code` required.

## Handler (`VerifyOTP`)

`handlers/auth/otp.go`:

1. Decode → `400`.
2. Validate email + code → `400`.
3. `h.verifyOTP.Execute(ctx, verifyotp.Command{Email, Code})`.
4. Errors:
   - `output.ErrOTPInvalid` → `401`
   - `output.ErrOTPRateLimited` → `429`
   - else → `500`
5. Success → `200` + `toVerifyOTPResponse` (tokens + `user.id`).

## Use case — `identity/capabilities/otp/verify`

`usecases/identity/capabilities/otp/verify/verify_otp_execute.go`:

1. `auth.VerifyEmailOTP(ctx, email, code)` — Supabase `POST /auth/v1/verify` with `type: email`.
2. `authprovision.FinalizeSession(ctx, session)` — same as [register-account](./register-account.md).

## Adapters

| Call | Location |
|------|----------|
| `VerifyEmailOTP` | `adapters/authprovider/supabase/auth.go` |
| `Exists` / `Create` / org member writes | account + organization PostgreSQL repos (via finalize) |

## Effects

- Supabase session.
- Optional first-time Postgres account + Personal org (finalize).
- No jobs.

## Response

| Status | Body |
|--------|------|
| `200` | Session JSON (tokens + `user.id`) |
| `400` | Bad request |
| `401` | Invalid/expired code |
| `429` | Rate limited |
| `500` | Other failures |

## Code index

| Piece | Path |
|-------|------|
| Route | `source/service/adapters/httpapi/platform/routes.go` |
| Handler | `source/service/adapters/httpapi/platform/handlers/auth/otp.go` — `VerifyOTP` |
| UC | `source/service/core/application/usecases/identity/capabilities/otp/verify/` |
| Auth provision | `source/service/core/application/services/authprovision/` |
| Supabase verify | `source/service/adapters/authprovider/supabase/auth.go` — `VerifyEmailOTP` |
