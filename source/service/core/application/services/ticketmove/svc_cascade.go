package ticketmove

import (
	"context"
	"fmt"
	"time"

	"naokiagents/service/core/application/services/ticketmove/library"
	"naokiagents/service/core/domain/ticket"
)

const maxCascadeDepth = 10

const relationPageSize = 100

// cascadeResult holds moves and side-effect events from a move and its cascades.
type cascadeResult struct {
	Moves           []ticket.TicketMoved
	BlockedEvents   []ticket.TicketBlocked
	UnblockedEvents []ticket.TicketUnblocked
}

func (s *ticketMoveService) moveWithCascade(ctx context.Context, ticketID string, m ticket.MoveCommand) (*cascadeResult, error) {
	t, err := s.tickets.GetByID(ctx, ticketID)
	if err != nil {
		return nil, fmt.Errorf("get ticket: %w", err)
	}
	if t == nil {
		return nil, fmt.Errorf("ticket not found: %s", ticketID)
	}

	oldStatus := t.Status
	moved, err := t.ApplyMove(m)
	if err != nil {
		return nil, fmt.Errorf("move: %w", err)
	}

	result := &cascadeResult{}

	if moved == nil {
		return result, nil
	}

	if err := s.tickets.Update(ctx, *t); err != nil {
		return nil, fmt.Errorf("update ticket: %w", err)
	}
	result.Moves = append(result.Moves, *moved)

	now := time.Now()
	switch {
	case m.Status == ticket.StatusBlocked:
		if err := s.emitTicketBlockedEvents(ctx, ticketID, result, now); err != nil {
			return nil, err
		}

	case oldStatus == ticket.StatusBlocked:
		blockers, err := s.tickets.ListBlockers(ctx, ticketID)
		if err != nil {
			return nil, fmt.Errorf("list blockers: %w", err)
		}
		for _, b := range blockers {
			result.UnblockedEvents = append(result.UnblockedEvents, ticket.TicketUnblocked{
				TicketID:          ticketID,
				ResolvedBlockerID: b.ToTicketID,
				OccurredAt:        now,
			})
		}
	}

	if m.Status == ticket.StatusBlocked {
		if err := s.cascadeDownstreamBlock(ctx, ticketID, result, now, 0); err != nil {
			return nil, fmt.Errorf("cascade downstream block: %w", err)
		}
	}

	if m.Status == ticket.StatusDone {
		if err := s.cascadeUnblock(ctx, ticketID, result); err != nil {
			return nil, fmt.Errorf("cascade unblock: %w", err)
		}
		if err := s.cascadeParentDone(ctx, ticketID, result, 0); err != nil {
			return nil, fmt.Errorf("cascade parent done: %w", err)
		}
	}

	return result, nil
}

func (s *ticketMoveService) emitTicketBlockedEvents(ctx context.Context, blockedTicketID string, result *cascadeResult, now time.Time) error {
	blockers, err := s.tickets.ListBlockers(ctx, blockedTicketID)
	if err != nil {
		return fmt.Errorf("list blockers: %w", err)
	}
	for _, b := range blockers {
		result.BlockedEvents = append(result.BlockedEvents, ticket.TicketBlocked{
			TicketID:   blockedTicketID,
			BlockerID:  b.ToTicketID,
			OccurredAt: now,
		})
	}
	return nil
}

func (s *ticketMoveService) cascadeDownstreamBlock(ctx context.Context, blockerID string, result *cascadeResult, now time.Time, depth int) error {
	if depth >= maxCascadeDepth {
		return nil
	}
	blocker, err := s.tickets.GetByID(ctx, blockerID)
	if err != nil {
		return fmt.Errorf("get blocker %s: %w", blockerID, err)
	}
	deps, err := s.tickets.ListBlockedBy(ctx, blockerID)
	if err != nil {
		return fmt.Errorf("list blocked by: %w", err)
	}
	cascadeMove := ticket.MoveCommand{
		Status:    ticket.StatusBlocked,
		Substatus: string(ticket.StatusBlocked),
		Actor:     ticket.Actor{Kind: ticket.ActorBot, Name: "cascade"},
		Reason:    "downstream block cascade",
		Agentic:   helpers.CascadeBlockAgentic(blocker),
	}
	for _, rel := range deps {
		depID := rel.FromTicketID
		dep, err := s.tickets.GetByID(ctx, depID)
		if err != nil {
			return fmt.Errorf("get dependent %s: %w", depID, err)
		}
		if dep == nil {
			continue
		}
		if dep.Status == ticket.StatusBlocked || dep.Status == ticket.StatusDone || dep.Status == ticket.StatusCancelled {
			continue
		}
		ok, err := s.otherBlockersAllDoneExcept(ctx, depID, blockerID)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		moved, err := dep.ApplyMove(cascadeMove)
		if err != nil {
			continue
		}
		if moved == nil {
			continue
		}
		if err := s.tickets.Update(ctx, *dep); err != nil {
			return fmt.Errorf("update dependent %s: %w", depID, err)
		}
		result.Moves = append(result.Moves, *moved)
		if err := s.emitTicketBlockedEvents(ctx, depID, result, now); err != nil {
			return err
		}
		if err := s.cascadeDownstreamBlock(ctx, depID, result, now, depth+1); err != nil {
			return err
		}
	}
	return nil
}

func (s *ticketMoveService) otherBlockersAllDoneExcept(ctx context.Context, depID, exceptBlockerID string) (bool, error) {
	all, err := s.tickets.ListBlockers(ctx, depID)
	if err != nil {
		return false, fmt.Errorf("list blockers: %w", err)
	}
	for _, b := range all {
		if b.ToTicketID == exceptBlockerID {
			continue
		}
		other, err := s.tickets.GetByID(ctx, b.ToTicketID)
		if err != nil {
			return false, fmt.Errorf("get blocker %s: %w", b.ToTicketID, err)
		}
		if other == nil || other.Status != ticket.StatusDone {
			return false, nil
		}
	}
	return true, nil
}

func (s *ticketMoveService) cascadeUnblock(ctx context.Context, ticketID string, result *cascadeResult) error {
	blocked, err := s.tickets.ListBlockedBy(ctx, ticketID)
	if err != nil {
		return fmt.Errorf("list blocked by: %w", err)
	}

	now := time.Now()
	cascadeMove := ticket.MoveCommand{
		Status:    ticket.StatusToDo,
		Substatus: string(ticket.StatusToDo),
		Actor:     ticket.Actor{Kind: ticket.ActorBot, Name: "cascade"},
		Reason:    "blockers resolved",
	}
	for _, rel := range blocked {
		blockedID := rel.FromTicketID

		blockedTicket, err := s.tickets.GetByID(ctx, blockedID)
		if err != nil {
			return fmt.Errorf("get blocked ticket %s: %w", blockedID, err)
		}
		if blockedTicket == nil || blockedTicket.Status != ticket.StatusBlocked {
			continue
		}
		if !helpers.CanCascadeUnblock(blockedTicket) {
			continue
		}

		allBlockers, err := s.tickets.ListBlockers(ctx, blockedID)
		if err != nil {
			return fmt.Errorf("list blockers for %s: %w", blockedID, err)
		}

		allDone := true
		for _, b := range allBlockers {
			blocker, err := s.tickets.GetByID(ctx, b.ToTicketID)
			if err != nil {
				return fmt.Errorf("get blocker %s: %w", b.ToTicketID, err)
			}
			if blocker == nil || blocker.Status != ticket.StatusDone {
				allDone = false
				break
			}
		}
		if !allDone {
			continue
		}

		moved, err := blockedTicket.ApplyMove(cascadeMove)
		if err != nil {
			return fmt.Errorf("move blocked ticket %s: %w", blockedID, err)
		}
		if moved != nil {
			if err := s.tickets.Update(ctx, *blockedTicket); err != nil {
				return fmt.Errorf("update blocked ticket %s: %w", blockedID, err)
			}
			result.Moves = append(result.Moves, *moved)
			for _, b := range allBlockers {
				result.UnblockedEvents = append(result.UnblockedEvents, ticket.TicketUnblocked{
					TicketID:          blockedID,
					ResolvedBlockerID: b.ToTicketID,
					OccurredAt:        now,
				})
			}
		}
	}
	return nil
}

func (s *ticketMoveService) cascadeParentDone(ctx context.Context, ticketID string, result *cascadeResult, depth int) error {
	if depth >= maxCascadeDepth {
		return nil
	}

	rels, err := s.listAllRelations(ctx, ticketID)
	if err != nil {
		return fmt.Errorf("list relations: %w", err)
	}

	var parentID string
	for _, r := range rels {
		if r.Type == ticket.RelationChildOf && r.FromTicketID == ticketID {
			parentID = r.ToTicketID
			break
		}
	}
	if parentID == "" {
		return nil
	}

	children, err := s.tickets.ListChildren(ctx, parentID)
	if err != nil {
		return fmt.Errorf("list children of %s: %w", parentID, err)
	}

	for _, c := range children {
		child, err := s.tickets.GetByID(ctx, c.FromTicketID)
		if err != nil {
			return fmt.Errorf("get child %s: %w", c.FromTicketID, err)
		}
		if child == nil || child.Status != ticket.StatusDone {
			return nil
		}
	}

	parent, err := s.tickets.GetByID(ctx, parentID)
	if err != nil {
		return fmt.Errorf("get parent %s: %w", parentID, err)
	}
	if parent == nil {
		return nil
	}

	cascadeMove := ticket.MoveCommand{
		Status:    ticket.StatusDone,
		Substatus: string(ticket.StatusDone),
		Actor:     ticket.Actor{Kind: ticket.ActorBot, Name: "cascade"},
		Reason:    "all children done",
	}
	moved, err := parent.ApplyMove(cascadeMove)
	if err != nil {
		return nil
	}
	if moved == nil {
		return nil
	}

	if err := s.tickets.Update(ctx, *parent); err != nil {
		return fmt.Errorf("update parent %s: %w", parentID, err)
	}
	result.Moves = append(result.Moves, *moved)

	return s.cascadeParentDone(ctx, parentID, result, depth+1)
}

func (s *ticketMoveService) listAllRelations(ctx context.Context, ticketID string) ([]ticket.Relation, error) {
	var all []ticket.Relation
	offset := 0
	for {
		batch, total, err := s.tickets.ListRelations(ctx, ticketID, offset, relationPageSize)
		if err != nil {
			return nil, err
		}
		all = append(all, batch...)
		if len(all) >= total || len(batch) == 0 {
			break
		}
		offset += len(batch)
	}
	return all, nil
}
