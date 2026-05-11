package tickets

import (
	"context"
	"fmt"

	"naokiagents/service/core/application/usecases/orchestrator/enqueue"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
)

// Service is the tickets module contract.
type Service interface {
	Transition(ctx context.Context, orgID, ticketID string, next ticket.Status) (*TransitionResult, error)
}

type service struct {
	trackers      output.TicketTrackerRepository
	tickets       output.TicketRepository
	transitionSvc *ticket.TransitionService
	tx            output.TxManager
	enqueueEval   *enqueue.UseCase
}

var _ Service = (*service)(nil)

// NewService constructs the tickets service. tx and enqueueEval may be nil
// in tests that only exercise the transition lifecycle; bootstrap passes
// both so that a successful transition into TODO synchronously enqueues an
// evaluation job in the same transaction.
func NewService(
	trackers output.TicketTrackerRepository,
	tickets output.TicketRepository,
	tx output.TxManager,
	enqueueEval *enqueue.UseCase,
) Service {
	return &service{
		trackers:      trackers,
		tickets:       tickets,
		transitionSvc: ticket.NewTransitionService(newTransitionTicketRepo(tickets)),
		tx:            tx,
		enqueueEval:   enqueueEval,
	}
}

func (s *service) Transition(ctx context.Context, orgID, ticketID string, next ticket.Status) (*TransitionResult, error) {
	t, err := s.tickets.GetByID(ctx, ticketID)
	if err != nil {
		return nil, fmt.Errorf("get ticket: %w", err)
	}
	if t == nil {
		return nil, fmt.Errorf("ticket not found: %s", ticketID)
	}

	tracker, err := s.trackers.GetByID(ctx, t.TicketTrackerID)
	if err != nil {
		return nil, fmt.Errorf("get tracker: %w", err)
	}
	if tracker == nil || tracker.OrganizationID != orgID {
		return nil, fmt.Errorf("ticket not found: %s", ticketID)
	}

	var txCtx context.Context = ctx
	var tx output.Tx
	if s.tx != nil {
		var err error
		txCtx, tx, err = s.tx.Begin(ctx)
		if err != nil {
			return nil, fmt.Errorf("begin tx: %w", err)
		}
		defer tx.Rollback()
	}

	result, err := s.transitionSvc.TransitionWithCascade(txCtx, ticketID, next)
	if err != nil {
		return nil, fmt.Errorf("transition: %w", err)
	}

	t, err = s.tickets.GetByID(txCtx, ticketID)
	if err != nil {
		return nil, fmt.Errorf("get ticket after transition: %w", err)
	}

	if s.enqueueEval != nil && t.Status == ticket.StatusTodo {
		if _, err := s.enqueueEval.Execute(txCtx, enqueue.Command{TicketID: t.ID}); err != nil {
			return nil, fmt.Errorf("enqueue evaluation: %w", err)
		}
	}

	if tx != nil {
		if err := tx.Commit(); err != nil {
			return nil, fmt.Errorf("commit: %w", err)
		}
	}

	return &TransitionResult{
		ID:              t.ID,
		Name:            t.Name,
		Description:     t.Description,
		Status:          string(t.Status),
		Priority:        t.Priority,
		Confidence:      t.Confidence,
		Complexity:      t.Complexity,
		BlockedEvents:   result.BlockedEvents,
		UnblockedEvents: result.UnblockedEvents,
	}, nil
}
