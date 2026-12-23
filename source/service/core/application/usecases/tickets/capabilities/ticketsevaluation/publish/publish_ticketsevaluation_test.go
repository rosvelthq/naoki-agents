package publish

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	broadcastutil "naokiagents/service/core/application/library/broadcast"
	evallib "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsevaluation/library"
	publishlib "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsevaluation/publish/library"
	"naokiagents/service/core/domain/ticket"
)

// fakeTickets implements the subset of output.TicketRepository this use
// case exercises; unused methods panic so any accidental dependency fails
// loudly in CI.
type fakeTickets struct {
	mu         sync.Mutex
	ticket     *ticket.Ticket
	threads    []ticket.Thread
	messages   map[string][]ticket.Message
	getErr     error
	listTErr   error
	listMErr   error
	createMsgs int
	createTs   int
}

func (f *fakeTickets) GetByID(_ context.Context, id string) (*ticket.Ticket, error) {
	if f.getErr != nil {
		return nil, f.getErr
	}
	if f.ticket == nil || f.ticket.ID != id {
		return nil, nil
	}
	return f.ticket, nil
}

func (f *fakeTickets) ListThreads(_ context.Context, ticketID string, _, _ int) ([]ticket.Thread, int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.listTErr != nil {
		return nil, 0, f.listTErr
	}
	var out []ticket.Thread
	for _, th := range f.threads {
		if th.TicketID == ticketID {
			out = append(out, th)
		}
	}
	return out, len(out), nil
}

func (f *fakeTickets) CreateThread(_ context.Context, t ticket.Thread) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.createTs++
	t.ID = "th-new"
	f.threads = append(f.threads, t)
	return t.ID, nil
}

func (f *fakeTickets) ListMessages(_ context.Context, threadID string, _, _ int) ([]ticket.Message, int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.listMErr != nil {
		return nil, 0, f.listMErr
	}
	msgs := f.messages[threadID]
	return msgs, len(msgs), nil
}
func (f *fakeTickets) CountByOrganization(context.Context, string) (int64, error) { return 0, nil }

func (f *fakeTickets) CreateMessage(_ context.Context, m ticket.Message) (string, time.Time, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.createMsgs++
	if f.messages == nil {
		f.messages = map[string][]ticket.Message{}
	}
	m.ID = "msg-new"
	f.messages[m.ThreadID] = append(f.messages[m.ThreadID], m)
	return m.ID, time.Time{}, nil
}
func (*fakeTickets) GetMessageByID(context.Context, string) (*ticket.Message, error) {
	return nil, nil
}
func (*fakeTickets) UpdateMessageContent(context.Context, string, string) error     { return nil }
func (*fakeTickets) UpdateUserMessageContent(context.Context, string, string) error { return nil }
func (*fakeTickets) DeleteUserMessage(context.Context, string) error                { return nil }
func (*fakeTickets) PublishMessages(context.Context, []string, time.Time) error     { return nil }

// Unused methods panic to catch accidental coupling.
func (f *fakeTickets) Create(context.Context, ticket.Ticket) (string, error) { panic("unused") }
func (f *fakeTickets) Update(context.Context, ticket.Ticket) error           { panic("unused") }
func (f *fakeTickets) Delete(context.Context, string) error                  { panic("unused") }
func (f *fakeTickets) ListByTracker(context.Context, string, int, int) ([]ticket.Ticket, int, error) {
	panic("unused")
}
func (f *fakeTickets) ListByProjectAndStatuses(context.Context, string, []ticket.Status) ([]ticket.Ticket, error) {
	panic("unused")
}

func (f *fakeTickets) ListByProjectAndKind(ctx context.Context, projectID string, kind ticket.Kind, offset, limit int) ([]ticket.Ticket, int, error) {
	return nil, 0, nil
}
func (f *fakeTickets) AddLabel(context.Context, string, string) error    { panic("unused") }
func (f *fakeTickets) RemoveLabel(context.Context, string, string) error { panic("unused") }
func (f *fakeTickets) ListLabels(context.Context, string, int, int) ([]ticket.Label, int, error) {
	panic("unused")
}
func (f *fakeTickets) AddRelation(context.Context, ticket.Relation) (string, error) {
	panic("unused")
}
func (f *fakeTickets) LinkChildren(context.Context, string, []string) error { panic("unused") }
func (f *fakeTickets) GetRelationByID(context.Context, string) (*ticket.Relation, error) {
	panic("unused")
}
func (f *fakeTickets) RemoveRelation(context.Context, string) error                  { panic("unused") }
func (f *fakeTickets) GetThreadByID(context.Context, string) (*ticket.Thread, error) { panic("unused") }
func (f *fakeTickets) ListRelations(context.Context, string, int, int) ([]ticket.Relation, int, error) {
	panic("unused")
}
func (f *fakeTickets) ListChildren(context.Context, string) ([]ticket.Relation, error) {
	panic("unused")
}
func (f *fakeTickets) ListBlockers(context.Context, string) ([]ticket.Relation, error) {
	panic("unused")
}
func (f *fakeTickets) ListBlockedBy(context.Context, string) ([]ticket.Relation, error) {
	panic("unused")
}

func seedFixture() (*fakeTickets, Command) {
	ft := &fakeTickets{
		ticket: &ticket.Ticket{ID: "tk-1", Name: "Make the thing"},
	}
	cmd := Command{
		JobID: "job-1", JobLogID: "log-1",
		RepoKeys: []string{"octocat/hello"},
		Tickets: []evallib.TicketEvaluation{{
			TicketID: "tk-1", Effort: ticket.EffortModerate, Verdict: ticket.VerdictExecute, Confidence: 85,
			Summary: "1. Do X",
		}},
	}
	return ft, cmd
}

func TestExecute_CreatesThreadAndMessage(t *testing.T) {
	ft, cmd := seedFixture()
	uc := NewUseCase(ft, broadcastutil.NoopBroadcast)
	if _, err := uc.Execute(context.Background(), cmd); err != nil {
		t.Fatalf("execute: %v", err)
	}
	if ft.createTs != 1 {
		t.Errorf("CreateThread calls = %d, want 1", ft.createTs)
	}
	if ft.createMsgs != 1 {
		t.Errorf("CreateMessage calls = %d, want 1", ft.createMsgs)
	}
	msg := ft.messages["th-new"][0]
	if msg.Author != ticket.AuthorAgent {
		t.Errorf("author = %v, want AuthorAgent", msg.Author)
	}
	if msg.AccountID != nil {
		t.Errorf("AccountID must be nil for bot posts; got %q", *msg.AccountID)
	}
	if !publishlib.HasMarkerForJob(msg.Message, "job-1") {
		t.Errorf("marker missing from body:\n%s", msg.Message)
	}
}

func TestExecute_Idempotent(t *testing.T) {
	ft, cmd := seedFixture()
	uc := NewUseCase(ft, broadcastutil.NoopBroadcast)

	if _, err := uc.Execute(context.Background(), cmd); err != nil {
		t.Fatalf("first execute: %v", err)
	}
	if _, err := uc.Execute(context.Background(), cmd); err != nil {
		t.Fatalf("second execute: %v", err)
	}
	if ft.createMsgs != 1 {
		t.Errorf("want exactly 1 message after duplicate publish, got %d", ft.createMsgs)
	}
	if ft.createTs != 1 {
		t.Errorf("want exactly 1 thread after duplicate publish, got %d", ft.createTs)
	}
}

func TestExecute_ReusesExistingSystemThread(t *testing.T) {
	ft, cmd := seedFixture()
	ft.threads = []ticket.Thread{{ID: "th-existing", TicketID: "tk-1", Type: ticket.ThreadSystem}}
	uc := NewUseCase(ft, broadcastutil.NoopBroadcast)

	if _, err := uc.Execute(context.Background(), cmd); err != nil {
		t.Fatalf("execute: %v", err)
	}
	if ft.createTs != 0 {
		t.Errorf("existing SYSTEM thread must be reused; CreateThread calls = %d", ft.createTs)
	}
	if len(ft.messages["th-existing"]) != 1 {
		t.Errorf("message not posted in existing thread: %+v", ft.messages)
	}
}

func TestExecute_MissingTicket(t *testing.T) {
	ft, cmd := seedFixture()
	ft.ticket = nil
	uc := NewUseCase(ft, broadcastutil.NoopBroadcast)
	_, err := uc.Execute(context.Background(), cmd)
	if err == nil {
		t.Fatal("expected error when ticket is gone")
	}
	if !strings.Contains(err.Error(), "not found") {
		t.Errorf("unexpected err: %v", err)
	}
}

func TestExecute_NoTicketsInResponse(t *testing.T) {
	ft, cmd := seedFixture()
	cmd.Tickets = nil
	uc := NewUseCase(ft, broadcastutil.NoopBroadcast)
	_, err := uc.Execute(context.Background(), cmd)
	if err == nil {
		t.Fatal("expected error when Tickets is empty")
	}
}

func TestExecute_GetByIDError(t *testing.T) {
	ft, cmd := seedFixture()
	ft.getErr = errors.New("boom")
	uc := NewUseCase(ft, broadcastutil.NoopBroadcast)
	if _, err := uc.Execute(context.Background(), cmd); err == nil {
		t.Error("expected error to bubble")
	}
}

func (*fakeTickets) DeleteThread(context.Context, string) error               { panic("unused") }
func (*fakeTickets) UpdateThread(context.Context, ticket.Thread) error        { panic("unused") }
func (*fakeTickets) AddThreadMember(context.Context, string, string) error    { panic("unused") }
func (*fakeTickets) RemoveThreadMember(context.Context, string, string) error { panic("unused") }
func (*fakeTickets) ListThreadMemberAccountIDs(context.Context, string) ([]string, error) {
	panic("unused")
}
