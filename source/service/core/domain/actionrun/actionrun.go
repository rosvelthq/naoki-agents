package actionrun

import "time"

// Status is the lifecycle state of an action run ledger row.
type Status string

const (
	StatusPending   Status = "pending"
	StatusRunning   Status = "running"
	StatusSucceeded Status = "succeeded"
	StatusFailed    Status = "failed"
)

// ActionKind identifies which automation a run represents.
type ActionKind string

const (
	// ActionKindSupabaseOnMerge is the Naoki Action that applies Supabase
	// migrations to the linked project after git merge (accept/publish).
	ActionKindSupabaseOnMerge ActionKind = "supabase_on_merge"

	// ActionKindSupabaseOnPublish is deprecated (preview/desfase path); kept for
	// reading old ledger rows only.
	ActionKindSupabaseOnPublish ActionKind = "supabase_on_publish"
)

// Run is one ledger row for a ticket action / automation execution.
type Run struct {
	ID             string
	OrganizationID string
	ProjectID      string
	TicketID       string
	ActionKind     ActionKind
	OccurrenceKey  string
	Status         Status
	JobID          string
	CurrentStep    string
	ErrorCode      string
	ErrorMessage   string
	CreatedAt      time.Time
	UpdatedAt      time.Time
}
