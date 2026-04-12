// Package httpapi is the parent for REST integration tests. Concrete tests live in
// subpackages (health, projects, trackers, …) so each area stays in its own folder.
//
// Run `supabase start` / `supabase db reset` from the repo root yourself when you need local infra or a clean DB.
//
//	go test -tags=integration -v ./e2e/...
package httpapi
