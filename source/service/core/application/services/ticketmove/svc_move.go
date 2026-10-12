package ticketmove

import (
	"context"
	"errors"
	"fmt"
	"log"

	"naokiagents/service/core/application/library/jobenqueue"
	environmentteardenqueue "naokiagents/service/core/application/library/jobenqueue/environmentteardown"
	outboundenqueue "naokiagents/service/core/application/library/jobenqueue/outboundcheck"
	"naokiagents/service/core/application/services/ticketmove/library"
	"naokiagents/service/core/domain/outbound"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
)

func (s *ticketMoveService) Move(ctx context.Context, ticketID string, m ticket.MoveCommand) (*MoveResult, error) {
	t, err := s.tickets.GetByID(ctx, ticketID)
	if err != nil {
		return nil, fmt.Errorf("%w: get ticket: %w", output.ErrInfrastructure, err)
	}
	if t == nil {
		return nil, fmt.Errorf("%w: %s", ErrTicketNotFound, ticketID)
	}
	if t.IsInteractive() {
		return nil, fmt.Errorf("%w: interactive sessions must use the session transition API", ticket.ErrPipelineNotAllowed)
	}

	tracker, err := s.trackers.GetByID(ctx, t.TicketTrackerID)
	if err != nil {
		return nil, fmt.Errorf("%w: get tracker: %w", output.ErrInfrastructure, err)
	}
	if tracker == nil {
		return nil, fmt.Errorf("%w: %s", ErrTicketNotFound, ticketID)
	}

	if m.Substatus == "" {
		m.Substatus = string(m.Status)
	}
	if err := s.validateSubstatus(ctx, tracker.OrganizationID, m.Status, m.Substatus); err != nil {
		return nil, err
	}

	if m.Status == ticket.StatusInProgress && s.inProgressGuard != nil && m.Actor.Kind != ticket.ActorBot {
		if err := s.inProgressGuard.BeforeMoveToInProgress(ctx, ticketID); err != nil {
			return nil, fmt.Errorf("%w: %w", ErrInvalidMove, err)
		}
	}

	priorAgentic := t.Agentic
	if m.Agentic == nil && m.Status == ticket.StatusToDo && hasAgentAssigned(t) {
		queued := ticket.AgenticQueued
		m.Agentic = &queued
	}

	var txCtx context.Context = ctx
	var tx output.Tx
	if s.tx != nil {
		var err error
		txCtx, tx, err = s.tx.Begin(ctx)
		if err != nil {
			return nil, fmt.Errorf("%w: begin tx: %w", output.ErrInfrastructure, err)
		}
		defer tx.Rollback()
	}

	result, err := s.moveWithCascade(txCtx, ticketID, m)
	if err != nil {
		if isValidationMoveError(err) {
			return nil, fmt.Errorf("%w: %w", ErrInvalidMove, err)
		}
		return nil, fmt.Errorf("%w: move: %w", output.ErrInfrastructure, err)
	}

	if s.evalEnqueuer != nil && len(result.UnblockedEvents) > 0 {
		seen := make(map[string]struct{}, len(result.UnblockedEvents))
		for _, ev := range result.UnblockedEvents {
			if _, ok := seen[ev.TicketID]; ok {
				continue
			}
			seen[ev.TicketID] = struct{}{}
			if _, err := s.evalEnqueuer.EnqueueIfWorkable(txCtx, ev.TicketID); err != nil {
				return nil, fmt.Errorf("%w: enqueue evaluation for unblocked ticket: %w", output.ErrInfrastructure, err)
			}
		}
	}

	t, err = s.tickets.GetByID(txCtx, ticketID)
	if err != nil {
		return nil, fmt.Errorf("%w: get ticket after move: %w", output.ErrInfrastructure, err)
	}

	if s.evalEnqueuer != nil && t.Status == ticket.StatusToDo {
		enqResp, err := s.evalEnqueuer.EnqueueIfWorkable(txCtx, t.ID)
		if err != nil {
			return nil, fmt.Errorf("%w: enqueue evaluation: %w", output.ErrInfrastructure, err)
		}
		if enqResp.Enqueued && priorAgenticNeedsReevaluating(priorAgentic) {
			reeval := ticket.AgenticReevaluating
			reevalMove := ticket.MoveCommand{
				Status:    ticket.StatusToDo,
				Substatus: string(ticket.StatusToDo),
				Agentic:   &reeval,
				Actor:     m.Actor,
				Reason:    "evaluation re-enqueued",
			}
			reevalResult, err := s.moveWithCascade(txCtx, ticketID, reevalMove)
			if err != nil {
				if isValidationMoveError(err) {
					return nil, fmt.Errorf("%w: %w", ErrInvalidMove, err)
				}
				return nil, fmt.Errorf("%w: move reevaluating: %w", output.ErrInfrastructure, err)
			}
			result.Moves = append(result.Moves, reevalResult.Moves...)
			result.BlockedEvents = append(result.BlockedEvents, reevalResult.BlockedEvents...)
			result.UnblockedEvents = append(result.UnblockedEvents, reevalResult.UnblockedEvents...)
			t, err = s.tickets.GetByID(txCtx, ticketID)
			if err != nil {
				return nil, fmt.Errorf("%w: get ticket after reevaluating move: %w", output.ErrInfrastructure, err)
			}
		}
	}

	if s.outboundEnable && len(result.Moves) > 0 {
		if err := s.enqueueOutboundCheck(txCtx, tracker.OrganizationID, t.ID); err != nil {
			return nil, fmt.Errorf("%w: enqueue outbound check: %w", output.ErrInfrastructure, err)
		}
	}

	if s.dispatch != nil && t.Status == ticket.StatusDone {
		if err := s.enqueueEnvironmentTeardown(txCtx, tracker.OrganizationID, t.ID); err != nil {
			return nil, fmt.Errorf("%w: enqueue environment teardown: %w", output.ErrInfrastructure, err)
		}
	}

	if tx != nil {
		if err := tx.Commit(); err != nil {
			return nil, fmt.Errorf("%w: commit: %w", output.ErrInfrastructure, err)
		}
	}

	s.publishStatusChanges(ctx, result)
	s.recordStatusChanges(ctx, result)

	return &MoveResult{
		ID:              t.ID,
		Name:            t.Name,
		Description:     t.Description,
		Status:          string(t.Status),
		Substatus:       t.Substatus,
		Agentic:         t.Agentic,
		Priority:        t.Priority,
		Confidence:      t.Confidence,
		Effort:          t.Effort,
		BlockedEvents:   result.BlockedEvents,
		UnblockedEvents: result.UnblockedEvents,
	}, nil
}

func (s *ticketMoveService) validateSubstatus(ctx context.Context, orgID string, status ticket.Status, substatus string) error {
	if substatus == "" || substatus == string(status) {
		return nil
	}
	if s.subStatuses == nil {
		return fmt.Errorf("%w: substatus %q not allowed for status %q", ErrInvalidMove, substatus, status)
	}
	ok, err := s.subStatuses.Exists(ctx, orgID, status, substatus)
	if err != nil {
		return fmt.Errorf("%w: check substatus: %w", output.ErrInfrastructure, err)
	}
	if !ok {
		return fmt.Errorf("%w: substatus %q not registered for status %q", ErrInvalidMove, substatus, status)
	}
	return nil
}

func (s *ticketMoveService) enqueueOutboundCheck(ctx context.Context, orgID, ticketID string) error {
	scope := outbound.Scope{Kind: outbound.ScopeTicket, Value: ticketID}
	if _, err := s.dispatch.Enqueue(ctx, outboundenqueue.JobRequest{
		JobConfiguration: jobenqueue.JobConfiguration{OrgID: orgID},
		Scope:            scope,
	}); err != nil {
		return fmt.Errorf("enqueue: %w", err)
	}
	return nil
}

func (s *ticketMoveService) enqueueEnvironmentTeardown(ctx context.Context, orgID, ticketID string) error {
	if _, err := s.dispatch.Enqueue(ctx, environmentteardenqueue.JobRequest{
		JobConfiguration: jobenqueue.JobConfiguration{OrgID: orgID},
		TicketID:         ticketID,
	}); err != nil {
		return fmt.Errorf("enqueue: %w", err)
	}
	return nil
}

func hasAgentAssigned(t *ticket.Ticket) bool {
	return t.AssignedAgentID != nil && *t.AssignedAgentID != ""
}

func priorAgenticNeedsReevaluating(ag *ticket.Agentic) bool {
	if ag == nil {
		return false
	}
	return *ag == ticket.AgenticEvaluated || *ag == ticket.AgenticReturned
}

// recordStatusChanges appends a MOVED event per status change, after the move
// committed: an insert failing inside the transaction would abort the move
// itself, and the Activity log must never block one. Best effort.
func (s *ticketMoveService) recordStatusChanges(ctx context.Context, result *cascadeResult) {
	if s.events == nil || result == nil {
		return
	}
	for _, m := range result.Moves {
		if !statusChanged(m) {
			continue
		}
		if _, err := s.events.Append(ctx, movedAppendRequest{move: m}); err != nil {
			log.Printf("ticketmove activity: ticket %s: %v", m.TicketID, err)
		}
	}
}

func (s *ticketMoveService) publishStatusChanges(ctx context.Context, result *cascadeResult) {
	if result == nil || len(result.Moves) == 0 {
		return
	}
	if s.broadcast == nil {
		return
	}
	for _, moved := range result.Moves {
		tkt, err := s.tickets.GetByID(ctx, moved.TicketID)
		if err != nil {
			log.Printf("ticketmove broadcast: get ticket %s: %v", moved.TicketID, err)
			continue
		}
		if tkt == nil {
			continue
		}
		env := helpers.TicketStatusChanged{
			Tracker:         moved.TicketTrackerID,
			TicketID:        moved.TicketID,
			Status:          string(moved.To.Status),
			SubStatus:       moved.To.Substatus,
			Agentic:         moved.To.Agentic,
			AssignedAgentID: tkt.AssignedAgentID,
		}
		if err := s.broadcast.Publish(ctx, env); err != nil {
			log.Printf("ticketmove broadcast: TICKET_STATUS_CHANGED %s: %v", moved.TicketID, err)
		}
	}
}

func isValidationMoveError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, ErrInvalidMove) {
		return true
	}
	var inv ticket.InvalidTransitionError
	if errors.As(err, &inv) {
		return true
	}
	var ag ticket.AgenticNotAllowedError
	return errors.As(err, &ag)
}
