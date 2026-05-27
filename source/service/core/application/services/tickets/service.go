package tickets

import (
	"context"
	"fmt"
	"log"

	"naokiagents/service/core/application/interfaces"
	ticketbroadcast "naokiagents/service/core/application/services/tickets/helpers"
	"naokiagents/service/core/application/usecases/orchestrator/enqueue"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/outbound"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
)

// Service is the tickets module contract.
type Service interface {
	Transition(ctx context.Context, orgID, ticketID string, next ticket.Status) (*TransitionResult, error)
	Move(ctx context.Context, orgID, ticketID string, m ticket.Move) (*TransitionResult, error)
}

type service struct {
	trackers       output.TicketTrackerRepository
	tickets        output.TicketRepository
	subStatuses    output.OrgSubStatusRepository
	transitionSvc  *ticket.TransitionService
	tx             output.TxManager
	enqueueEval    *enqueue.UseCase
	jobs           output.JobQueue
	broadcast      interfaces.BroadcastService
	outboundEnable bool
}

var _ Service = (*service)(nil)

// NewService wires the service. tx, enqueueEval and jobs may be nil
// in tests that only exercise the transition lifecycle. When jobs is
// non-nil, every successful Move enqueues an OUTBOUND_CHECK (step=0)
// for the ticket; the worker resolves whether outbound is still needed.
// subStatuses may be nil — when nil, only builtin substatuses
// (label == status string) are accepted.
func NewService(
	trackers output.TicketTrackerRepository,
	tickets output.TicketRepository,
	tx output.TxManager,
	enqueueEval *enqueue.UseCase,
	subStatuses output.OrgSubStatusRepository,
	jobs output.JobQueue,
	broadcast interfaces.BroadcastService,
) Service {
	return &service{
		trackers:       trackers,
		tickets:        tickets,
		subStatuses:    subStatuses,
		transitionSvc:  ticket.NewTransitionService(newTransitionTicketRepo(tickets)),
		tx:             tx,
		enqueueEval:    enqueueEval,
		jobs:           jobs,
		broadcast:      broadcast,
		outboundEnable: jobs != nil,
	}
}

// Transition is the legacy single-axis entrypoint. Delegates to Move
// with default (builtin) substatus, nil agentic, BOT actor.
func (s *service) Transition(ctx context.Context, orgID, ticketID string, next ticket.Status) (*TransitionResult, error) {
	return s.Move(ctx, orgID, ticketID, ticket.Move{
		Status:    next,
		Substatus: string(next),
		Actor:     ticket.Actor{Kind: ticket.ActorBot, Name: "transition"},
		Reason:    "transition",
	})
}

func (s *service) Move(ctx context.Context, orgID, ticketID string, m ticket.Move) (*TransitionResult, error) {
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

	if m.Substatus == "" {
		m.Substatus = string(m.Status)
	}
	if err := s.validateSubstatus(ctx, orgID, m.Status, m.Substatus); err != nil {
		return nil, err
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

	result, err := s.transitionSvc.MoveWithCascade(txCtx, ticketID, m)
	if err != nil {
		return nil, fmt.Errorf("move: %w", err)
	}

	t, err = s.tickets.GetByID(txCtx, ticketID)
	if err != nil {
		return nil, fmt.Errorf("get ticket after move: %w", err)
	}

	if s.enqueueEval != nil && t.Status == ticket.StatusToDo {
		if _, err := s.enqueueEval.Execute(txCtx, enqueue.Command{TicketID: t.ID}); err != nil {
			return nil, fmt.Errorf("enqueue evaluation: %w", err)
		}
	}

	if s.outboundEnable && len(result.Moves) > 0 {
		if err := s.enqueueOutboundCheck(txCtx, t.ID); err != nil {
			return nil, fmt.Errorf("enqueue outbound check: %w", err)
		}
	}

	if tx != nil {
		if err := tx.Commit(); err != nil {
			return nil, fmt.Errorf("commit: %w", err)
		}
	}

	s.publishStatusChanges(ctx, result)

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

func (s *service) validateSubstatus(ctx context.Context, orgID string, status ticket.Status, substatus string) error {
	if substatus == "" || substatus == string(status) {
		return nil
	}
	if s.subStatuses == nil {
		return fmt.Errorf("substatus %q not allowed for status %q", substatus, status)
	}
	ok, err := s.subStatuses.Exists(ctx, orgID, status, substatus)
	if err != nil {
		return fmt.Errorf("check substatus: %w", err)
	}
	if !ok {
		return fmt.Errorf("substatus %q not registered for status %q", substatus, status)
	}
	return nil
}

func (s *service) enqueueOutboundCheck(ctx context.Context, ticketID string) error {
	scope := outbound.Scope{Kind: outbound.ScopeTicket, Value: ticketID}
	payload := job.MarshalOutboundCheckPayload(job.OutboundCheckPayload{Scope: scope})
	idem := fmt.Sprintf("outbound:%s:%s", scope.Kind, scope.Value)
	j, err := job.New(job.KindOutboundCheck, payload, idem)
	if err != nil {
		return fmt.Errorf("construct outbound check job: %w", err)
	}
	j.LockKey = idem
	if _, err := s.jobs.Enqueue(ctx, *j); err != nil {
		return fmt.Errorf("enqueue: %w", err)
	}
	return nil
}

func (s *service) publishStatusChanges(ctx context.Context, result *ticket.TransitionResult) {
	if result == nil || len(result.Moves) == 0 {
		return
	}
	for _, moved := range result.Moves {
		tkt, err := s.tickets.GetByID(ctx, moved.TicketID)
		if err != nil {
			log.Printf("tickets broadcast: get ticket %s: %v", moved.TicketID, err)
			continue
		}
		if tkt == nil {
			continue
		}
		env := ticketbroadcast.TicketStatusChanged{
			Tracker:         moved.TicketTrackerID,
			TicketID:        moved.TicketID,
			Status:          string(moved.To.Status),
			SubStatus:       moved.To.Substatus,
			Agentic:         moved.To.Agentic,
			AssignedAgentID: tkt.AssignedAgentID,
		}
		if err := s.broadcast.Publish(ctx, env); err != nil {
			log.Printf("tickets broadcast: TICKET_STATUS_CHANGED %s: %v", moved.TicketID, err)
		}
	}
}
