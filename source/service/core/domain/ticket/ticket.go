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
	OrganizationID  string
	TicketTrackerID string
	// Kind discriminates STANDARD pipeline tickets from INTERACTIVE sessions.
	// Defaults to KindStandard when unset.
	Kind   Kind
	Status Status
	// Substatus is either equal to Status.String() (builtin) or a label
	// registered in org_sub_statuses for the ticket's organization.
	Substatus string
	// Agentic is the orthogonal "what is the agent doing" tag.
	// nil means "no agent activity for this status".
	Agentic     *Agentic
	Name        string
	Description string
	Priority    int
	// Confidence and Effort are set by AI / internal jobs (not via user-facing create/update).
	// They are returned in API responses for display.
	Confidence       *int
	Effort           *Effort
	CreatorAccountID *string
	// AssignedAgentID points at an org catalog agent (tkt_ticket_agents). Nil means
	// unassigned. Enqueue treats a ticket as workable when status is TODO and an
	// ACTIVE org agent is assigned (any agent, not a fixed UUID).
	AssignedAgentID *string
	// AssignedMemberIDs holds the account IDs of people assigned to the ticket
	// (tkt_ticket_members). Read-only hydration: it is populated by read paths
	// that need it and is not persisted through Ticket writes.
	AssignedMemberIDs []string
	DueDate           *time.Time
	// Purpose classifies whether the ticket expects a concrete artifact
	// (IMPLEMENTATION, the default) or is exploratory (INVESTIGATION).
	// Defaults to PurposeImplementation when the column is NULL.
	Purpose Purpose
	// ActiveValueTarget is the Vercel-like value bucket for variable resolve
	// (development|preview|production). Default "development".
	ActiveValueTarget string
	// ActiveRunMode selects NAOKIFILE scripts at boot (run|build_start).
	// Default "run".
	ActiveRunMode string
	Origin        *Origin
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

type Origin struct {
	ThreadID string
	Position int64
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
		TicketTrackerID:   ticketTrackerID,
		Kind:              KindStandard,
		Name:              name,
		Description:       description,
		Status:            StatusBacklog,
		Substatus:         string(StatusBacklog),
		Priority:          1,
		ActiveValueTarget: "development",
		ActiveRunMode:     "run",
		CreatedAt:         now,
		UpdatedAt:         now,
	}, nil
}

// TransitionTo is a legacy helper that applies a status-only transition
// (substatus defaults to the new status string, agentic stays nil) under
// a synthetic BOT actor. Prefer ApplyMove with MoveCommand for new code.
func (t *Ticket) TransitionTo(next Status) (*TicketStatusChanged, error) {
	if err := t.Status.ValidateTransition(next); err != nil {
		return nil, err
	}
	if t.Status == next {
		return nil, nil
	}
	old := t.Status
	t.Status = next
	t.Substatus = string(next)
	t.Agentic = nil
	t.UpdatedAt = time.Now()
	return &TicketStatusChanged{
		TicketID:        t.ID,
		TicketTrackerID: t.TicketTrackerID,
		OldStatus:       old,
		NewStatus:       next,
		OccurredAt:      t.UpdatedAt,
	}, nil
}

// ApplyMove validates and applies a (status, substatus, agentic) transition,
// returning the domain event. Returns (nil, nil) if the move is a no-op
// (same triple). Substatus org-defined validation must be performed by
// the caller (it requires a repository); ApplyMove only validates status and
// agentic invariants.
func (t *Ticket) ApplyMove(m MoveCommand) (*TicketMoved, error) {
	if !m.AllowAnyTransition {
		if err := t.Status.ValidateTransition(m.Status); err != nil {
			return nil, err
		}
		var ag Agentic
		if m.Agentic != nil {
			ag = *m.Agentic
		}
		if !m.Status.AllowsAgentic(ag) {
			return nil, AgenticNotAllowedError{Agentic: ag, Status: m.Status}
		}
	}
	if m.Substatus == "" {
		// Default: builtin substatus equals the status string.
		m.Substatus = string(m.Status)
	}
	if t.Status == m.Status &&
		t.Substatus == m.Substatus &&
		agenticEq(t.Agentic, m.Agentic) {
		return nil, nil
	}
	from := MoveSnapshot{Status: t.Status, Substatus: t.Substatus, Agentic: t.Agentic}
	t.Status = m.Status
	t.Substatus = m.Substatus
	t.Agentic = m.Agentic
	t.UpdatedAt = time.Now()
	return &TicketMoved{
		TicketID:        t.ID,
		TicketTrackerID: t.TicketTrackerID,
		From:            from,
		To:              MoveSnapshot{Status: t.Status, Substatus: t.Substatus, Agentic: t.Agentic},
		Actor:           m.Actor,
		Reason:          m.Reason,
		OccurredAt:      t.UpdatedAt,
	}, nil
}
