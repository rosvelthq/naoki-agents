package apply

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	broadcastutil "naokiagents/service/core/application/library/broadcast"
	"naokiagents/service/core/application/services/jobdispatch"
	ticketeventappend "naokiagents/service/core/application/services/ticketeventappend"
	ticketmove "naokiagents/service/core/application/services/ticketmove"
	"naokiagents/service/core/application/usecases/testutil"
	codereviewlib "naokiagents/service/core/application/usecases/tickets/capabilities/codereview/library"
	"naokiagents/service/core/domain/codereview"
	"naokiagents/service/core/domain/job"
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

func (m fakeTicketMove) Move(_ context.Context, _, ticketID string, move ticket.MoveCommand) (*ticketmove.MoveResult, error) {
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
func (*fakeTickets) ListMessages(context.Context, string, int, int) ([]ticket.Message, int, error) {
	panic("unused")
}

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

type fakeQueue struct {
	mu       sync.Mutex
	enqueues []job.Job
}

func (q *fakeQueue) Enqueue(_ context.Context, j job.Job) (job.Job, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	j.ID = "exec-retry-1"
	q.enqueues = append(q.enqueues, j)
	return j, nil
}

func (*fakeQueue) Claim(context.Context, string, []job.Kind) (job.Job, job.JobLog, error) {
	panic("unused")
}
func (*fakeQueue) Complete(context.Context, string, job.LogStatus, string, json.RawMessage) error {
	panic("unused")
}
func (*fakeQueue) Fail(context.Context, string, string, time.Time) error     { panic("unused") }
func (*fakeQueue) Cancel(context.Context, string) error                      { panic("unused") }
func (*fakeQueue) ListByTicketID(context.Context, string) ([]job.Job, error) { return nil, nil }
func (*fakeQueue) GetByID(context.Context, string) (*job.Job, error)         { panic("unused") }
func (*fakeQueue) GetByIDs(context.Context, []string) (map[string]*job.Job, error) {
	return map[string]*job.Job{}, nil
}
func (*fakeQueue) Snooze(context.Context, string, string, time.Time) error   { panic("unused") }
func (*fakeQueue) TouchActivityBatch(context.Context, []string) error          { return nil }

func seed(status ticket.Status) (*fakeTickets, *fakeEvents, *fakeQueue, *UseCase) {
	ft := &fakeTickets{t: &ticket.Ticket{ID: "t-1", TicketTrackerID: "tt-1", Status: status}}
	fe := &fakeEvents{}
	fq := &fakeQueue{}
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, id string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: id, OrganizationID: "org-1"}, nil
		},
	}
	uc := NewUseCase(ft, trackers, ticketeventappend.New(fe, broadcastutil.NoopBroadcast), jobdispatch.New(fq), broadcastutil.NoopBroadcast, fakeTicketMove{ft: ft})
	return ft, fe, fq, uc
}

func applyCmd(verdict codereview.Verdict) Command {
	return Command{
		JobID: "job-1", TicketID: "t-1", AttemptID: "att-1",
		Verdict: verdict, Score: 80,
		Review: codereviewlib.ReviewOutput{Summary: "summary"},
	}
}

func TestExecute_Approve_MovesToDone(t *testing.T) {
	ft, fe, fq, uc := seed(ticket.StatusInReview)
	resp, err := uc.Execute(context.Background(), applyCmd(codereview.VerdictApprove))
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if ft.updated == nil || ft.updated.Status != ticket.StatusDone {
		t.Fatalf("status = %v, want DONE", ft.updated)
	}
	if ft.updated.Agentic == nil || *ft.updated.Agentic != ticket.AgenticAutomatic {
		t.Fatalf("agentic = %v, want AUTOMATIC", ft.updated.Agentic)
	}
	if len(fe.events) != 1 || fe.events[0].Kind != ticketevent.KindReviewed || fe.events[0].Status != ticketevent.StatusSucceeded {
		t.Fatalf("events = %+v", fe.events)
	}
	if len(fq.enqueues) != 0 {
		t.Fatalf("unexpected enqueue: %+v", fq.enqueues)
	}
	if resp.ReviewID != "review-1" || resp.EnqueuedJobID != "" {
		t.Fatalf("response = %+v", resp)
	}
}

func TestExecute_Reject_EnqueuesExecution(t *testing.T) {
	ft, fe, fq, uc := seed(ticket.StatusInReview)
	resp, err := uc.Execute(context.Background(), applyCmd(codereview.VerdictReject))
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if ft.updated == nil || ft.updated.Status != ticket.StatusInProgress {
		t.Fatalf("status = %v, want IN_PROGRESS", ft.updated)
	}
	if ft.updated.Agentic != nil {
		t.Fatalf("agentic = %v, want nil on reject", ft.updated.Agentic)
	}
	if len(fe.events) != 1 || fe.events[0].Kind != ticketevent.KindReviewed || fe.events[0].Status != ticketevent.StatusFailed {
		t.Fatalf("events = %+v", fe.events)
	}
	if len(fq.enqueues) != 1 || fq.enqueues[0].Kind != job.KindExecution {
		t.Fatalf("enqueues = %+v", fq.enqueues)
	}
	if fq.enqueues[0].Idempotency != "ticket:t-1:code_review_retry:att-1" {
		t.Fatalf("idempotency = %q", fq.enqueues[0].Idempotency)
	}
	var payload map[string]any
	if err := json.Unmarshal(fq.enqueues[0].Payload, &payload); err != nil {
		t.Fatal(err)
	}
	if payload["ticket_id"] != "t-1" {
		t.Fatalf("ticket_id = %v", payload["ticket_id"])
	}
	if _, ok := payload["tickets"]; ok {
		t.Fatal("payload must not use legacy tickets[] shape")
	}
	if resp.EnqueuedJobID != "exec-retry-1" {
		t.Fatalf("response = %+v", resp)
	}
}
