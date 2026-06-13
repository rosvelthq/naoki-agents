package evaluate

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

// Command names a single repository to evaluate. Per-repo (not
// per-project) granularity is the natural unit: one repo → one
// NAOKIFILE → one image → one fingerprint.
type Command struct {
	interfaces.UseCaseBaseCommand

	RepoID string

	// Log is optional correlation logger (e.g. job_id + repository_id). Nil
	// falls back to the use case default from [NewUseCase].
	Log output.Logger
}
