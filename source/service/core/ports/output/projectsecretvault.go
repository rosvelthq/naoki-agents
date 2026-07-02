package output

import (
	"context"

	"naokiagents/service/core/domain/projectenv"
)

// ProjectSecretVault is the project-scoped store for secrets injected at
// job start (v2 NAOKIFILE does not declare secrets inline). The interim
// Postgres + pgcrypto; the eventual production adapter is AWS KMS
// envelope encryption. The port is the seam — callers don't move when
// the adapter swaps.
//
// Cleartext values flow only through [Resolve], called server-side at
// job start. List/metadata endpoints never expose values.
type ProjectSecretVault interface {
	// ListMetadata returns the secret metadata for a project (name,
	// reference, key_id, timestamps). No values are returned. Used by
	// the user-facing UI and by static checks of "is this reference
	// registered?" in the propose-feedback path.
	ListMetadata(ctx context.Context, projectID string) ([]projectenv.SecretMetadata, error)

	// Resolve decrypts and returns values for the given references.
	// References that have no project_secrets row are returned in
	// [ResolveResult.Missing] rather than as an error — the caller (the
	// resolver / smoker / propose loop) treats unknown refs as a typed
	// gap, not a crash-class failure.
	//
	// The resolver is the only path that exposes cleartext; the adapter
	// must enforce that no other code path can read the ciphertext
	// column.
	Resolve(ctx context.Context, projectID string, refs []string) (ResolveResult, error)

	// Put inserts or updates a secret by (project_id, name). The value
	// is encrypted server-side before insertion. (project_id, reference)
	// is also unique — the same reference cannot be registered twice
	// under different names within one project.
	Put(ctx context.Context, projectID, name, reference, value string) error

	// Delete removes a secret by name. Idempotent.
	Delete(ctx context.Context, projectID, name string) error
}

// ResolveResult is the typed result of [ProjectSecretVault.Resolve]:
// successful lookups in Values, gaps in Missing. A reference appears in
// exactly one of the two — never both.
type ResolveResult struct {
	// Values maps reference → cleartext value. Order is unspecified.
	Values map[string]string

	// Missing lists references that had no row in project_secrets.
	// Stable ascending lexicographic order so the propose loop's
	// feedback message is deterministic.
	Missing []string
}
