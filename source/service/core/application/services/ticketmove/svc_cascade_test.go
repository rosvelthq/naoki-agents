package ticketmove

import (
	"context"
	"fmt"
	"testing"
	"time"

	"naokiagents/service/core/domain/ticket"
)

// cascadeTestRepo is an in-memory TicketRepository for cascade unit tests.
type cascadeTestRepo struct {
	tickets   map[string]*ticket.Ticket
	relations []ticket.Relation
}

func newCascadeTestRepo() *cascadeTestRepo {
	return &cascadeTestRepo{tickets: make(map[string]*ticket.Ticket)}
}

func (r *cascadeTestRepo) addTicket(t ticket.Ticket) {
	r.tickets[t.ID] = &t
}

func (r *cascadeTestRepo) GetByID(_ context.Context, id string) (*ticket.Ticket, error) {
	t, ok := r.tickets[id]
	if !ok {
		return nil, nil
	}
	cp := *t
	return &cp, nil
}

func (r *cascadeTestRepo) Update(_ context.Context, t ticket.Ticket) error {
	r.tickets[t.ID] = &t
	return nil
}

func (r *cascadeTestRepo) ListRelations(_ context.Context, ticketID string, offset, limit int) ([]ticket.Relation, int, error) {
	var all []ticket.Relation
	for _, rel := range r.relations {
		if rel.FromTicketID == ticketID || rel.ToTicketID == ticketID {
			all = append(all, rel)
		}
	}
	if offset >= len(all) {
		return nil, len(all), nil
	}
	end := offset + limit
	if end > len(all) {
		end = len(all)
	}
	return all[offset:end], len(all), nil
}

func (r *cascadeTestRepo) ListChildren(_ context.Context, parentID string) ([]ticket.Relation, error) {
	var out []ticket.Relation
	for _, rel := range r.relations {
		if rel.Type == ticket.RelationChildOf && rel.ToTicketID == parentID {
			out = append(out, rel)
		}
	}
	return out, nil
}

func (r *cascadeTestRepo) ListBlockers(_ context.Context, ticketID string) ([]ticket.Relation, error) {
	var out []ticket.Relation
	for _, rel := range r.relations {
		if rel.Type == ticket.RelationBlockedBy && rel.FromTicketID == ticketID {
			out = append(out, rel)
		}
	}
	return out, nil
}

func (r *cascadeTestRepo) ListBlockedBy(_ context.Context, ticketID string) ([]ticket.Relation, error) {
	var out []ticket.Relation
	for _, rel := range r.relations {
		if rel.Type == ticket.RelationBlockedBy && rel.ToTicketID == ticketID {
			out = append(out, rel)
		}
	}
	return out, nil
}

func (r *cascadeTestRepo) Create(context.Context, ticket.Ticket) (string, error) {
	panic("unused in cascade tests")
}
func (r *cascadeTestRepo) Delete(context.Context, string) error { panic("unused in cascade tests") }
func (r *cascadeTestRepo) ListByTracker(context.Context, string, int, int) ([]ticket.Ticket, int, error) {
	panic("unused in cascade tests")
}
func (r *cascadeTestRepo) ListByProjectAndStatuses(context.Context, string, []ticket.Status) ([]ticket.Ticket, error) {
	panic("unused in cascade tests")
}
func (r *cascadeTestRepo) ListByProjectAndKind(context.Context, string, ticket.Kind, int, int) ([]ticket.Ticket, int, error) {
	panic("unused in cascade tests")
}
func (r *cascadeTestRepo) AddLabel(context.Context, string, string) error {
	panic("unused in cascade tests")
}
func (r *cascadeTestRepo) RemoveLabel(context.Context, string, string) error {
	panic("unused in cascade tests")
}
func (r *cascadeTestRepo) ListLabels(context.Context, string, int, int) ([]ticket.Label, int, error) {
	panic("unused in cascade tests")
}
func (r *cascadeTestRepo) AddRelation(context.Context, ticket.Relation) (string, error) {
	panic("unused in cascade tests")
}
func (r *cascadeTestRepo) LinkChildren(context.Context, string, []string) error {
	panic("unused in cascade tests")
}
func (r *cascadeTestRepo) GetRelationByID(context.Context, string) (*ticket.Relation, error) {
	panic("unused in cascade tests")
}
func (r *cascadeTestRepo) RemoveRelation(context.Context, string) error {
	panic("unused in cascade tests")
}
func (r *cascadeTestRepo) CreateThread(context.Context, ticket.Thread) (string, error) {
	panic("unused in cascade tests")
}
func (r *cascadeTestRepo) GetThreadByID(context.Context, string) (*ticket.Thread, error) {
	panic("unused in cascade tests")
}
func (r *cascadeTestRepo) ListThreads(context.Context, string, int, int) ([]ticket.Thread, int, error) {
	panic("unused in cascade tests")
}
func (r *cascadeTestRepo) CreateMessage(context.Context, ticket.Message) (string, time.Time, error) {
	panic("unused in cascade tests")
}
func (r *cascadeTestRepo) GetMessageByID(context.Context, string) (*ticket.Message, error) {
	return nil, nil
}
func (r *cascadeTestRepo) ListMessages(context.Context, string, int, int) ([]ticket.Message, int, error) {
	panic("unused in cascade tests")
}
func (r *cascadeTestRepo) CountByOrganization(context.Context, string) (int64, error) { return 0, nil }

func newCascadeTestService(repo *cascadeTestRepo) *ticketMoveService {
	return &ticketMoveService{tickets: repo}
}

func botMoveCommand(next ticket.Status) ticket.MoveCommand {
	return ticket.MoveCommand{
		Status:    next,
		Substatus: string(next),
		Actor:     ticket.Actor{Kind: ticket.ActorBot, Name: "transition"},
		Reason:    "transition",
	}
}

func TestMoveWithCascade_Unblock_Single(t *testing.T) {
	repo := newCascadeTestRepo()
	dep := ticket.AgenticDependency
	repo.addTicket(ticket.Ticket{ID: "A", Status: ticket.StatusInReview})
	repo.addTicket(ticket.Ticket{ID: "B", Status: ticket.StatusBlocked, Agentic: &dep})
	repo.relations = []ticket.Relation{
		{ID: "r-1", FromTicketID: "B", ToTicketID: "A", Type: ticket.RelationBlockedBy},
	}

	svc := newCascadeTestService(repo)
	result, err := svc.moveWithCascade(context.Background(), "A", botMoveCommand(ticket.StatusDone))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	b := repo.tickets["B"]
	if b.Status != ticket.StatusToDo {
		t.Errorf("B.Status = %q, want TODO", b.Status)
	}
	if len(result.Moves) != 2 {
		t.Fatalf("Moves len = %d, want 2", len(result.Moves))
	}
	if result.Moves[0].TicketID != "A" || result.Moves[0].To.Status != ticket.StatusDone {
		t.Errorf("Moves[0] = %+v, want A→DONE", result.Moves[0])
	}
	if result.Moves[1].TicketID != "B" || result.Moves[1].To.Status != ticket.StatusToDo {
		t.Errorf("Moves[1] = %+v, want B→TODO", result.Moves[1])
	}
	if len(result.UnblockedEvents) != 1 {
		t.Fatalf("UnblockedEvents len = %d, want 1", len(result.UnblockedEvents))
	}
}

func TestMoveWithCascade_Unblock_HumanStaysBlocked(t *testing.T) {
	repo := newCascadeTestRepo()
	repo.addTicket(ticket.Ticket{ID: "A", Status: ticket.StatusInReview})
	repo.addTicket(ticket.Ticket{ID: "B", Status: ticket.StatusBlocked})
	repo.relations = []ticket.Relation{
		{ID: "r-1", FromTicketID: "B", ToTicketID: "A", Type: ticket.RelationBlockedBy},
	}
	svc := newCascadeTestService(repo)
	if _, err := svc.moveWithCascade(context.Background(), "A", botMoveCommand(ticket.StatusDone)); err != nil {
		t.Fatal(err)
	}
	if repo.tickets["B"].Status != ticket.StatusBlocked {
		t.Fatalf("B.Status = %q, want BLOCKED", repo.tickets["B"].Status)
	}
}

func TestMoveWithCascade_Unblock_StillBlocked(t *testing.T) {
	repo := newCascadeTestRepo()
	repo.addTicket(ticket.Ticket{ID: "A", Status: ticket.StatusInReview})
	repo.addTicket(ticket.Ticket{ID: "B", Status: ticket.StatusBlocked})
	repo.addTicket(ticket.Ticket{ID: "C", Status: ticket.StatusInProgress})
	repo.relations = []ticket.Relation{
		{ID: "r-1", FromTicketID: "B", ToTicketID: "A", Type: ticket.RelationBlockedBy},
		{ID: "r-2", FromTicketID: "B", ToTicketID: "C", Type: ticket.RelationBlockedBy},
	}

	svc := newCascadeTestService(repo)
	result, err := svc.moveWithCascade(context.Background(), "A", botMoveCommand(ticket.StatusDone))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if repo.tickets["B"].Status != ticket.StatusBlocked {
		t.Errorf("B.Status = %q, want BLOCKED", repo.tickets["B"].Status)
	}
	if len(result.Moves) != 1 {
		t.Errorf("Moves len = %d, want 1 (only A)", len(result.Moves))
	}
}

func TestMoveWithCascade_Unblock_MultiLevel(t *testing.T) {
	repo := newCascadeTestRepo()
	dep := ticket.AgenticDependency
	repo.addTicket(ticket.Ticket{ID: "A", Status: ticket.StatusInReview})
	repo.addTicket(ticket.Ticket{ID: "B", Status: ticket.StatusBlocked, Agentic: &dep})
	repo.addTicket(ticket.Ticket{ID: "C", Status: ticket.StatusBlocked})
	repo.relations = []ticket.Relation{
		{ID: "r-1", FromTicketID: "B", ToTicketID: "A", Type: ticket.RelationBlockedBy},
		{ID: "r-2", FromTicketID: "C", ToTicketID: "B", Type: ticket.RelationBlockedBy},
	}

	svc := newCascadeTestService(repo)
	_, err := svc.moveWithCascade(context.Background(), "A", botMoveCommand(ticket.StatusDone))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if repo.tickets["B"].Status != ticket.StatusToDo {
		t.Errorf("B.Status = %q, want TODO", repo.tickets["B"].Status)
	}
	if repo.tickets["C"].Status != ticket.StatusBlocked {
		t.Errorf("C.Status = %q, want BLOCKED", repo.tickets["C"].Status)
	}
}

func TestMoveWithCascade_DownstreamBlock_SingleDependent(t *testing.T) {
	repo := newCascadeTestRepo()
	repo.addTicket(ticket.Ticket{ID: "X", Status: ticket.StatusToDo})
	repo.addTicket(ticket.Ticket{ID: "Y", Status: ticket.StatusToDo})
	repo.relations = []ticket.Relation{
		{ID: "r-1", FromTicketID: "Y", ToTicketID: "X", Type: ticket.RelationBlockedBy},
	}

	svc := newCascadeTestService(repo)
	result, err := svc.moveWithCascade(context.Background(), "X", botMoveCommand(ticket.StatusBlocked))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if repo.tickets["Y"].Status != ticket.StatusBlocked {
		t.Errorf("Y.Status = %q, want BLOCKED", repo.tickets["Y"].Status)
	}
	if len(result.Moves) != 2 {
		t.Fatalf("Moves len = %d, want 2", len(result.Moves))
	}
}

func TestMoveWithCascade_DownstreamBlock_SkipsWhenOtherBlockerNotDone(t *testing.T) {
	repo := newCascadeTestRepo()
	repo.addTicket(ticket.Ticket{ID: "X", Status: ticket.StatusToDo})
	repo.addTicket(ticket.Ticket{ID: "Y", Status: ticket.StatusToDo})
	repo.addTicket(ticket.Ticket{ID: "Z", Status: ticket.StatusInProgress})
	repo.relations = []ticket.Relation{
		{ID: "r-1", FromTicketID: "Y", ToTicketID: "X", Type: ticket.RelationBlockedBy},
		{ID: "r-2", FromTicketID: "Y", ToTicketID: "Z", Type: ticket.RelationBlockedBy},
	}

	svc := newCascadeTestService(repo)
	_, err := svc.moveWithCascade(context.Background(), "X", botMoveCommand(ticket.StatusBlocked))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if repo.tickets["Y"].Status != ticket.StatusToDo {
		t.Errorf("Y.Status = %q, want TODO", repo.tickets["Y"].Status)
	}
}

func TestMoveWithCascade_DownstreamBlock_WhenOtherBlockersDone(t *testing.T) {
	repo := newCascadeTestRepo()
	repo.addTicket(ticket.Ticket{ID: "X", Status: ticket.StatusToDo})
	repo.addTicket(ticket.Ticket{ID: "Y", Status: ticket.StatusToDo})
	repo.addTicket(ticket.Ticket{ID: "Z", Status: ticket.StatusDone})
	repo.relations = []ticket.Relation{
		{ID: "r-1", FromTicketID: "Y", ToTicketID: "X", Type: ticket.RelationBlockedBy},
		{ID: "r-2", FromTicketID: "Y", ToTicketID: "Z", Type: ticket.RelationBlockedBy},
	}

	svc := newCascadeTestService(repo)
	_, err := svc.moveWithCascade(context.Background(), "X", botMoveCommand(ticket.StatusBlocked))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if repo.tickets["Y"].Status != ticket.StatusBlocked {
		t.Errorf("Y.Status = %q, want BLOCKED", repo.tickets["Y"].Status)
	}
}

func TestMoveWithCascade_DownstreamBlock_Chain(t *testing.T) {
	repo := newCascadeTestRepo()
	repo.addTicket(ticket.Ticket{ID: "X", Status: ticket.StatusToDo})
	repo.addTicket(ticket.Ticket{ID: "Y", Status: ticket.StatusToDo})
	repo.addTicket(ticket.Ticket{ID: "Z", Status: ticket.StatusToDo})
	repo.relations = []ticket.Relation{
		{ID: "r-1", FromTicketID: "Y", ToTicketID: "X", Type: ticket.RelationBlockedBy},
		{ID: "r-2", FromTicketID: "Z", ToTicketID: "Y", Type: ticket.RelationBlockedBy},
	}

	svc := newCascadeTestService(repo)
	_, err := svc.moveWithCascade(context.Background(), "X", botMoveCommand(ticket.StatusBlocked))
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

func TestMoveWithCascade_DownstreamBlock_PropagatesAgenticDependency(t *testing.T) {
	repo := newCascadeTestRepo()
	dep := ticket.AgenticDependency
	repo.addTicket(ticket.Ticket{ID: "X", Status: ticket.StatusToDo})
	repo.addTicket(ticket.Ticket{ID: "Y", Status: ticket.StatusToDo})
	repo.relations = []ticket.Relation{
		{ID: "r-1", FromTicketID: "Y", ToTicketID: "X", Type: ticket.RelationBlockedBy},
	}

	move := botMoveCommand(ticket.StatusBlocked)
	move.Agentic = &dep
	svc := newCascadeTestService(repo)
	if _, err := svc.moveWithCascade(context.Background(), "X", move); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if repo.tickets["X"].Agentic == nil || *repo.tickets["X"].Agentic != ticket.AgenticDependency {
		t.Fatalf("X agentic = %v", repo.tickets["X"].Agentic)
	}
	if repo.tickets["Y"].Agentic == nil || *repo.tickets["Y"].Agentic != ticket.AgenticDependency {
		t.Fatalf("Y agentic = %v, want DEPENDENCY", repo.tickets["Y"].Agentic)
	}
}

func TestMoveWithCascade_DownstreamBlock_DependencyUnblocksWhenBlockerDone(t *testing.T) {
	repo := newCascadeTestRepo()
	dep := ticket.AgenticDependency
	repo.addTicket(ticket.Ticket{ID: "X", Status: ticket.StatusInReview})
	repo.addTicket(ticket.Ticket{ID: "Y", Status: ticket.StatusBlocked, Agentic: &dep})
	repo.relations = []ticket.Relation{
		{ID: "r-1", FromTicketID: "Y", ToTicketID: "X", Type: ticket.RelationBlockedBy},
	}

	svc := newCascadeTestService(repo)
	if _, err := svc.moveWithCascade(context.Background(), "X", botMoveCommand(ticket.StatusDone)); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if repo.tickets["Y"].Status != ticket.StatusToDo {
		t.Errorf("Y.Status = %q, want TODO", repo.tickets["Y"].Status)
	}
}

func TestMoveWithCascade_ParentDone_LastChild(t *testing.T) {
	repo := newCascadeTestRepo()
	repo.addTicket(ticket.Ticket{ID: "P", Status: ticket.StatusInReview})
	repo.addTicket(ticket.Ticket{ID: "C1", Status: ticket.StatusDone})
	repo.addTicket(ticket.Ticket{ID: "C2", Status: ticket.StatusInReview})
	repo.relations = []ticket.Relation{
		{ID: "r-1", FromTicketID: "C1", ToTicketID: "P", Type: ticket.RelationChildOf},
		{ID: "r-2", FromTicketID: "C2", ToTicketID: "P", Type: ticket.RelationChildOf},
	}

	svc := newCascadeTestService(repo)
	result, err := svc.moveWithCascade(context.Background(), "C2", botMoveCommand(ticket.StatusDone))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if repo.tickets["P"].Status != ticket.StatusDone {
		t.Errorf("P.Status = %q, want DONE", repo.tickets["P"].Status)
	}
	if len(result.Moves) != 2 {
		t.Fatalf("Moves len = %d, want 2", len(result.Moves))
	}
}

func TestMoveWithCascade_ParentDone_NotLast(t *testing.T) {
	repo := newCascadeTestRepo()
	repo.addTicket(ticket.Ticket{ID: "P", Status: ticket.StatusInReview})
	repo.addTicket(ticket.Ticket{ID: "C1", Status: ticket.StatusInProgress})
	repo.addTicket(ticket.Ticket{ID: "C2", Status: ticket.StatusInReview})
	repo.relations = []ticket.Relation{
		{ID: "r-1", FromTicketID: "C1", ToTicketID: "P", Type: ticket.RelationChildOf},
		{ID: "r-2", FromTicketID: "C2", ToTicketID: "P", Type: ticket.RelationChildOf},
	}

	svc := newCascadeTestService(repo)
	result, err := svc.moveWithCascade(context.Background(), "C2", botMoveCommand(ticket.StatusDone))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if repo.tickets["P"].Status != ticket.StatusInReview {
		t.Errorf("P.Status = %q, want IN_REVIEW", repo.tickets["P"].Status)
	}
	if len(result.Moves) != 1 {
		t.Errorf("Moves len = %d, want 1", len(result.Moves))
	}
}

func TestMoveWithCascade_ParentDone_Recursive(t *testing.T) {
	repo := newCascadeTestRepo()
	repo.addTicket(ticket.Ticket{ID: "G", Status: ticket.StatusInReview})
	repo.addTicket(ticket.Ticket{ID: "P", Status: ticket.StatusInReview})
	repo.addTicket(ticket.Ticket{ID: "C", Status: ticket.StatusInReview})
	repo.relations = []ticket.Relation{
		{ID: "r-1", FromTicketID: "C", ToTicketID: "P", Type: ticket.RelationChildOf},
		{ID: "r-2", FromTicketID: "P", ToTicketID: "G", Type: ticket.RelationChildOf},
	}

	svc := newCascadeTestService(repo)
	result, err := svc.moveWithCascade(context.Background(), "C", botMoveCommand(ticket.StatusDone))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if repo.tickets["P"].Status != ticket.StatusDone {
		t.Errorf("P.Status = %q, want DONE", repo.tickets["P"].Status)
	}
	if repo.tickets["G"].Status != ticket.StatusDone {
		t.Errorf("G.Status = %q, want DONE", repo.tickets["G"].Status)
	}
	if len(result.Moves) != 3 {
		t.Errorf("Moves len = %d, want 3", len(result.Moves))
	}
}

func TestMoveWithCascade_NoCascades(t *testing.T) {
	repo := newCascadeTestRepo()
	repo.addTicket(ticket.Ticket{ID: "t-1", Status: ticket.StatusInReview})

	svc := newCascadeTestService(repo)
	result, err := svc.moveWithCascade(context.Background(), "t-1", botMoveCommand(ticket.StatusDone))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result.Moves) != 1 {
		t.Errorf("Moves len = %d, want 1", len(result.Moves))
	}
}

func TestMoveWithCascade_DepthLimit(t *testing.T) {
	repo := newCascadeTestRepo()
	const depth = 15
	ids := make([]string, depth+1)
	for i := range ids {
		ids[i] = fmt.Sprintf("t-%d", i)
		repo.addTicket(ticket.Ticket{ID: ids[i], Status: ticket.StatusInReview})
	}
	for i := 0; i < depth; i++ {
		repo.relations = append(repo.relations, ticket.Relation{
			ID:           fmt.Sprintf("r-%d", i),
			FromTicketID: ids[i],
			ToTicketID:   ids[i+1],
			Type:         ticket.RelationChildOf,
		})
	}

	svc := newCascadeTestService(repo)
	_, err := svc.moveWithCascade(context.Background(), ids[0], botMoveCommand(ticket.StatusDone))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for i := 0; i <= 10; i++ {
		if repo.tickets[ids[i]].Status != ticket.StatusDone {
			t.Errorf("%s.Status = %q, want DONE", ids[i], repo.tickets[ids[i]].Status)
		}
	}
	for i := 11; i <= depth; i++ {
		if repo.tickets[ids[i]].Status != ticket.StatusInReview {
			t.Errorf("%s.Status = %q, want IN_REVIEW", ids[i], repo.tickets[ids[i]].Status)
		}
	}
}

func (*cascadeTestRepo) DeleteThread(context.Context, string) error               { panic("unused") }
func (*cascadeTestRepo) UpdateThread(context.Context, ticket.Thread) error        { panic("unused") }
func (*cascadeTestRepo) AddThreadMember(context.Context, string, string) error    { panic("unused") }
func (*cascadeTestRepo) RemoveThreadMember(context.Context, string, string) error { panic("unused") }
func (*cascadeTestRepo) ListThreadMemberAccountIDs(context.Context, string) ([]string, error) {
	panic("unused")
}
func (*cascadeTestRepo) UpdateMessageContent(context.Context, string, string) error     { return nil }
func (*cascadeTestRepo) UpdateUserMessageContent(context.Context, string, string) error { return nil }
func (*cascadeTestRepo) DeleteUserMessage(context.Context, string) error                { return nil }
func (*cascadeTestRepo) PublishMessages(context.Context, []string, time.Time) error     { return nil }
