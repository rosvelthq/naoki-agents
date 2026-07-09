# POST /v1/auth/otp

Sends a one-time email login code via Supabase. Primary login path in production (password signup/login routes are off by default — [otp-only-production](./otp-only-production.md)). The user receives the code and submits it to [verify-otp](./verify-otp.md).

## Wire

Public route on the root mux (no `authMw`, no `orgMw`, no `Recovery` wrapper):

```go
mux.HandleFunc("POST /v1/auth/otp", authH.SendOTP)
```

`sendotp.NewUseCase(auth)` in bootstrap; handler `h.sendOTP`.

## Request

JSON (`SendOTPRequest`): `email` required.

## Handler (`SendOTP`)

`handlers/auth/otp.go`:

1. Decode → `400`.
2. Email required → `400`.
3. `h.sendOTP.Execute(ctx, sendotp.Command{Email})`.
4. Errors via `authhttperr.WriteSendOTPError`:
   - `output.ErrOTPRateLimited` → `429`
   - else → log + `500` (`internal server error`)
5. Success → `204 No Content` (no JSON body).

## Use case — `identity/capabilities/otp/send`

`usecases/identity/capabilities/otp/send/send_otp_execute.go`:

1. `auth.SendEmailOTP(ctx, cmd.Email)`.

## Adapters

`AuthProvider.SendEmailOTP` — `adapters/authprovider/supabase/auth.go`:

- `POST /auth/v1/otp` with `{"email","create_user":true}`.
- Accepts `200` or `204` from Supabase.
- Maps Supabase rate-limit responses to `output.ErrOTPRateLimited` via `readError` / `errKindOTPSend`.

## Effects

- Supabase sends OTP email (external).
- No Naoki DB writes.
- No jobs.

## Response

| Status | Body |
|--------|------|
| `204` | empty |
| `400` | validation / decode |
| `429` | rate limited |
| `500` | other provider errors |

## Code index

| Piece | Path |
|-------|------|
| Route | `source/service/adapters/httpapi/platform/routes.go` |
| Handler | `source/service/adapters/httpapi/platform/handlers/auth/otp.go` — `SendOTP` |
| UC | `source/service/core/application/usecases/identity/capabilities/otp/send/` |
| Supabase OTP send | `source/service/adapters/authprovider/supabase/auth.go` — `SendEmailOTP` |
