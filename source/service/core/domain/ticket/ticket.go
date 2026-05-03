package ticket

import (
	"fmt"
	"time"
)

// Purpose classifies what a ticket is meant to produce.
type Purpose string

const (
	// PurposeImplementation is the default: the agent must produce a
	// reviewable diff (or PR). An execution that finishes without an
	// artifact is FAILED.
	PurposeImplementation Purpose = "IMPLEMENTATION"

	// PurposeInvestigation marks PoC / spike / research tickets where
	// producing no diff is an acceptable outcome. Execution jobs for
	// these tickets may succeed without a PR.
	PurposeInvestigation Purpose = "INVESTIGATION"
)

// Ticket is the core aggregate for internal work items.
type Ticket struct {
	ID              string
	TicketTrackerID string
	Status          Status
	Substatus       string
	Name            string
	Description     string
	Priority        int
	// Confidence and Complexity are set by AI / internal jobs (not via user-facing create/update).
	// They are returned in API responses for display.
	Confidence       *int
	Complexity       *ComplexityTier
	CreatorAccountID *string
	// AssignedAgentID points at an entry in the `agents` table. Nil means
	// the ticket is not assigned to an agent — user-owned work. The
	// enqueue use case treats a ticket as "workable for Naoki" only when
	// this field points at the Naoki agent UUID.
	AssignedAgentID *string
	DueDate         *time.Time
	// Purpose classifies whether the ticket expects a concrete artifact
	// (IMPLEMENTATION, the default) or is exploratory (INVESTIGATION).
	// Defaults to PurposeImplementation when the column is NULL.
	Purpose   Purpose
	CreatedAt time.Time
	UpdatedAt time.Time
}

// NewTicket creates a ticket with validated required fields and sensible defaults.
func NewTicket(ticketTrackerID, name, description string) (*Ticket, error) {
	if ticketTrackerID == "" {
		return nil, fmt.Errorf("ticketTrackerID is required")
	}
	if name == "" {
		return nil, fmt.Errorf("name is required")
	}
	if description == "" {
		return nil, fmt.Errorf("description is required")
	}
	now := time.Now()
	return &Ticket{
		TicketTrackerID: ticketTrackerID,
		Name:            name,
		Description:     description,
		Status:          StatusBacklog,
		Priority:        1,
		CreatedAt:       now,
		UpdatedAt:       now,
	}, nil
}

// TransitionTo validates and applies a status transition, returning the
// domain event. Returns (nil, nil) if the status is unchanged.
func (t *Ticket) TransitionTo(next Status) (*TicketStatusChanged, error) {
	if err := t.Status.ValidateTransition(next); err != nil {
		return nil, err
	}
	if t.Status == next {
		return nil, nil
	}
	old := t.Status
	t.Status = next
	t.UpdatedAt = time.Now()
	return &TicketStatusChanged{
		TicketID:        t.ID,
		TicketTrackerID: t.TicketTrackerID,
		OldStatus:       old,
		NewStatus:       next,
		OccurredAt:      t.UpdatedAt,
	}, nil
}
