package ticketcontext

import (
	"context"
	"errors"

	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
)

// ErrInaccessible is returned when a ticket is missing or outside the tenant scope.
var ErrInaccessible = errors.New("ticket not found or not accessible")

var ErrOrganizationIDRequired = errors.New("organization_id required")

// InaccessibleMessage is the tool-facing message for ErrInaccessible (no org enumeration).
const InaccessibleMessage = "naoki: ticket not found or not accessible"

// JobScope is immutable per tool run and never built from LLM args.
type JobScope struct {
	OrganizationID  string
	ProjectID       string
	PrimaryTicketID string
}

// HostScope is the host scope contract ticketcontext needs from callers.
type HostScope interface {
	OrganizationID() string
	ProjectID() (string, bool)
	PrimaryTicketID() (string, bool)
}

func ScopeFromHost(h HostScope) (JobScope, error) {
	if h == nil || h.OrganizationID() == "" {
		return JobScope{}, ErrOrganizationIDRequired
	}
	scope := JobScope{OrganizationID: h.OrganizationID()}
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

// ResolveTicket loads a ticket and enforces the hard org scope gate.
// Returns (*ticket.Ticket, projectID, nil) on success.
func ResolveTicket(ctx context.Context, r Repos, scope JobScope, ticketID string) (*ticket.Ticket, string, error) {
	if ticketID == "" || scope.OrganizationID == "" || r.Tickets == nil || r.Trackers == nil {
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
	if tracker.OrganizationID != scope.OrganizationID {
		if r.Log != nil {
			r.Log.Log(domainlog.NewWarn("scope_violation",
				domainlog.Fields(
					"ticket_id", ticketID,
					"resolved_org_id", tracker.OrganizationID,
					"scope_org_id", scope.OrganizationID,
					"scope_primary_ticket", scope.PrimaryTicketID,
				),
			))
		}
		return nil, "", ErrInaccessible
	}
	return tk, tracker.ProjectID, nil
}
