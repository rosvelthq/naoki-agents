package ticketcontext

import (
	"context"
	"errors"

	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
)

// ErrInaccessible is returned when a ticket is missing or outside the organization scope.
var ErrInaccessible = errors.New("ticket not found or not accessible")

// InaccessibleMessage is the tool-facing message for ErrInaccessible (no org enumeration).
const InaccessibleMessage = "naoki: ticket not found or not accessible"

// JobScope is immutable per tool run and never built from LLM args.
// Organization isolation is enforced by org-scoped repositories (CurrentOrganization).
type JobScope struct {
	ProjectID       string
	PrimaryTicketID string
}

// HostScope is the host scope contract ticketcontext needs from callers.
type HostScope interface {
	ProjectID() (string, bool)
	PrimaryTicketID() (string, bool)
}

func ScopeFromHost(h HostScope) (JobScope, error) {
	if h == nil {
		return JobScope{}, errors.New("host scope required")
	}
	var scope JobScope
	if projectID, ok := h.ProjectID(); ok {
		scope.ProjectID = projectID
	}
	if primaryTicketID, ok := h.PrimaryTicketID(); ok {
		scope.PrimaryTicketID = primaryTicketID
	}
	return scope, nil
}

// Repos bundles repositories used by ticketcontext loaders.
type Repos struct {
	Tickets  output.TicketRepository
	Trackers output.TicketTrackerRepository
	Events   output.TicketEventRepository
	Projects output.ProjectRepository
	Log      output.Logger
}

// ResolveTicket loads a ticket by ID using org-scoped repositories (CurrentOrganization).
// scope is not used for access control: cross-project reads within the org are allowed.
// Callers use scope.ProjectID for list defaults and format notes ("job default" vs ticket project).
// Returns (*ticket.Ticket, projectID, nil) on success.
func ResolveTicket(ctx context.Context, r Repos, scope JobScope, ticketID string) (*ticket.Ticket, string, error) {
	if ticketID == "" || r.Tickets == nil || r.Trackers == nil {
		return nil, "", ErrInaccessible
	}
	tk, err := r.Tickets.GetByID(ctx, ticketID)
	if err != nil {
		return nil, "", err
	}
	if tk == nil {
		return nil, "", ErrInaccessible
	}
	tracker, err := r.Trackers.GetByID(ctx, tk.TicketTrackerID)
	if err != nil {
		return nil, "", err
	}
	if tracker == nil {
		return nil, "", ErrInaccessible
	}
	return tk, tracker.ProjectID, nil
}
