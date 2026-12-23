package apply

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	broadcastutil "naokiagents/service/core/application/library/broadcast"
	ticketmove "naokiagents/service/core/application/services/ticketmove"
	ticketeventappend "naokiagents/service/core/application/services/tickets/ticketeventappend"
	"naokiagents/service/core/application/usecases/testutil"
	codereviewlib "naokiagents/service/core/application/usecases/tickets/capabilities/codereview/library"
	"naokiagents/service/core/domain/codereview"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/ticketevent"
	"naokiagents/service/core/domain/tickettracker"
)

type fakeTickets struct {
	t       *ticket.Ticket
	updated *ticket.Ticket
}

func (f *fakeTickets) GetByID(_ context.Context, id string) (*ticket.Ticket, error) {
	if f.t == nil || f.t.ID != id {
		return nil, nil
	}
	cp := *f.t
	return &cp, nil
}

func (f *fakeTickets) Update(_ context.Context, t ticket.Ticket) error {
	cp := t
	f.t = &cp
	f.updated = &cp
	return nil
}

type fakeTicketMove struct {
	ft *fakeTickets
}

func (m fakeTicketMove) Move(_ context.Context, ticketID string, move ticket.MoveCommand) (*ticketmove.MoveResult, error) {
	t, err := m.ft.GetByID(context.Background(), ticketID)
	if err != nil {
		return nil, err
	}
	if t == nil {
		return nil, errors.New("ticket not found")
	}
	if _, err := t.ApplyMove(move); err != nil {
		return nil, err
	}
	if err := m.ft.Update(context.Background(), *t); err != nil {
		return nil, err
	}
	return &ticketmove.MoveResult{ID: t.ID, Status: string(t.Status), Substatus: t.Substatus}, nil
}

var _ ticketmove.TicketMoveService = fakeTicketMove{}

func (*fakeTickets) Create(context.Context, ticket.Ticket) (string, error) { panic("unused") }
func (*fakeTickets) Delete(context.Context, string) error                  { panic("unused") }
func (*fakeTickets) ListByTracker(context.Context, string, int, int) ([]ticket.Ticket, int, error) {
	panic("unused")
}
func (*fakeTickets) ListByProjectAndStatuses(context.Context, string, []ticket.Status) ([]ticket.Ticket, error) {
	panic("unused")
}
func (*fakeTickets) ListByProjectAndKind(ctx context.Context, projectID string, kind ticket.Kind, offset, limit int) ([]ticket.Ticket, int, error) {
	return nil, 0, nil
}

func (*fakeTickets) AddLabel(context.Context, string, string) error    { panic("unused") }
func (*fakeTickets) RemoveLabel(context.Context, string, string) error { panic("unused") }
func (*fakeTickets) ListLabels(context.Context, string, int, int) ([]ticket.Label, int, error) {
	panic("unused")
}
func (*fakeTickets) AddRelation(context.Context, ticket.Relation) (string, error) {
	panic("unused")
}
func (*fakeTickets) LinkChildren(context.Context, string, []string) error { panic("unused") }
func (*fakeTickets) GetRelationByID(context.Context, string) (*ticket.Relation, error) {
	panic("unused")
}
func (*fakeTickets) RemoveRelation(context.Context, string) error                  { panic("unused") }
func (*fakeTickets) GetThreadByID(context.Context, string) (*ticket.Thread, error) { panic("unused") }
func (*fakeTickets) ListRelations(context.Context, string, int, int) ([]ticket.Relation, int, error) {
	panic("unused")
}
func (*fakeTickets) ListChildren(context.Context, string) ([]ticket.Relation, error) { panic("unused") }
func (*fakeTickets) ListBlockers(context.Context, string) ([]ticket.Relation, error) { panic("unused") }
func (*fakeTickets) ListBlockedBy(context.Context, string) ([]ticket.Relation, error) {
	panic("unused")
}
func (*fakeTickets) CreateThread(context.Context, ticket.Thread) (string, error) { panic("unused") }
func (*fakeTickets) ListThreads(context.Context, string, int, int) ([]ticket.Thread, int, error) {
	panic("unused")
}
func (*fakeTickets) CreateMessage(context.Context, ticket.Message) (string, time.Time, error) {
	panic("unused")
}
func (*fakeTickets) GetMessageByID(context.Context, string) (*ticket.Message, error) {
	return nil, nil
}
func (*fakeTickets) UpdateMessageContent(context.Context, string, string) error     { return nil }
func (*fakeTickets) UpdateUserMessageContent(context.Context, string, string) error { return nil }
func (*fakeTickets) DeleteUserMessage(context.Context, string) error                { return nil }
func (*fakeTickets) PublishMessages(context.Context, []string, time.Time) error     { return nil }

func (*fakeTickets) ListMessages(context.Context, string, int, int) ([]ticket.Message, int, error) {
	panic("unused")
}
func (*fakeTickets) CountByOrganization(context.Context, string) (int64, error) { return 0, nil }

type fakeEvents struct {
	testutil.TicketEventGetByIDNoop
	mu     sync.Mutex
	events []ticketevent.Event
}

func (f *fakeEvents) Append(_ context.Context, e ticketevent.Event) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	id := "review-1"
	e.ID = id
	f.events = append(f.events, e)
	return id, nil
}

func (f *fakeEvents) LastByKind(context.Context, string, ticketevent.Kind) (*ticketevent.Event, error) {
	return nil, nil
}

func (f *fakeEvents) CountByKindSince(context.Context, string, ticketevent.Kind, time.Time) (int, error) {
	return 0, nil
}

func seed(status ticket.Status) (*fakeTickets, *fakeEvents, *UseCase) {
	ft := &fakeTickets{t: &ticket.Ticket{ID: "t-1", TicketTrackerID: "tt-1", Status: status}}
	fe := &fakeEvents{}
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, id string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: id}, nil
		},
	}
	uc := NewUseCase(ft, trackers, ticketeventappend.NewService(fe, broadcastutil.NoopBroadcast), broadcastutil.NoopBroadcast, fakeTicketMove{ft: ft})
	return ft, fe, uc
}

func applyCmd(verdict codereview.Verdict) Command {
	return Command{
		JobID: "job-1", TicketID: "t-1", AttemptID: "att-1",
		Verdict: verdict, Score: 80,
		Review: codereviewlib.ReviewOutput{Summary: "summary"},
	}
}

func TestExecute_Approve_StaysInReviewApproved(t *testing.T) {
	ft, fe, uc := seed(ticket.StatusInReview)
	resp, err := uc.Execute(context.Background(), applyCmd(codereview.VerdictApprove))
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if ft.updated == nil || ft.updated.Status != ticket.StatusInReview {
		t.Fatalf("status = %v, want IN_REVIEW", ft.updated)
	}
	if ft.updated.Agentic == nil || *ft.updated.Agentic != ticket.AgenticApproved {
		t.Fatalf("agentic = %v, want APPROVED", ft.updated.Agentic)
	}
	if len(fe.events) != 1 || fe.events[0].Kind != ticketevent.KindReviewed || fe.events[0].Status != ticketevent.StatusSucceeded {
		t.Fatalf("events = %+v", fe.events)
	}
	if resp.ReviewID != "review-1" || resp.EnqueuedJobID != "" {
		t.Fatalf("response = %+v", resp)
	}
}

func TestExecute_Reject_StaysInReviewRejected(t *testing.T) {
	ft, fe, uc := seed(ticket.StatusInReview)
	resp, err := uc.Execute(context.Background(), applyCmd(codereview.VerdictReject))
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if ft.updated == nil || ft.updated.Status != ticket.StatusInReview {
		t.Fatalf("status = %v, want IN_REVIEW", ft.updated)
	}
	if ft.updated.Agentic == nil || *ft.updated.Agentic != ticket.AgenticRejected {
		t.Fatalf("agentic = %v, want REJECTED", ft.updated.Agentic)
	}
	if len(fe.events) != 1 || fe.events[0].Kind != ticketevent.KindReviewed || fe.events[0].Status != ticketevent.StatusFailed {
		t.Fatalf("events = %+v", fe.events)
	}
	if resp.EnqueuedJobID != "" {
		t.Fatalf("response = %+v", resp)
	}
}

func (*fakeTickets) DeleteThread(context.Context, string) error               { panic("unused") }
func (*fakeTickets) UpdateThread(context.Context, ticket.Thread) error        { panic("unused") }
func (*fakeTickets) AddThreadMember(context.Context, string, string) error    { panic("unused") }
func (*fakeTickets) RemoveThreadMember(context.Context, string, string) error { panic("unused") }
func (*fakeTickets) ListThreadMemberAccountIDs(context.Context, string) ([]string, error) {
	panic("unused")
}
