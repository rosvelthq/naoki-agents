package output

import (
	"context"

	"naokiagents/service/core/domain/projectenv"
)

// ProjectEnvRepository persists non-secret per-project environment
// values that populate the per-job overrides scope (the topmost
// interpolation scope per the NAOKIFILE spec).
//
// Project-scoped (not per-repository-link): a single set of envs is
// shared by every repo linked to the project. Isolation between repos
// is governed at the NAOKIFILE layer — a repo that should not see a
// given variable simply does not reference it from WORKFLOWS.ENVIRONMENT.VARIABLES.
type ProjectEnvRepository interface {
	// ListByProject returns every env for a project. Order is unspecified.
	ListByProject(ctx context.Context, projectID string) ([]projectenv.Env, error)

	// Upsert inserts or updates an env by (project_id, name). The Value
	// is stored cleartext.
	Upsert(ctx context.Context, e projectenv.Env) error

	// Delete removes an env by name. Idempotent: deleting a missing row
	// is not an error.
	Delete(ctx context.Context, projectID, name string) error
}
