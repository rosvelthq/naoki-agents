# OTP-only authentication (production)

## Decision

Naoki **defaults to passwordless login** via email OTP. Password signup and password login HTTP routes are **opt-in** via environment variables and are **off by default** (production-safe).

| Route | Default | Env flag |
|-------|---------|----------|
| `POST /v1/auth/otp` | **On** | — |
| `POST /v1/auth/otp/verify` | **On** | — |
| `POST /v1/auth/refresh` | **On** | — |
| `POST /v1/auth/logout` | **On** | — (Bearer required) |
| `POST /v1/auth/signup` | **Off** | `INTERNAL__AUTH__SIGNUP_ENABLED=true` |
| `POST /v1/auth/login` | **Off** | `INTERNAL__AUTH__PASSWORD_LOGIN_ENABLED=true` |

Rationale:

- Reduces attack surface in production (no public password signup or credential login unless explicitly enabled).
- Aligns with Supabase magic-link / OTP as the primary identity path.
- First-time users are provisioned on **OTP verify** via `authprovision.FinalizeSession` (same Personal org path as password signup/login).

Flags are independent: you can enable login without signup (existing Supabase users only) or signup without login (unusual).

## Configuration

| Variable | Default | Effect |
|----------|---------|--------|
| `INTERNAL__AUTH__SIGNUP_ENABLED` | `false` | Registers `POST /v1/auth/signup` |
| `INTERNAL__AUTH__PASSWORD_LOGIN_ENABLED` | `false` | Registers `POST /v1/auth/login` |

See [configuration](../../presentation/service/configuration.md). Local dev / E2E: set both to `true` in `.env` to restore password auth routes and re-enable integration tests that call signup.

## Code

Route registration (`source/service/adapters/httpapi/platform/routes.go`):

```go
if authRoutes.SignupEnabled {
    mux.HandleFunc("POST /v1/auth/signup", authH.Signup)
}
if authRoutes.PasswordLoginEnabled {
    mux.HandleFunc("POST /v1/auth/login", authH.Login)
}
```

Wiring reads `config.Auth` in `bootstrap/mux.go` and passes `platform.AuthRoutes`.

Handlers and use cases remain in the codebase when routes are off (unit tests, future re-enable).

## Workbench (local dev)

The **Password** tab reads `VITE_AUTH_SIGNUP_ENABLED` / `VITE_AUTH_PASSWORD_LOGIN_ENABLED` in the browser. `service-workbench` copies these from `INTERNAL__AUTH__*` in presentation `.env` — you do not need separate Vite keys when using the Go launcher. When both flags are `false`, the tab is disabled with a hint to use OTP.

## Integration tests

Tests that call `POST /v1/auth/signup` skip unless `INTERNAL__AUTH__SIGNUP_ENABLED=true`. Login-only tests require `INTERNAL__AUTH__PASSWORD_LOGIN_ENABLED=true`.

Seed scripts (`scripts/service/seed`) may still call Supabase Auth directly (not the HTTP API).

## Related flows

- [send-otp](./send-otp.md)
- [verify-otp](./verify-otp.md)
- [refresh-session](./refresh-session.md)
- Optional password routes: [register-account](./register-account.md), [login-account](./login-account.md)
