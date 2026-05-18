package apply

import (
	"naokiagents/service/core/application/interfaces"
	processdecomposition "naokiagents/service/core/application/usecases/tickets/decomposition/process"
)

// Command forwards the worker's Result — re-running the LLM call
// here would be wasteful.
type Command struct {
	interfaces.UseCaseBaseCommand

	// JobID is stored as SourceRef on the ticket_decompositions row.
	JobID string

	Result processdecomposition.Result
}

type Response struct {
	interfaces.UseCaseBaseResult

	// DecompositionID is the inserted ticket_decompositions row id.
	DecompositionID string

	// ChildTicketIDs is the ordered list of created child ticket UUIDs.
	ChildTicketIDs []string

	// EnqueuedJobIDs is the ordered list of EVALUATION jobs enqueued
	// per child. Empty when DepthExceeded is true (no enqueues happen
	// past the depth cap).
	EnqueuedJobIDs []string

	// DepthExceeded is true when this decomposition would have created
	// children past MaxDecompositionDepth and was refused. The audit row
	// is still written so the failure is visible; no children are
	// created and no jobs enqueued.
	DepthExceeded bool
}
