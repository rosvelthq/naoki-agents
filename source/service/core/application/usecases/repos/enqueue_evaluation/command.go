package enqueue_evaluation

import "naokiagents/service/core/application/interfaces"

// Payload is the persisted NAOKIFILE_EVALUATION job payload. The worker
// resolves owner / default branch / installation from vcs_repositories
// at execute time, so the queue row stays minimal.
type Payload struct {
	RepositoryID string `json:"repository_id"`
}

// Command is the input to [UseCase.Execute].
type Command struct {
	interfaces.UseCaseBaseCommand

	// RepositoryID is the [vcs.Repository.ID] of the repo to evaluate.
	RepositoryID string

	// IdempotencySuffix optionally narrows the idempotency key. Empty —
	// the link-time enqueue uses the bare per-repo key. Webhook-time
	// enqueue (step 10) passes the head commit SHA so distinct pushes
	// each produce a job, but duplicate webhook deliveries coalesce.
	IdempotencySuffix string
}

// Response carries the resulting job row's identifier.
type Response struct {
	interfaces.UseCaseBaseResult

	// JobID is the queue row's UUID — newly inserted or, on idempotency
	// collision, the existing non-terminal row.
	JobID string
}
