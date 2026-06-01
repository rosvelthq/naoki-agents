package enqueue

import "naokiagents/service/core/application/interfaces"

// Command only needs the ticket UUID — everything else (project, repos,
// installation, default branches) is resolved at execution time so the
// caller does not have to thread it through.
type Command struct {
	interfaces.UseCaseBaseCommand
	TicketID string
}

// Response signals whether a job row was produced. A "not workable"
// ticket returns Enqueued=false with no error — see the package doc.
type Response struct {
	interfaces.UseCaseBaseResponse

	// Enqueued is true when a new row was inserted OR when an existing
	// non-terminal row with the same idempotency key was returned. False
	// otherwise (ticket not workable).
	Enqueued bool

	// JobID is populated only when Enqueued is true.
	JobID string
}
