package apply

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	broadcastutil "naokiagents/service/core/application/library/broadcast"
	execpayload "naokiagents/service/core/application/library/ticketeventappend/executed"
	ticketmove "naokiagents/service/core/application/services/ticketmove"
	ticketeventappend "naokiagents/service/core/application/services/tickets/ticketeventappend"
	"naokiagents/service/core/application/usecases/testutil"
	applib "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsexecution/apply/library"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/ticketevent"
	"naokiagents/service/core/domain/ticketexecution"
	"naokiagents/service/core/domain/tickettracker"
)

type fakeTickets struct {
	t       *ticket.Ticket
	updates []ticket.Ticket
	getErr  error
	updErr  error
}

func (f *fakeTickets) GetByID(_ context.Context, id string) (*ticket.Ticket, error) {
	if f.getErr != nil {
		return nil, f.getErr
	}
	if f.t == nil || f.t.ID != id {
		return nil, nil
	}
	cp := *f.t
	return &cp, nil
}
func (f *fakeTickets) Update(_ context.Context, t ticket.Ticket) error {
	if f.updErr != nil {
		return f.updErr
	}
	f.updates = append(f.updates, t)
	cp := t
	f.t = &cp
	return nil
}

// Unused TicketRepository methods.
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

// fakeExecutions records appended tkt_events EXECUTED rows and decodes
// them back into Attempt + outcomes for assertion convenience.
type fakeExecutions struct {
	mu           sync.Mutex
	updates      []ticketexecution.Attempt
	pullRequests []execpayload.PullRequestRef
	events       []ticketevent.Event
	updErr       error
}

func (f *fakeExecutions) Append(_ context.Context, e ticketevent.Event) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.updErr != nil {
		return "", f.updErr
	}
	p, _ := execpayload.DecodePayload(e.Payload)
	f.updates = append(f.updates, ticketexecution.Attempt{
		ID:       p.AttemptID,
		TicketID: e.TicketID,
		Status:   ticketexecution.Status(p.AttemptStatus),
	})
	f.pullRequests = append(f.pullRequests, p.PullRequests...)
	id := e.ID
	if id == "" {
		id = p.AttemptID
	}
	stored := e
	stored.ID = id
	f.events = append(f.events, stored)
	return id, nil
}

func (f *fakeExecutions) GetByID(context.Context, string) (*ticketevent.Event, error) {
	return nil, nil
}

func (f *fakeExecutions) FindExecutedByAttemptID(_ context.Context, ticketID, attemptID string) (*ticketevent.Event, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := len(f.events) - 1; i >= 0; i-- {
		ev := f.events[i]
		if ev.TicketID != ticketID || ev.Kind != ticketevent.KindExecuted {
			continue
		}
		id, err := execpayload.AttemptID(ev.Payload)
		if err != nil {
			continue
		}
		if id == attemptID {
			cp := ev
			return &cp, nil
		}
	}
	return nil, nil
}

func (f *fakeExecutions) LastByKind(_ context.Context, ticketID string, kind ticketevent.Kind) (*ticketevent.Event, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := len(f.events) - 1; i >= 0; i-- {
		ev := f.events[i]
		if ev.TicketID == ticketID && ev.Kind == kind {
			cp := ev
			return &cp, nil
		}
	}
	return nil, nil
}
func (f *fakeExecutions) CountByKindSince(context.Context, string, ticketevent.Kind, time.Time) (int, error) {
	return 0, nil
}

func (f *fakeExecutions) ListByTicket(_ context.Context, ticketID string, _, _ int) ([]ticketevent.Event, int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []ticketevent.Event
	for _, ev := range f.events {
		if ev.TicketID == ticketID {
			out = append(out, ev)
		}
	}
	return out, len(out), nil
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

func seed(status ticket.Status) (*fakeTickets, *fakeExecutions, *UseCase) {
	ft := &fakeTickets{t: &ticket.Ticket{ID: "t-1", TicketTrackerID: "tt-1", Status: status, Name: "n", Description: "d"}}
	fe := &fakeExecutions{}
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, id string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: id}, nil
		},
	}
	uc := NewUseCase(ft, trackers, fe, ticketeventappend.NewService(fe, broadcastutil.NoopBroadcast), broadcastutil.NoopBroadcast, fakeTicketMove{ft: ft})
	return ft, fe, uc
}

func attempt(status ticketexecution.Status, reason ticketexecution.StoppedReason) ticketexecution.Attempt {
	completed := time.Date(2026, 4, 30, 0, 0, 0, 0, time.UTC)
	return ticketexecution.Attempt{
		ID:             "att-1",
		TicketID:       "t-1",
		JobID:          "job-X",
		Status:         status,
		IterationCount: 3,
		TokensUsed:     1234,
		CostUSD:        0.42,
		StoppedReason:  reason,
		CompletedAt:    &completed,
	}
}

func cmd(att ticketexecution.Attempt) Command {
	return Command{
		JobID: "job-X", Attempt: att, FinalMessage: "all good",
	}
}

func recordCmd(att ticketexecution.Attempt) applib.RecordCommand {
	return applib.RecordCommand{
		JobID: "job-X", Attempt: att,
		FinalMessage: "all good",
		PullRequests: []execpayload.PullRequestRef{{
			RepoKey: "acme/repo",
			Number:  42,
			URL:     "https://github.com/acme/repo/pull/42",
		}},
	}
}

func TestExecute_Succeeded_TransitionsToReviewing(t *testing.T) {
	ft, fe, uc := seed(ticket.StatusToDo)
	att := attempt(ticketexecution.StatusSucceeded, ticketexecution.StoppedReasonDone)
	if _, err := uc.Execute(context.Background(), cmd(att)); err != nil {
		t.Fatalf("execute: %v", err)
	}
	if len(fe.updates) != 0 {
		t.Fatalf("Execute should not append events: %+v", fe.events)
	}
	if ft.t.Status != ticket.StatusInReview {
		t.Errorf("ticket status = %s, want Reviewing", ft.t.Status)
	}
	resp, err := uc.RecordExecutedEvent(context.Background(), recordCmd(att))
	if err != nil {
		t.Fatalf("record: %v", err)
	}
	if resp.EventID != "att-1" {
		t.Errorf("response = %+v", resp)
	}
	if len(fe.events) != 1 {
		t.Fatalf("events = %d, want 1", len(fe.events))
	}
}

func TestExecute_Succeeded_FromDoing_DirectTransition(t *testing.T) {
	ft, _, uc := seed(ticket.StatusInProgress)
	att := attempt(ticketexecution.StatusSucceeded, ticketexecution.StoppedReasonDone)
	if _, err := uc.Execute(context.Background(), cmd(att)); err != nil {
		t.Fatal(err)
	}
	if ft.t.Status != ticket.StatusInReview {
		t.Errorf("status = %s, want Reviewing", ft.t.Status)
	}
}

func TestExecute_GaveUp_BlocksTicket(t *testing.T) {
	ft, _, uc := seed(ticket.StatusToDo)
	att := attempt(ticketexecution.StatusGaveUp, ticketexecution.StoppedReasonGaveUp)
	if _, err := uc.Execute(context.Background(), cmd(att)); err != nil {
		t.Fatal(err)
	}
	if ft.t.Status != ticket.StatusBlocked {
		t.Errorf("status = %s, want Blocked", ft.t.Status)
	}
	if ft.t.Agentic == nil || *ft.t.Agentic != ticket.AgenticUnworkable {
		t.Errorf("expected agentic UNWORKABLE, got %v", ft.t.Agentic)
	}
}

func TestExecute_Failed_ReturnsTodo(t *testing.T) {
	ft, _, uc := seed(ticket.StatusInProgress)
	att := attempt(ticketexecution.StatusFailed, ticketexecution.StoppedReasonProviderError)
	if _, err := uc.Execute(context.Background(), cmd(att)); err != nil {
		t.Fatal(err)
	}
	if ft.t.Status != ticket.StatusToDo {
		t.Errorf("status = %s, want Todo", ft.t.Status)
	}
	if ft.t.Agentic == nil || *ft.t.Agentic != ticket.AgenticReturned {
		t.Errorf("expected agentic RETURNED, got %v", ft.t.Agentic)
	}
}

func TestExecute_Failed_FromInReview_TransitionsToTodo(t *testing.T) {
	ft, _, uc := seed(ticket.StatusInReview)
	att := attempt(ticketexecution.StatusFailed, ticketexecution.StoppedReasonProviderError)
	if _, err := uc.Execute(context.Background(), cmd(att)); err != nil {
		t.Fatal(err)
	}
	if ft.t.Status != ticket.StatusToDo {
		t.Errorf("status = %s, want Todo", ft.t.Status)
	}
	if ft.t.Agentic == nil || *ft.t.Agentic != ticket.AgenticReturned {
		t.Errorf("expected agentic RETURNED, got %v", ft.t.Agentic)
	}
}

func TestExecute_RequiresMoveSvc(t *testing.T) {
	ft, fe, _ := seed(ticket.StatusToDo)
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, id string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: id}, nil
		},
	}
	uc := NewUseCase(ft, trackers, fe, ticketeventappend.NewService(fe, broadcastutil.NoopBroadcast), broadcastutil.NoopBroadcast, nil)
	att := attempt(ticketexecution.StatusSucceeded, ticketexecution.StoppedReasonDone)
	_, err := uc.Execute(context.Background(), cmd(att))
	if err == nil || !strings.Contains(err.Error(), "TicketMoveService is required") {
		t.Fatalf("err = %v, want moveSvc required", err)
	}
}

func TestExecute_Aborted_ReturnsTodo(t *testing.T) {
	ft, _, uc := seed(ticket.StatusInProgress)
	att := attempt(ticketexecution.StatusAborted, ticketexecution.StoppedReasonCancelled)
	if _, err := uc.Execute(context.Background(), cmd(att)); err != nil {
		t.Fatal(err)
	}
	if ft.t.Status != ticket.StatusToDo {
		t.Errorf("status = %s, want Todo", ft.t.Status)
	}
}

func TestExecute_ReplayMoveNoOp(t *testing.T) {
	ft, _, uc := seed(ticket.StatusInProgress)
	att := attempt(ticketexecution.StatusSucceeded, ticketexecution.StoppedReasonDone)
	if _, err := uc.Execute(context.Background(), cmd(att)); err != nil {
		t.Fatal(err)
	}
	if _, err := uc.Execute(context.Background(), cmd(att)); err != nil {
		t.Fatalf("replay: %v", err)
	}
	if ft.t.Status != ticket.StatusInReview {
		t.Errorf("status drifted on replay: %s", ft.t.Status)
	}
	if len(ft.updates) != 1 {
		t.Errorf("ticket Update called %d times on replay, want 1", len(ft.updates))
	}
}

func TestRecordExecutedEvent_Idempotent_SecondCallNoOp(t *testing.T) {
	_, fe, uc := seed(ticket.StatusInReview)
	att := attempt(ticketexecution.StatusSucceeded, ticketexecution.StoppedReasonDone)
	rc := recordCmd(att)
	if _, err := uc.RecordExecutedEvent(context.Background(), rc); err != nil {
		t.Fatal(err)
	}
	if _, err := uc.RecordExecutedEvent(context.Background(), rc); err != nil {
		t.Fatalf("replay: %v", err)
	}
	if len(fe.events) != 1 {
		t.Errorf("events appended %d times on replay, want 1", len(fe.events))
	}
}

func TestExecute_RejectsMissingAttemptID(t *testing.T) {
	_, _, uc := seed(ticket.StatusToDo)
	att := attempt(ticketexecution.StatusSucceeded, ticketexecution.StoppedReasonDone)
	att.ID = ""
	if _, err := uc.Execute(context.Background(), cmd(att)); err == nil {
		t.Fatal("expected error for empty attempt ID")
	}
}

func TestExecute_RejectsNonTerminalStatus(t *testing.T) {
	_, _, uc := seed(ticket.StatusToDo)
	att := attempt(ticketexecution.StatusRunning, "")
	if _, err := uc.Execute(context.Background(), cmd(att)); err == nil {
		t.Fatal("expected error on non-terminal status")
	}
}

func TestExecute_RejectsMissingIDs(t *testing.T) {
	_, _, uc := seed(ticket.StatusToDo)
	att := attempt(ticketexecution.StatusSucceeded, ticketexecution.StoppedReasonDone)
	att.TicketID = ""
	if _, err := uc.Execute(context.Background(), cmd(att)); err == nil {
		t.Fatal("expected error for empty ticket ID")
	}
}

func TestExecute_GetTicketError_Propagates(t *testing.T) {
	ft, _, uc := seed(ticket.StatusToDo)
	ft.getErr = errors.New("db down")
	att := attempt(ticketexecution.StatusSucceeded, ticketexecution.StoppedReasonDone)
	if _, err := uc.Execute(context.Background(), cmd(att)); err == nil {
		t.Fatal("expected propagated get error")
	}
}

func TestExecute_BlockedDependency_KeepsBlocked(t *testing.T) {
	ft, _, uc := seed(ticket.StatusBlocked)
	att := attempt(ticketexecution.StatusFailed, ticketexecution.StoppedReasonBlockedDependency)
	if _, err := uc.Execute(context.Background(), cmd(att)); err != nil {
		t.Fatal(err)
	}
	if ft.t.Status != ticket.StatusBlocked {
		t.Fatalf("status = %s, want BLOCKED", ft.t.Status)
	}
}

func (*fakeTickets) DeleteThread(context.Context, string) error               { panic("unused") }
func (*fakeTickets) UpdateThread(context.Context, ticket.Thread) error        { panic("unused") }
func (*fakeTickets) AddThreadMember(context.Context, string, string) error    { panic("unused") }
func (*fakeTickets) RemoveThreadMember(context.Context, string, string) error { panic("unused") }
func (*fakeTickets) ListThreadMemberAccountIDs(context.Context, string) ([]string, error) {
	panic("unused")
}
