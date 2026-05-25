package ticket

import (
	"context"
	"fmt"
	"time"
)

const maxCascadeDepth = 10

// TransitionRepository is the narrow interface the transition service needs.
type TransitionRepository interface {
	GetByID(ctx context.Context, id string) (*Ticket, error)
	Update(ctx context.Context, t Ticket) error
	ListRelations(ctx context.Context, ticketID string) ([]Relation, error)
	ListChildren(ctx context.Context, parentID string) ([]Relation, error)
	ListBlockers(ctx context.Context, ticketID string) ([]Relation, error)
	ListBlockedBy(ctx context.Context, ticketID string) ([]Relation, error)
}

// TransitionResult holds events generated during a transition and its cascades.
type TransitionResult struct {
	Moves           []TicketMoved
	BlockedEvents   []TicketBlocked
	UnblockedEvents []TicketUnblocked
}

// TransitionService orchestrates ticket transitions with cascading side-effects.
type TransitionService struct {
	tickets TransitionRepository
}

func NewTransitionService(tickets TransitionRepository) *TransitionService {
	return &TransitionService{tickets: tickets}
}

// TransitionWithCascade is a legacy entrypoint kept for callers that only
// care about the status axis. It synthesizes a BOT-driven Move with default
// (builtin) substatus and nil agentic, and delegates to MoveWithCascade.
func (s *TransitionService) TransitionWithCascade(ctx context.Context, ticketID string, next Status) (*TransitionResult, error) {
	return s.MoveWithCascade(ctx, ticketID, Move{
		Status:    next,
		Substatus: string(next),
		Actor:     Actor{Kind: ActorBot, Name: "transition"},
		Reason:    "transition",
	})
}

// MoveWithCascade applies a Move to a ticket and triggers cascading
// unblocks (when DONE), downstream blocks (when BLOCKED) and parent
// completions. Returns the full set of moves and side-effect events.
func (s *TransitionService) MoveWithCascade(ctx context.Context, ticketID string, m Move) (*TransitionResult, error) {
	t, err := s.tickets.GetByID(ctx, ticketID)
	if err != nil {
		return nil, fmt.Errorf("get ticket: %w", err)
	}
	if t == nil {
		return nil, fmt.Errorf("ticket not found: %s", ticketID)
	}

	oldStatus := t.Status
	moved, err := t.Move(m)
	if err != nil {
		return nil, fmt.Errorf("move: %w", err)
	}

	result := &TransitionResult{}

	// Noop — same triple.
	if moved == nil {
		return result, nil
	}

	if err := s.tickets.Update(ctx, *t); err != nil {
		return nil, fmt.Errorf("update ticket: %w", err)
	}
	result.Moves = append(result.Moves, *moved)

	// Blocking events.
	now := time.Now()
	switch {
	case m.Status == StatusBlocked:
		if err := s.emitTicketBlockedEvents(ctx, ticketID, result, now); err != nil {
			return nil, err
		}

	case oldStatus == StatusBlocked:
		blockers, err := s.tickets.ListBlockers(ctx, ticketID)
		if err != nil {
			return nil, fmt.Errorf("list blockers: %w", err)
		}
		for _, b := range blockers {
			result.UnblockedEvents = append(result.UnblockedEvents, TicketUnblocked{
				TicketID:          ticketID,
				ResolvedBlockerID: b.ToTicketID,
				OccurredAt:        now,
			})
		}
	}

	// When the subject becomes BLOCKED, dependents that list it as their only
	// unresolved blocker (all other blockers are DONE) transition to BLOCKED.
	if m.Status == StatusBlocked {
		if err := s.cascadeDownstreamBlock(ctx, ticketID, result, now, 0); err != nil {
			return nil, fmt.Errorf("cascade downstream block: %w", err)
		}
	}

	// Cascades only trigger when transitioning to DONE.
	if m.Status == StatusDone {
		if err := s.cascadeUnblock(ctx, ticketID, result); err != nil {
			return nil, fmt.Errorf("cascade unblock: %w", err)
		}
		if err := s.cascadeParentDone(ctx, ticketID, result, 0); err != nil {
			return nil, fmt.Errorf("cascade parent done: %w", err)
		}
	}

	return result, nil
}

func (s *TransitionService) emitTicketBlockedEvents(ctx context.Context, blockedTicketID string, result *TransitionResult, now time.Time) error {
	blockers, err := s.tickets.ListBlockers(ctx, blockedTicketID)
	if err != nil {
		return fmt.Errorf("list blockers: %w", err)
	}
	for _, b := range blockers {
		result.BlockedEvents = append(result.BlockedEvents, TicketBlocked{
			TicketID:   blockedTicketID,
			BlockerID:  b.ToTicketID,
			OccurredAt: now,
		})
	}
	return nil
}

// cascadeDownstreamBlock runs when blockerID becomes BLOCKED. For each dependent Y
// with a BLOCKED_BY edge to blockerID, if every other blocker of Y is DONE,
// transitions Y to BLOCKED and recurses.
func (s *TransitionService) cascadeDownstreamBlock(ctx context.Context, blockerID string, result *TransitionResult, now time.Time, depth int) error {
	if depth >= maxCascadeDepth {
		return nil
	}
	deps, err := s.tickets.ListBlockedBy(ctx, blockerID)
	if err != nil {
		return fmt.Errorf("list blocked by: %w", err)
	}
	cascadeMove := Move{
		Status:    StatusBlocked,
		Substatus: string(StatusBlocked),
		Actor:     Actor{Kind: ActorBot, Name: "cascade"},
		Reason:    "downstream block cascade",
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
		if dep.Status == StatusBlocked || dep.Status == StatusDone || dep.Status == StatusCancelled {
			continue
		}
		ok, err := s.otherBlockersAllDoneExcept(ctx, depID, blockerID)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		moved, err := dep.Move(cascadeMove)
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

func (s *TransitionService) otherBlockersAllDoneExcept(ctx context.Context, depID, exceptBlockerID string) (bool, error) {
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
		if other == nil || other.Status != StatusDone {
			return false, nil
		}
	}
	return true, nil
}

// cascadeUnblock finds tickets blocked by ticketID and transitions them to
// TO_DO if all their blockers are now DONE.
func (s *TransitionService) cascadeUnblock(ctx context.Context, ticketID string, result *TransitionResult) error {
	blocked, err := s.tickets.ListBlockedBy(ctx, ticketID)
	if err != nil {
		return fmt.Errorf("list blocked by: %w", err)
	}

	now := time.Now()
	cascadeMove := Move{
		Status:    StatusToDo,
		Substatus: string(StatusToDo),
		Actor:     Actor{Kind: ActorBot, Name: "cascade"},
		Reason:    "blockers resolved",
	}
	for _, rel := range blocked {
		blockedID := rel.FromTicketID

		blockedTicket, err := s.tickets.GetByID(ctx, blockedID)
		if err != nil {
			return fmt.Errorf("get blocked ticket %s: %w", blockedID, err)
		}
		if blockedTicket == nil || blockedTicket.Status != StatusBlocked {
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
			if blocker == nil || blocker.Status != StatusDone {
				allDone = false
				break
			}
		}
		if !allDone {
			continue
		}

		moved, err := blockedTicket.Move(cascadeMove)
		if err != nil {
			return fmt.Errorf("move blocked ticket %s: %w", blockedID, err)
		}
		if moved != nil {
			if err := s.tickets.Update(ctx, *blockedTicket); err != nil {
				return fmt.Errorf("update blocked ticket %s: %w", blockedID, err)
			}
			result.Moves = append(result.Moves, *moved)
			for _, b := range allBlockers {
				result.UnblockedEvents = append(result.UnblockedEvents, TicketUnblocked{
					TicketID:          blockedID,
					ResolvedBlockerID: b.ToTicketID,
					OccurredAt:        now,
				})
			}
		}
	}
	return nil
}

// cascadeParentDone checks if all siblings of ticketID are DONE and, if so,
// transitions the parent to DONE. Recurses up to maxCascadeDepth.
func (s *TransitionService) cascadeParentDone(ctx context.Context, ticketID string, result *TransitionResult, depth int) error {
	if depth >= maxCascadeDepth {
		return nil
	}

	rels, err := s.tickets.ListRelations(ctx, ticketID)
	if err != nil {
		return fmt.Errorf("list relations: %w", err)
	}

	// Find parent: CHILD_OF where FromTicketID == ticketID.
	var parentID string
	for _, r := range rels {
		if r.Type == RelationChildOf && r.FromTicketID == ticketID {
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
		if child == nil || child.Status != StatusDone {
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

	cascadeMove := Move{
		Status:    StatusDone,
		Substatus: string(StatusDone),
		Actor:     Actor{Kind: ActorBot, Name: "cascade"},
		Reason:    "all children done",
	}
	moved, err := parent.Move(cascadeMove)
	if err != nil {
		// Parent may not be in a state that allows → DONE; that's fine.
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
