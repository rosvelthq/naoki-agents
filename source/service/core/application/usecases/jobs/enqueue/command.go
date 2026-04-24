package enqueue

import "naokiagents/service/core/application/interfaces"

// Command is the input to [UseCase.Execute]. Only the ticket UUID is
// required — everything else (project, repos, installation, default
// branches) is resolved from the ticket at execution time so the caller
// does not have to thread it through.
type Command struct {
	interfaces.UseCaseBaseCommand
	TicketID string
}

// Response signals whether a job row was produced. A "not workable"
// ticket returns Enqueued=false with no error — see the package doc.
type Response struct {
	interfaces.UseCaseBaseResult

	// Enqueued is true when a new row was inserted OR when an existing
	// non-terminal row with the same idempotency key was returned. False
	// otherwise (ticket not workable).
	Enqueued bool

	// JobID is populated only when Enqueued is true.
	JobID string
}
