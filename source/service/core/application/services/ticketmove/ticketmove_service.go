package ticketmove

import (
	"context"
	"errors"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
)

// TicketMoveService applies org-scoped ticket moves (status, substatus, agentic):
// validation, cascades, enqueue, broadcast.
//
// Use cases depend on this application service directly (not ports/input).
// That avoids an import cycle while keeping org-scoped side effects in one place. Status transition rules live
// on ticket.Ticket.ApplyMove; cascade propagation is implemented in this package.
type TicketMoveService interface {
	Move(ctx context.Context, ticketID string, m ticket.MoveCommand) (*MoveResult, error)
}

type ticketMoveService struct {
	trackers        output.TicketTrackerRepository
	tickets         output.TicketRepository
	subStatuses     output.OrgSubStatusRepository
	tx              output.TxManager
	evalEnqueuer    *EvalEnqueuer
	dispatch        interfaces.JobDispatchService
	broadcast       interfaces.BroadcastService
	outboundEnable  bool
	inProgressGuard InProgressGuard
	// Optional (WithEventLog): records each status change as a MOVED event.
	events interfaces.TicketEventAppendService
}

var _ TicketMoveService = (*ticketMoveService)(nil)

var (
	// ErrTicketNotFound indicates the ticket does not exist or is not visible in the org scope.
	ErrTicketNotFound = errors.New("ticket not found")
	// ErrInvalidMove indicates the move is not allowed (invalid transition, invalid agentic, invalid substatus, etc).
	ErrInvalidMove = errors.New("invalid ticket move")
)

// NewTicketMoveService wires the service. tx and evalEnqueuer may be nil in tests.
// When dispatch is non-nil, every successful move enqueues OUTBOUND_CHECK for the ticket.
func NewTicketMoveService(
	trackers output.TicketTrackerRepository,
	tickets output.TicketRepository,
	tx output.TxManager,
	evalEnqueuer *EvalEnqueuer,
	subStatuses output.OrgSubStatusRepository,
	dispatch interfaces.JobDispatchService,
	broadcast interfaces.BroadcastService,
) TicketMoveService {
	return &ticketMoveService{
		trackers:       trackers,
		tickets:        tickets,
		subStatuses:    subStatuses,
		tx:             tx,
		evalEnqueuer:   evalEnqueuer,
		dispatch:       dispatch,
		broadcast:      broadcast,
		outboundEnable: dispatch != nil,
	}
}

// WithEventLog records every status change in the ticket's Activity.
func WithEventLog(svc TicketMoveService, events interfaces.TicketEventAppendService) TicketMoveService {
	if s, ok := svc.(*ticketMoveService); ok && events != nil {
		s.events = events
	}
	return svc
}

// WithInProgressGuard attaches optional dependency analysis before IN_PROGRESS moves.
func WithInProgressGuard(svc TicketMoveService, guard InProgressGuard) TicketMoveService {
	if s, ok := svc.(*ticketMoveService); ok && guard != nil {
		s.inProgressGuard = guard
	}
	return svc
}
