package dependencyanalyzer

import (
	"context"
	"fmt"

	"naokiagents/service/core/application/services/dependencyanalyzer/library"
	"naokiagents/service/core/domain/ticket"
)

func (s *service) ApplyBlocker(ctx context.Context, orgID, dependentTicketID string, blocker DetectedBlocker) error {
	if s.deps.Tickets == nil {
		return fmt.Errorf("dependencyanalyzer: tickets repository required")
	}
	if s.deps.TicketMove == nil {
		return fmt.Errorf("dependencyanalyzer: ticket move service required")
	}
	if dependentTicketID == "" || blocker.BlockerTicketID == "" {
		return fmt.Errorf("dependencyanalyzer: dependent and blocker ticket ids required")
	}

	blockerTicket, err := s.deps.Tickets.GetByID(ctx, blocker.BlockerTicketID)
	if err != nil {
		return fmt.Errorf("get blocker ticket: %w", err)
	}
	if blockerTicket == nil {
		return fmt.Errorf("dependencyanalyzer: blocker ticket not found")
	}
	if !blockerStillOpen(blockerTicket) {
		return nil
	}

	rels, err := s.collectBlockedByRelations(ctx, dependentTicketID, blocker.BlockerTicketID)
	if err != nil {
		return err
	}
	if library.WouldCreateCycle(rels, dependentTicketID, blocker.BlockerTicketID) {
		return ErrCycleDetected
	}

	hasEdge := hasBlockedByEdge(rels, dependentTicketID, blocker.BlockerTicketID)
	if !hasEdge {
		if _, err := s.deps.Tickets.AddRelation(ctx, ticket.Relation{
			FromTicketID: dependentTicketID,
			ToTicketID:   blocker.BlockerTicketID,
			Type:         ticket.RelationBlockedBy,
		}); err != nil {
			return fmt.Errorf("add BLOCKED_BY relation: %w", err)
		}
	}

	dep, err := s.deps.Tickets.GetByID(ctx, dependentTicketID)
	if err != nil {
		return fmt.Errorf("get dependent ticket: %w", err)
	}
	if dep == nil {
		return fmt.Errorf("dependencyanalyzer: dependent ticket not found")
	}

	if dep.Status == ticket.StatusBlocked && dep.Agentic != nil && *dep.Agentic == ticket.AgenticDependency {
		return nil
	}
	if !shouldMoveToBlocked(dep) {
		return nil
	}

	depTag := ticket.AgenticDependency
	move := ticket.MoveCommand{
		Status:    ticket.StatusBlocked,
		Substatus: string(ticket.StatusBlocked),
		Agentic:   &depTag,
		Actor:     ticket.Actor{Kind: ticket.ActorBot, Name: "dependency-analyzer"},
		Reason:    fmt.Sprintf("dependency: %s", blocker.Reason),
	}
	if _, err := s.deps.TicketMove.Move(ctx, orgID, dependentTicketID, move); err != nil {
		return fmt.Errorf("move dependent to BLOCKED: %w", err)
	}
	return nil
}

func shouldMoveToBlocked(t *ticket.Ticket) bool {
	if t.Status == ticket.StatusBlocked {
		if t.Agentic == nil {
			return false
		}
		switch *t.Agentic {
		case ticket.AgenticDependency:
			return false
		case ticket.AgenticAmbiguous, ticket.AgenticComplex, ticket.AgenticDecomposing, ticket.AgenticUnworkable:
			return true
		default:
			return false
		}
	}
	if t.Agentic == nil {
		return true
	}
	switch *t.Agentic {
	case ticket.AgenticAmbiguous, ticket.AgenticComplex, ticket.AgenticDecomposing, ticket.AgenticUnworkable:
		return false
	default:
		return true
	}
}

func blockerStillOpen(t *ticket.Ticket) bool {
	switch t.Status {
	case ticket.StatusDone, ticket.StatusDelivered, ticket.StatusCancelled:
		return false
	default:
		return true
	}
}

func hasBlockedByEdge(rels []ticket.Relation, dependentID, blockerID string) bool {
	for _, r := range rels {
		if r.Type == ticket.RelationBlockedBy && r.FromTicketID == dependentID && r.ToTicketID == blockerID {
			return true
		}
	}
	return false
}

func (s *service) collectBlockedByRelations(ctx context.Context, dependentID, blockerID string) ([]ticket.Relation, error) {
	seen := map[string]struct{}{}
	var out []ticket.Relation
	queue := []string{dependentID, blockerID}
	for len(queue) > 0 && len(out) < 100 {
		id := queue[0]
		queue = queue[1:]
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		rels, _, err := s.deps.Tickets.ListRelations(ctx, id, 0, 100)
		if err != nil {
			return nil, fmt.Errorf("list relations: %w", err)
		}
		for _, r := range rels {
			if r.Type != ticket.RelationBlockedBy {
				continue
			}
			out = append(out, r)
			if _, known := seen[r.FromTicketID]; !known {
				queue = append(queue, r.FromTicketID)
			}
			if _, known := seen[r.ToTicketID]; !known {
				queue = append(queue, r.ToTicketID)
			}
		}
	}
	return out, nil
}
