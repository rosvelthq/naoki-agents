// Package e2e is the root for integration tests against real infrastructure (Supabase, etc.).
//
// Layout:
//   - httpapi/<area> — REST tests per route group (health, projects, …)
//   - internal/integration — mux, DB helpers, SignupNewUser; Run() waits for Auth unless skipped
//   - internal/httpclient — JSON/signup helpers (DRY)
//
// integration.Run only waits for Auth readiness (optional); run supabase CLI yourself when you need a DB reset.
package e2e
