package ticketdecomposition

import "time"

// Attempt is one append-only row in `ticket_decompositions`. It records
// that a parent ticket was split into N child tickets by a single
// decomposition run. SourceRef is an opaque pointer back to whatever
// produced the row (e.g. a job ID); it is intentionally not a foreign
// key so the producer (the generic `jobs` table) does not constrain the
// schema.
type Attempt struct {
	ID             string
	ParentTicketID string
	JobID          string
	Summary        string
	Reasoning      string
	ChildTicketIDs []string
	Source         Source
	SourceRef      *string
	CreatedAt      time.Time
}
