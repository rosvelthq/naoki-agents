# End-to-end (integration) tests — presentation service

Tests exercise the real stack (HTTP + Postgres + Supabase Auth), not mocks. Code lives under [`source/service/presentation/service/e2e/`](../../../../../source/service/presentation/service/e2e/).

## Layout

| Path | Purpose |
|------|---------|
| [`e2e/internal/integration/`](../../../../../source/service/presentation/service/e2e/internal/integration/) | `TestMain` (`integration.Run`), `Mux` / `Dependencies`, DB helpers, `SignupNewUser` |
| [`e2e/internal/httpclient/`](../../../../../source/service/presentation/service/e2e/internal/httpclient/) | JSON HTTP helpers (`JSONRequest`, `ReadBody`, `DecodeJSON`, `SignupUser`) |
| [`e2e/httpapi/<area>/`](../../../../../source/service/presentation/service/e2e/httpapi/) | One Go package per area — separate folders, separate `TestMain` |

### `httpapi/*_test.go` packages

| Package / file | Focus |
|----------------|--------|
| `health/health_test.go` | `GET /healthz` |
| `auth/auth_test.go` | `POST /v1/auth/refresh`, `logout` L2/L4; signup/login tests skip unless `INTERNAL__AUTH__*` enabled |
| `projects/projects_repos_directives_test.go` | Projects CRUD, repositories, directives L1; projects L4/L5 |
| `projects/directives_negative_test.go` | Directives list L5 + L4 |
| `trackers/trackers_test.go` | Ticket trackers; L4/L5 |
| `tickets/tickets_test.go` | Tickets CRUD, list, transition, pagination; L4/L5 |
| `tickets/transitions_extended_test.go` | Extended transitions, noop, unknown ticket |
| `tickets/ticket_move_test.go` | Assign Naoki → `agentic=QUEUED`; outbound job idempotency on multi-transition |
| `tickets/labels_test.go`, `relations_test.go`, `threads_messages_test.go` | Subresources + L4 |
| `security/middleware_test.go` | Org (L3), auth on org routes (L2) |
| `security/pagination_test.go` | L5 on projects + ticket lists |

`POST /v1/auth/signup` and `POST /v1/auth/login` are **off by default**; set `INTERNAL__AUTH__SIGNUP_ENABLED` / `INTERNAL__AUTH__PASSWORD_LOGIN_ENABLED` to run signup-dependent tests. See [otp-only-production](../../flows/auth/otp-only-production.md).

**Database:** Run `supabase db reset` (or `supabase start`) from the repository root when you need a clean database; the Go test runner does not invoke the Supabase CLI.

## Prerequisites

- From the **repository root**: `supabase start`
- Or use **`go run -C scripts/service/e2e .`** (loads `.env` via `service-dotenv`, merges `supabase status`, runs tests)

## Environment variables

Set in `source/service/presentation/service/.env` (see [configuration](configuration.md)) or passed by `service-e2e`. Canonical keys:

| Variable | Effect |
|----------|--------|
| `EXTERNALS__SUPABASE__PUBLISHABLE_KEY` | **Required** for integration tests (JWT validation) |
| `EXTERNALS__SUPABASE__URL` | Auth API base (default `http://127.0.0.1:11021`) |
| `EXTERNALS__SUPABASE__SECRET_KEY` | Optional; used if the bootstrap path needs it |
| `INTERNAL__DATABASE_URLS__PRIMARY` | Postgres DSN (default local Supabase Postgres) |
| `WAIT_SUPABASE_AUTH=1` | Skip wait for `GET {EXTERNALS__SUPABASE__URL}/auth/v1/health` before tests |

## Run

**Preferred (repo root):** starts Supabase, loads `.env`, runs all integration tests:

```bash
go run -C scripts/service/e2e .
```

Same command as CI ([`service-e2e-tests.yml`](../../../../../.github/workflows/service-e2e-tests.yml)).

Manual run from `source/service/presentation/service` (Supabase + env vars must already be set):

```bash
go test -tags=integration -v ./e2e/...
```

Using `./e2e/...` prints `? … [no test files]` for `e2e`, `internal/integration`, and `internal/httpclient` before the `httpapi/*` packages — that is normal.

Filter by package or test name:

```bash
go test -tags=integration -v ./e2e/httpapi/health
go test -tags=integration -v ./e2e/... -run Cascade
go test -tags=integration -v ./e2e/... -run TestHTTPAPI_Healthz
```

**`-count=1`** turns off the [test cache](https://go.dev/doc/go1.10#test) for that run. Integration tests talk to real Supabase/Postgres; a cached `PASS` can skip work or hide regressions.

### Speed

If Auth is already up:

```bash
WAIT_SUPABASE_AUTH=1 go test -tags=integration -v ./e2e/...
```

## CI

- Running integration tests requires **`-tags=integration`**, a reachable **Postgres** instance, and a valid **`EXTERNALS__SUPABASE__PUBLISHABLE_KEY`** (and Supabase Auth at `EXTERNALS__SUPABASE__URL`). Most suites skip unless `INTERNAL__AUTH__SIGNUP_ENABLED=true` (or use OTP helpers when added).
- Prefer a **separate job** or gate with secrets; do not run them in the default `go test ./...` without tags and without services.
- If the full stack is unavailable in CI, skip that job or use `t.Skip` with a tracked issue — do not silently omit `-tags=integration`.

**GitHub Actions:** the workflow [`.github/workflows/service-e2e-tests.yml`](../../../../../.github/workflows/service-e2e-tests.yml) runs `go run -C scripts/service/e2e .`, which runs `supabase start` at the repo root (Docker), loads `.env` via `service-dotenv`, fills missing vars from `supabase status -o env`, and runs `go test -tags=integration -count=1 ./e2e/...` from `source/service/presentation/service`. Use the same command locally. No hosted-project secrets are required for that path.

## Behavior

`integration.Run` waits until `GET {EXTERNALS__SUPABASE__URL}/auth/v1/health` returns 200 **unless** `WAIT_SUPABASE_AUTH=1` is set (then the wait is skipped). It does not run Supabase CLI commands.
