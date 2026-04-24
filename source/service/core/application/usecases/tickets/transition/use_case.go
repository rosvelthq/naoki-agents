package transition

import (
	"context"
	"fmt"
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/usecases/jobs/enqueue"

	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	trackers      output.TicketTrackerRepository
	tickets       output.TicketRepository
	transitionSvc *ticket.TransitionService
	tx            output.TxManager
	enqueueEval   *enqueue.UseCase // optional — nil disables the plan-02 hook
}

// NewUseCase constructs the transition use case. tx and enqueueEval may
// be nil in tests that only exercise the transition lifecycle; bootstrap
// passes both so that a successful transition into TODO synchronously
// enqueues an evaluation job in the same transaction.
func NewUseCase(
	trackers output.TicketTrackerRepository,
	tickets output.TicketRepository,
	tx output.TxManager,
	enqueueEval *enqueue.UseCase,
) *UseCase {
	return &UseCase{
		trackers:      trackers,
		tickets:       tickets,
		transitionSvc: ticket.NewTransitionService(newTransitionTicketRepo(tickets)),
		tx:            tx,
		enqueueEval:   enqueueEval,
	}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func (h *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	t, err := h.tickets.GetByID(ctx, cmd.TicketID)
	if err != nil {
		return Response{}, fmt.Errorf("get ticket: %w", err)
	}
	if t == nil {
		return Response{}, fmt.Errorf("ticket not found: %s", cmd.TicketID)
	}

	tracker, err := h.trackers.GetByID(ctx, t.TicketTrackerID)
	if err != nil {
		return Response{}, fmt.Errorf("get tracker: %w", err)
	}
	if tracker == nil || tracker.OrganizationID != cmd.OrganizationID {
		return Response{}, fmt.Errorf("ticket not found: %s", cmd.TicketID)
	}

	next := ticket.Status(cmd.Status)

	// If a TxManager is wired, run the transition + cascade + enqueue
	// inside one tx so "ticket in TODO ⇔ evaluation job queued" holds.
	// Without a TxManager (older test wiring) we run non-transactionally.
	var txCtx context.Context = ctx
	var tx output.Tx
	if h.tx != nil {
		var err error
		txCtx, tx, err = h.tx.Begin(ctx)
		if err != nil {
			return Response{}, fmt.Errorf("begin tx: %w", err)
		}
		defer tx.Rollback()
	}

	result, err := h.transitionSvc.TransitionWithCascade(txCtx, cmd.TicketID, next)
	if err != nil {
		return Response{}, fmt.Errorf("transition: %w", err)
	}

	// Re-read the ticket to get the final state after cascades.
	t, err = h.tickets.GetByID(txCtx, cmd.TicketID)
	if err != nil {
		return Response{}, fmt.Errorf("get ticket after transition: %w", err)
	}

	// Plan 02 hook: when the ticket lands in TODO and the enqueue use
	// case is wired, enqueue an evaluation job atomically with the
	// transition. The enqueue is a no-op for non-workable tickets.
	if h.enqueueEval != nil && t.Status == ticket.StatusTodo {
		if _, err := h.enqueueEval.Execute(txCtx, enqueue.Command{TicketID: t.ID}); err != nil {
			return Response{}, fmt.Errorf("enqueue evaluation: %w", err)
		}
	}

	if tx != nil {
		if err := tx.Commit(); err != nil {
			return Response{}, fmt.Errorf("commit: %w", err)
		}
	}

	return Response{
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
