# Presentation service (`source/service/presentation/service`)

Go entrypoint and HTTP integration tests for the platform API.

## References (implementation in `source/`)

| Artifact | Path |
|----------|------|
| Route registration | [`source/service/adapters/httpapi/platform/routes.go`](../../../../../source/service/adapters/httpapi/platform/routes.go) |
| Handlers | [`source/service/adapters/httpapi/platform/handlers/`](../../../../../source/service/adapters/httpapi/platform/handlers/) |
| OpenAPI 3.1 (machine-readable, colocated with handlers) | [`source/service/adapters/httpapi/platform/docs/openapi.yaml`](../../../../../source/service/adapters/httpapi/platform/docs/openapi.yaml) |
| E2E test code | [`source/service/presentation/service/e2e/`](../../../../../source/service/presentation/service/e2e/) |
| Developer workbench (optional UI) | [`source/service/presentation/service/workbench/`](../../../../../source/service/presentation/service/workbench/) — prefer `go run -C scripts/service/workbench .` (merges `.env` + Supabase status into `VITE_SUPABASE_*` for Realtime); or `npm install` + `npm run dev` with `VITE_SUPABASE_URL` and `VITE_SUPABASE_PUBLISHABLE_KEY` set manually |

### Workbench Realtime (tracker board)

1. API `.env`: `EXTERNALS__SUPABASE__SECRET_KEY` set (service role) so workers publish broadcasts.
2. DB: apply migrations including [`20260527060929_configure_realtime_broadcast_policies.sql`](../../../../../supabase/migrations/20260527060929_configure_realtime_broadcast_policies.sql#L146).
3. Start workbench via `go run -C scripts/service/workbench .` (not bare `npm run dev` unless `VITE_SUPABASE_*` are set).
4. Sign in with OTP; open a tracker page. When broadcasting is configured, the worker decorator broadcasts job status changes, including failures.

## Documentation in this folder

| Doc | Purpose |
|-----|---------|
| [Configuration](configuration.md) | Environment variables (`.env.example` reference) |
| [E2E integration tests](e2e-integration-tests.md) | Prerequisites, env vars, how to run, CI notes |
| [HTTP route ↔ E2E coverage](http-route-e2e-coverage.md) | Partial map of HTTP routes to tests (L1–L5) |
| [Environments (dev / staging / prod)](../../operations/environments.md) | GitHub App per env, secrets, callbacks, DB hygiene |
