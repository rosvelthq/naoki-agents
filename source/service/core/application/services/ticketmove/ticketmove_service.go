package ticketmove

import (
	"context"
	"errors"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/usecases/orchestrator/enqueue"
	"naokiagents/service/core/domain/agent"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
)

// TicketMoveService applies org-scoped ticket moves (status, substatus, agentic):
// validation, cascades, enqueue, broadcast.
//
// Use cases depend on this application service directly (not ports/input).
// That avoids an import cycle (ticketmove → enqueue → evalpayload) while
// keeping org-scoped side effects in one place. Status transition rules live
// on ticket.Ticket.ApplyMove; cascade propagation is implemented in this package.
type TicketMoveService interface {
	Move(ctx context.Context, orgID, ticketID string, m ticket.MoveCommand) (*MoveResult, error)
}

type ticketMoveService struct {
	trackers       output.TicketTrackerRepository
	tickets        output.TicketRepository
	subStatuses    output.OrgSubStatusRepository
	tx             output.TxManager
	enqueueEval    *enqueue.UseCase
	dispatch       interfaces.JobDispatchService
	broadcast      interfaces.BroadcastService
	outboundEnable bool
	naokiAgentID   string
	inProgressGuard InProgressGuard
}

var _ TicketMoveService = (*ticketMoveService)(nil)

var (
	// ErrTicketNotFound indicates the ticket does not exist or is not visible in the org scope.
	ErrTicketNotFound = errors.New("ticket not found")
	// ErrInvalidMove indicates the move is not allowed (invalid transition, invalid agentic, invalid substatus, etc).
	ErrInvalidMove = errors.New("invalid ticket move")
)

// NewTicketMoveService wires the service. tx and enqueueEval may be nil in tests.
// When dispatch is non-nil, every successful move enqueues OUTBOUND_CHECK for the ticket.
func NewTicketMoveService(
	trackers output.TicketTrackerRepository,
	tickets output.TicketRepository,
	tx output.TxManager,
	enqueueEval *enqueue.UseCase,
	subStatuses output.OrgSubStatusRepository,
	dispatch interfaces.JobDispatchService,
	broadcast interfaces.BroadcastService,
) TicketMoveService {
	return &ticketMoveService{
		trackers:       trackers,
		tickets:        tickets,
		subStatuses:    subStatuses,
		tx:             tx,
		enqueueEval:    enqueueEval,
		dispatch:       dispatch,
		broadcast:      broadcast,
		outboundEnable: dispatch != nil,
		naokiAgentID:   agent.FullstackAgentID,
	}
}

// WithInProgressGuard attaches optional dependency analysis before IN_PROGRESS moves.
func WithInProgressGuard(svc TicketMoveService, guard InProgressGuard) TicketMoveService {
	if s, ok := svc.(*ticketMoveService); ok && guard != nil {
		s.inProgressGuard = guard
	}
	return svc
}
