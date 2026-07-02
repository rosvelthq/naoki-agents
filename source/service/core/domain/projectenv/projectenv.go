// Package projectenv carries the per-project environment and secret
// records that back NAOKIFILE runtime resolution at job start.
//
// Two records live here, both project-scoped (not per-repository-link):
//
//   - [Env] populates the **per-job overrides** scope — the topmost
//     interpolation scope per the NAOKIFILE spec. Plain rows; no
//     encryption.
//
//   - [Secret] is injected by name at job start from the project vault.
//     The reference (e.g. "secret://naoki/github-token") is the lookup
//     key; cleartext never leaves [output.ProjectSecretVault.Resolve].
//
// Spec: .context/.specs/.naoki/NAOKIFILE.ts (v2)
package projectenv

import "time"

// Env is a non-secret per-project environment value. Stored cleartext,
// readable by the project members (RLS / API enforcement).
type Env struct {
	ID             string
	OrganizationID string
	ProjectID      string
	Name      string
	Value     string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// SecretMetadata describes a secret record without exposing the
// cleartext value. The metadata projection is what list/read endpoints
// return — values are only available through the
// [output.ProjectSecretVault.Resolve] server-side path at job start.
type SecretMetadata struct {
	ID             string
	OrganizationID string
	ProjectID      string
	// Name is the bare environment name injected into the running job
	// (e.g. "GITHUB_TOKEN").
	Name string
	// Reference is the vault lookup key (e.g. "secret://naoki/github-token").
	Reference string
	// KeyID identifies the encryption key version used for the stored
	// ciphertext. Rotation increments this without rewriting all rows.
	KeyID     string
	CreatedAt time.Time
	RotatedAt *time.Time
}
