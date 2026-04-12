package ticket_test

import (
	"context"
	"fmt"
	"testing"

	"naokiagents/service/core/domain/ticket"
)

// stubRepo is a minimal in-memory implementation of TransitionRepository.
type stubRepo struct {
	tickets   map[string]*ticket.Ticket
	relations []ticket.Relation
}

func newStubRepo() *stubRepo {
	return &stubRepo{tickets: make(map[string]*ticket.Ticket)}
}

func (r *stubRepo) addTicket(t ticket.Ticket) {
	r.tickets[t.ID] = &t
}

func (r *stubRepo) GetByID(_ context.Context, id string) (*ticket.Ticket, error) {
	t, ok := r.tickets[id]
	if !ok {
		return nil, nil
	}
	cp := *t
	return &cp, nil
}

func (r *stubRepo) Update(_ context.Context, t ticket.Ticket) error {
	r.tickets[t.ID] = &t
	return nil
}

func (r *stubRepo) ListRelations(_ context.Context, ticketID string) ([]ticket.Relation, error) {
	var out []ticket.Relation
	for _, rel := range r.relations {
		if rel.FromTicketID == ticketID || rel.ToTicketID == ticketID {
			out = append(out, rel)
		}
	}
	return out, nil
}

func (r *stubRepo) ListChildren(_ context.Context, parentID string) ([]ticket.Relation, error) {
	var out []ticket.Relation
	for _, rel := range r.relations {
		if rel.Type == ticket.RelationChildOf && rel.ToTicketID == parentID {
			out = append(out, rel)
		}
	}
	return out, nil
}

func (r *stubRepo) ListBlockers(_ context.Context, ticketID string) ([]ticket.Relation, error) {
	var out []ticket.Relation
	for _, rel := range r.relations {
		if rel.Type == ticket.RelationBlockedBy && rel.FromTicketID == ticketID {
			out = append(out, rel)
		}
	}
	return out, nil
}

func (r *stubRepo) ListBlockedBy(_ context.Context, ticketID string) ([]ticket.Relation, error) {
	var out []ticket.Relation
	for _, rel := range r.relations {
		if rel.Type == ticket.RelationBlockedBy && rel.ToTicketID == ticketID {
			out = append(out, rel)
		}
	}
	return out, nil
}

// ---------------------------------------------------------------------------
// Cascade unblock
// ---------------------------------------------------------------------------

func TestTransitionService_CascadeUnblock_Single(t *testing.T) {
	repo := newStubRepo()
	// A blocks B. A transitions to DONE → B should unblock to TODO.
	repo.addTicket(ticket.Ticket{ID: "A", Status: ticket.StatusReviewing})
	repo.addTicket(ticket.Ticket{ID: "B", Status: ticket.StatusBlocked})
	repo.relations = []ticket.Relation{
		{ID: "r-1", FromTicketID: "B", ToTicketID: "A", Type: ticket.RelationBlockedBy},
	}

	svc := ticket.NewTransitionService(repo)
	result, err := svc.TransitionWithCascade(context.Background(), "A", ticket.StatusDone)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	b := repo.tickets["B"]
	if b.Status != ticket.StatusTodo {
		t.Errorf("B.Status = %q, want TODO", b.Status)
	}

	// Should have 2 StatusChanged: A→DONE, B→TODO.
	if len(result.StatusChanged) != 2 {
		t.Fatalf("StatusChanged len = %d, want 2", len(result.StatusChanged))
	}
	if result.StatusChanged[0].TicketID != "A" || result.StatusChanged[0].NewStatus != ticket.StatusDone {
		t.Errorf("StatusChanged[0] = %+v, want A→DONE", result.StatusChanged[0])
	}
	if result.StatusChanged[1].TicketID != "B" || result.StatusChanged[1].NewStatus != ticket.StatusTodo {
		t.Errorf("StatusChanged[1] = %+v, want B→TODO", result.StatusChanged[1])
	}

	if len(result.UnblockedEvents) != 1 {
		t.Fatalf("UnblockedEvents len = %d, want 1", len(result.UnblockedEvents))
	}
	if result.UnblockedEvents[0].TicketID != "B" || result.UnblockedEvents[0].ResolvedBlockerID != "A" {
		t.Errorf("UnblockedEvent = %+v", result.UnblockedEvents[0])
	}
}

func TestTransitionService_CascadeUnblock_StillBlocked(t *testing.T) {
	repo := newStubRepo()
	// A and C both block B. A → DONE, but C is still DOING → B stays BLOCKED.
	repo.addTicket(ticket.Ticket{ID: "A", Status: ticket.StatusReviewing})
	repo.addTicket(ticket.Ticket{ID: "B", Status: ticket.StatusBlocked})
	repo.addTicket(ticket.Ticket{ID: "C", Status: ticket.StatusDoing})
	repo.relations = []ticket.Relation{
		{ID: "r-1", FromTicketID: "B", ToTicketID: "A", Type: ticket.RelationBlockedBy},
		{ID: "r-2", FromTicketID: "B", ToTicketID: "C", Type: ticket.RelationBlockedBy},
	}

	svc := ticket.NewTransitionService(repo)
	result, err := svc.TransitionWithCascade(context.Background(), "A", ticket.StatusDone)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	b := repo.tickets["B"]
	if b.Status != ticket.StatusBlocked {
		t.Errorf("B.Status = %q, want BLOCKED", b.Status)
	}
	if len(result.StatusChanged) != 1 {
		t.Errorf("StatusChanged len = %d, want 1 (only A)", len(result.StatusChanged))
	}
}

func TestTransitionService_CascadeUnblock_MultiLevel(t *testing.T) {
	repo := newStubRepo()
	// A blocks B, B blocks C. A → DONE → B unblocks. C stays BLOCKED (B not DONE).
	repo.addTicket(ticket.Ticket{ID: "A", Status: ticket.StatusReviewing})
	repo.addTicket(ticket.Ticket{ID: "B", Status: ticket.StatusBlocked})
	repo.addTicket(ticket.Ticket{ID: "C", Status: ticket.StatusBlocked})
	repo.relations = []ticket.Relation{
		{ID: "r-1", FromTicketID: "B", ToTicketID: "A", Type: ticket.RelationBlockedBy},
		{ID: "r-2", FromTicketID: "C", ToTicketID: "B", Type: ticket.RelationBlockedBy},
	}

	svc := ticket.NewTransitionService(repo)
	_, err := svc.TransitionWithCascade(context.Background(), "A", ticket.StatusDone)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	b := repo.tickets["B"]
	if b.Status != ticket.StatusTodo {
		t.Errorf("B.Status = %q, want TODO", b.Status)
	}
	c := repo.tickets["C"]
	if c.Status != ticket.StatusBlocked {
		t.Errorf("C.Status = %q, want BLOCKED (B not DONE yet)", c.Status)
	}
}

// ---------------------------------------------------------------------------
// Downstream auto-block (BlockedByMe cascade)
// ---------------------------------------------------------------------------

func TestTransitionService_DownstreamBlock_SingleDependent(t *testing.T) {
	repo := newStubRepo()
	// X blocks Y (Y BLOCKED_BY X). X → BLOCKED → Y → BLOCKED.
	repo.addTicket(ticket.Ticket{ID: "X", Status: ticket.StatusTodo})
	repo.addTicket(ticket.Ticket{ID: "Y", Status: ticket.StatusTodo})
	repo.relations = []ticket.Relation{
		{ID: "r-1", FromTicketID: "Y", ToTicketID: "X", Type: ticket.RelationBlockedBy},
	}

	svc := ticket.NewTransitionService(repo)
	result, err := svc.TransitionWithCascade(context.Background(), "X", ticket.StatusBlocked)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if repo.tickets["Y"].Status != ticket.StatusBlocked {
		t.Errorf("Y.Status = %q, want BLOCKED", repo.tickets["Y"].Status)
	}
	if len(result.StatusChanged) != 2 {
		t.Fatalf("StatusChanged len = %d, want 2 (X+Y)", len(result.StatusChanged))
	}
}

func TestTransitionService_DownstreamBlock_SkipsWhenOtherBlockerNotDone(t *testing.T) {
	repo := newStubRepo()
	repo.addTicket(ticket.Ticket{ID: "X", Status: ticket.StatusTodo})
	repo.addTicket(ticket.Ticket{ID: "Y", Status: ticket.StatusTodo})
	repo.addTicket(ticket.Ticket{ID: "Z", Status: ticket.StatusDoing})
	repo.relations = []ticket.Relation{
		{ID: "r-1", FromTicketID: "Y", ToTicketID: "X", Type: ticket.RelationBlockedBy},
		{ID: "r-2", FromTicketID: "Y", ToTicketID: "Z", Type: ticket.RelationBlockedBy},
	}

	svc := ticket.NewTransitionService(repo)
	_, err := svc.TransitionWithCascade(context.Background(), "X", ticket.StatusBlocked)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if repo.tickets["Y"].Status != ticket.StatusTodo {
		t.Errorf("Y.Status = %q, want TODO (Z still not DONE)", repo.tickets["Y"].Status)
	}
}

func TestTransitionService_DownstreamBlock_WhenOtherBlockersDone(t *testing.T) {
	repo := newStubRepo()
	repo.addTicket(ticket.Ticket{ID: "X", Status: ticket.StatusTodo})
	repo.addTicket(ticket.Ticket{ID: "Y", Status: ticket.StatusTodo})
	repo.addTicket(ticket.Ticket{ID: "Z", Status: ticket.StatusDone})
	repo.relations = []ticket.Relation{
		{ID: "r-1", FromTicketID: "Y", ToTicketID: "X", Type: ticket.RelationBlockedBy},
		{ID: "r-2", FromTicketID: "Y", ToTicketID: "Z", Type: ticket.RelationBlockedBy},
	}

	svc := ticket.NewTransitionService(repo)
	_, err := svc.TransitionWithCascade(context.Background(), "X", ticket.StatusBlocked)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if repo.tickets["Y"].Status != ticket.StatusBlocked {
		t.Errorf("Y.Status = %q, want BLOCKED", repo.tickets["Y"].Status)
	}
}

func TestTransitionService_DownstreamBlock_Chain(t *testing.T) {
	repo := newStubRepo()
	repo.addTicket(ticket.Ticket{ID: "X", Status: ticket.StatusTodo})
	repo.addTicket(ticket.Ticket{ID: "Y", Status: ticket.StatusTodo})
	repo.addTicket(ticket.Ticket{ID: "Z", Status: ticket.StatusTodo})
	repo.relations = []ticket.Relation{
		{ID: "r-1", FromTicketID: "Y", ToTicketID: "X", Type: ticket.RelationBlockedBy},
		{ID: "r-2", FromTicketID: "Z", ToTicketID: "Y", Type: ticket.RelationBlockedBy},
	}

	svc := ticket.NewTransitionService(repo)
	_, err := svc.TransitionWithCascade(context.Background(), "X", ticket.StatusBlocked)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if repo.tickets["Y"].Status != ticket.StatusBlocked {
		t.Errorf("Y.Status = %q, want BLOCKED", repo.tickets["Y"].Status)
	}
	if repo.tickets["Z"].Status != ticket.StatusBlocked {
		t.Errorf("Z.Status = %q, want BLOCKED", repo.tickets["Z"].Status)
	}
}

// ---------------------------------------------------------------------------
// Parent completion
// ---------------------------------------------------------------------------

func TestTransitionService_ParentDone_LastChild(t *testing.T) {
	repo := newStubRepo()
	// Parent P with children C1 (DONE) and C2 (REVIEWING). C2 → DONE → P should become DONE.
	repo.addTicket(ticket.Ticket{ID: "P", Status: ticket.StatusReviewing})
	repo.addTicket(ticket.Ticket{ID: "C1", Status: ticket.StatusDone})
	repo.addTicket(ticket.Ticket{ID: "C2", Status: ticket.StatusReviewing})
	repo.relations = []ticket.Relation{
		{ID: "r-1", FromTicketID: "C1", ToTicketID: "P", Type: ticket.RelationChildOf},
		{ID: "r-2", FromTicketID: "C2", ToTicketID: "P", Type: ticket.RelationChildOf},
	}

	svc := ticket.NewTransitionService(repo)
	result, err := svc.TransitionWithCascade(context.Background(), "C2", ticket.StatusDone)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	p := repo.tickets["P"]
	if p.Status != ticket.StatusDone {
		t.Errorf("P.Status = %q, want DONE", p.Status)
	}
	// C2→DONE + P→DONE
	if len(result.StatusChanged) != 2 {
		t.Fatalf("StatusChanged len = %d, want 2", len(result.StatusChanged))
	}
}

func TestTransitionService_ParentDone_NotLast(t *testing.T) {
	repo := newStubRepo()
	// Parent P with children C1 (DOING) and C2 (REVIEWING). C2 → DONE → P stays.
	repo.addTicket(ticket.Ticket{ID: "P", Status: ticket.StatusReviewing})
	repo.addTicket(ticket.Ticket{ID: "C1", Status: ticket.StatusDoing})
	repo.addTicket(ticket.Ticket{ID: "C2", Status: ticket.StatusReviewing})
	repo.relations = []ticket.Relation{
		{ID: "r-1", FromTicketID: "C1", ToTicketID: "P", Type: ticket.RelationChildOf},
		{ID: "r-2", FromTicketID: "C2", ToTicketID: "P", Type: ticket.RelationChildOf},
	}

	svc := ticket.NewTransitionService(repo)
	result, err := svc.TransitionWithCascade(context.Background(), "C2", ticket.StatusDone)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	p := repo.tickets["P"]
	if p.Status != ticket.StatusReviewing {
		t.Errorf("P.Status = %q, want DOING", p.Status)
	}
	if len(result.StatusChanged) != 1 {
		t.Errorf("StatusChanged len = %d, want 1 (only C2)", len(result.StatusChanged))
	}
}

func TestTransitionService_ParentDone_Recursive(t *testing.T) {
	repo := newStubRepo()
	// G → P (only child) → C (only child). C → DONE → P → DONE → G → DONE.
	repo.addTicket(ticket.Ticket{ID: "G", Status: ticket.StatusReviewing})
	repo.addTicket(ticket.Ticket{ID: "P", Status: ticket.StatusReviewing})
	repo.addTicket(ticket.Ticket{ID: "C", Status: ticket.StatusReviewing})
	repo.relations = []ticket.Relation{
		{ID: "r-1", FromTicketID: "C", ToTicketID: "P", Type: ticket.RelationChildOf},
		{ID: "r-2", FromTicketID: "P", ToTicketID: "G", Type: ticket.RelationChildOf},
	}

	svc := ticket.NewTransitionService(repo)
	result, err := svc.TransitionWithCascade(context.Background(), "C", ticket.StatusDone)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if repo.tickets["P"].Status != ticket.StatusDone {
		t.Errorf("P.Status = %q, want DONE", repo.tickets["P"].Status)
	}
	if repo.tickets["G"].Status != ticket.StatusDone {
		t.Errorf("G.Status = %q, want DONE", repo.tickets["G"].Status)
	}
	// C→DONE, P→DONE, G→DONE
	if len(result.StatusChanged) != 3 {
		t.Errorf("StatusChanged len = %d, want 3", len(result.StatusChanged))
	}
}

// ---------------------------------------------------------------------------
// No cascades
// ---------------------------------------------------------------------------

func TestTransitionService_NoCascades(t *testing.T) {
	repo := newStubRepo()
	repo.addTicket(ticket.Ticket{ID: "t-1", Status: ticket.StatusReviewing})

	svc := ticket.NewTransitionService(repo)
	result, err := svc.TransitionWithCascade(context.Background(), "t-1", ticket.StatusDone)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result.StatusChanged) != 1 {
		t.Errorf("StatusChanged len = %d, want 1", len(result.StatusChanged))
	}
	if len(result.BlockedEvents) != 0 {
		t.Errorf("BlockedEvents len = %d, want 0", len(result.BlockedEvents))
	}
	if len(result.UnblockedEvents) != 0 {
		t.Errorf("UnblockedEvents len = %d, want 0", len(result.UnblockedEvents))
	}
}

// ---------------------------------------------------------------------------
// Depth limit
// ---------------------------------------------------------------------------

func TestTransitionService_DepthLimit(t *testing.T) {
	repo := newStubRepo()
	// Build a chain of 15 levels deep: each is the only child of the next.
	// Depth limit is 10, so cascade should stop.
	const depth = 15
	ids := make([]string, depth+1)
	for i := range ids {
		ids[i] = fmt.Sprintf("t-%d", i)
		status := ticket.StatusReviewing
		if i == 0 {
			status = ticket.StatusReviewing // leaf, will transition to DONE
		}
		repo.addTicket(ticket.Ticket{ID: ids[i], Status: status})
	}
	for i := 0; i < depth; i++ {
		repo.relations = append(repo.relations, ticket.Relation{
			ID:           fmt.Sprintf("r-%d", i),
			FromTicketID: ids[i],
			ToTicketID:   ids[i+1],
			Type:         ticket.RelationChildOf,
		})
	}

	svc := ticket.NewTransitionService(repo)
	_, err := svc.TransitionWithCascade(context.Background(), ids[0], ticket.StatusDone)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// First 11 tickets (index 0–10) should be DONE (leaf + 10 cascade levels).
	for i := 0; i <= 10; i++ {
		if repo.tickets[ids[i]].Status != ticket.StatusDone {
			t.Errorf("%s.Status = %q, want DONE", ids[i], repo.tickets[ids[i]].Status)
		}
	}
	// Tickets beyond depth 10 should remain REVIEWING.
	for i := 11; i <= depth; i++ {
		if repo.tickets[ids[i]].Status != ticket.StatusReviewing {
			t.Errorf("%s.Status = %q, want REVIEWING (beyond depth limit)", ids[i], repo.tickets[ids[i]].Status)
		}
	}
}
