package apply

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	broadcastutil "naokiagents/service/core/application/library/broadcast"
	evalpayload "naokiagents/service/core/application/library/ticketeventappend/evaluated"
	"naokiagents/service/core/application/services/jobdispatch"
	ticketmove "naokiagents/service/core/application/services/ticketmove"
	ticketeventappend "naokiagents/service/core/application/services/tickets/ticketeventappend"
	"naokiagents/service/core/application/usecases/testutil"
	evallib "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsevaluation/library"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/ticketevent"
	"naokiagents/service/core/domain/tickettracker"
)

type fakeTickets struct {
	t        *ticket.Ticket
	updated  *ticket.Ticket
	err      error
	blockers []ticket.Relation
	byID     map[string]*ticket.Ticket
}

func (f *fakeTickets) GetByID(_ context.Context, id string) (*ticket.Ticket, error) {
	if f.err != nil {
		return nil, f.err
	}
	if f.byID != nil {
		if t := f.byID[id]; t != nil {
			cp := *t
			return &cp, nil
		}
	}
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

// Unused methods.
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
func (f *fakeTickets) ListBlockers(_ context.Context, ticketID string) ([]ticket.Relation, error) {
	if f.t != nil && f.t.ID == ticketID {
		return f.blockers, nil
	}
	return nil, nil
}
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

// fakeEvaluations records appended tkt_events rows, decoding the
// envelope payload back into ticket.Evaluation for test convenience.
type fakeEvaluations struct {
	testutil.TicketEventGetByIDNoop
	mu       sync.Mutex
	rows     []ticket.Evaluation
	events   []ticketevent.Event
	createID string
}

func (f *fakeEvaluations) Append(_ context.Context, e ticketevent.Event) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	id := f.createID
	if id == "" {
		id = "eval-1"
	}
	e.ID = id
	f.events = append(f.events, e)
	p, _ := evalpayload.DecodePayload(e.Payload)
	ev := ticket.Evaluation{
		TicketID:   e.TicketID,
		Verdict:    ticket.EvaluationVerdict(p.Verdict),
		Effort:     ticket.Effort(p.Effort),
		Confidence: p.Confidence,
		Source:     ticket.EvaluationSourceAutomated,
	}
	ev.ID = id
	f.rows = append(f.rows, ev)
	return id, nil
}

func (f *fakeEvaluations) LastByKind(context.Context, string, ticketevent.Kind) (*ticketevent.Event, error) {
	return nil, nil
}
func (f *fakeEvaluations) CountByKindSince(context.Context, string, ticketevent.Kind, time.Time) (int, error) {
	return 0, nil
}

type fakeQueue struct {
	mu       sync.Mutex
	enqueues []job.Job
}

func (q *fakeQueue) Enqueue(_ context.Context, j job.Job) (job.Job, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	j.ID = "queued-1"
	q.enqueues = append(q.enqueues, j)
	return j, nil
}
func (*fakeQueue) Claim(context.Context, string, []job.Kind) (job.Job, job.JobLog, error) {
	panic("unused")
}
func (*fakeQueue) ClaimCapped(context.Context, string, job.Kind, job.Caps) (job.Job, job.JobLog, error) {
	panic("unused")
}
func (*fakeQueue) Complete(context.Context, job.Lease, job.LogStatus, string, json.RawMessage) error {
	panic("unused")
}
func (*fakeQueue) Fail(context.Context, job.Lease, string, time.Time) error      { panic("unused") }
func (*fakeQueue) Cancel(context.Context, string) error                          { panic("unused") }
func (*fakeQueue) ListByKeys(context.Context, []string, bool) ([]job.Job, error) { return nil, nil }
func (*fakeQueue) GetByID(context.Context, string) (*job.Job, error)             { panic("unused") }
func (*fakeQueue) GetByIDs(context.Context, []string) (map[string]*job.Job, error) {
	return map[string]*job.Job{}, nil
}
func (*fakeQueue) Snooze(context.Context, job.Lease, string, time.Time) error { panic("unused") }
func (*fakeQueue) TouchActivityBatch(context.Context, []string) error         { return nil }

func seed(status ticket.Status) (*fakeTickets, *fakeEvaluations, *fakeQueue, *UseCase) {
	ft := &fakeTickets{t: &ticket.Ticket{ID: "t-1", TicketTrackerID: "tt-1", Status: status, Name: "n", Description: "d"}}
	fe := &fakeEvaluations{}
	fq := &fakeQueue{}
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, id string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: id, OrganizationID: "org-1"}, nil
		},
	}
	uc := NewUseCase(ft, trackers, ticketeventappend.NewService(fe, broadcastutil.NoopBroadcast), jobdispatch.New(fq, nil), broadcastutil.NoopBroadcast, fakeTicketMove{ft: ft}, Config{})
	return ft, fe, fq, uc
}

func cmd(effort ticket.Effort, verdict ticket.EvaluationVerdict, confidence int) Command {
	return Command{
		JobID: "job-X",
		Tickets: []evallib.TicketEvaluation{{
			TicketID: "t-1", Effort: effort, Verdict: verdict, Confidence: confidence,
			Summary: "do the thing", Reasoning: "because",
		}},
	}
}

func TestExecute_Execute_EnqueuesExecution(t *testing.T) {
	ft, fe, fq, uc := seed(ticket.StatusToDo)
	resp, err := uc.Execute(context.Background(), cmd(ticket.EffortModerate, ticket.VerdictExecute, 85))
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if ft.updated == nil || ft.updated.Effort == nil || *ft.updated.Effort != ticket.EffortModerate {
		t.Fatalf("ticket effort not updated: %+v", ft.updated)
	}
	if ft.updated.Confidence == nil || *ft.updated.Confidence != 85 {
		t.Fatalf("ticket confidence not updated")
	}
	if ft.updated.Status != ticket.StatusToDo {
		t.Errorf("status changed unexpectedly: %s", ft.updated.Status)
	}
	if ft.updated.Agentic == nil || *ft.updated.Agentic != ticket.AgenticEvaluated {
		t.Errorf("expected agentic EVALUATED, got %v", ft.updated.Agentic)
	}
	if len(fe.rows) != 1 || fe.rows[0].Verdict != ticket.VerdictExecute {
		t.Fatalf("evaluation row wrong: %+v", fe.rows)
	}
	if len(fq.enqueues) != 1 || fq.enqueues[0].Kind != job.KindExecution {
		t.Fatalf("expected one EXECUTION enqueue, got %+v", fq.enqueues)
	}
	var execPayload map[string]any
	if err := json.Unmarshal(fq.enqueues[0].Payload, &execPayload); err != nil {
		t.Fatalf("unmarshal execution payload: %v", err)
	}
	if execPayload["ticket_id"] != "t-1" {
		t.Fatalf("ticket_id = %v, want t-1", execPayload["ticket_id"])
	}
	if execPayload["evaluation_ref"] != "eval-1" {
		t.Fatalf("evaluation_ref = %v, want eval-1", execPayload["evaluation_ref"])
	}
	if _, ok := execPayload["tickets"]; ok {
		t.Fatal("execution payload must not use legacy tickets[] shape")
	}
	if len(resp.EnqueuedJobIDs) != 1 || resp.EnqueuedJobIDs[0] != "queued-1" {
		t.Errorf("response missing enqueued id: %+v", resp)
	}
}

func TestExecute_HeavyExecute_EnqueuesExecution(t *testing.T) {
	_, fe, fq, uc := seed(ticket.StatusToDo)
	if _, err := uc.Execute(context.Background(), cmd(ticket.EffortHeavy, ticket.VerdictExecute, 90)); err != nil {
		t.Fatal(err)
	}
	if fe.rows[0].Verdict != ticket.VerdictExecute {
		t.Fatalf("verdict = %s", fe.rows[0].Verdict)
	}
	if len(fq.enqueues) != 1 || fq.enqueues[0].Kind != job.KindExecution {
		t.Fatalf("HEAVY+EXECUTE must enqueue execution, got %+v", fq.enqueues)
	}
}

func TestExecute_Decompose_BlocksAndEnqueuesDecomposition(t *testing.T) {
	ft, fe, fq, uc := seed(ticket.StatusToDo)
	if _, err := uc.Execute(context.Background(), cmd(ticket.EffortModerate, ticket.VerdictDecompose, 90)); err != nil {
		t.Fatal(err)
	}
	if ft.updated.Status != ticket.StatusBlocked {
		t.Errorf("expected Blocked, got %s", ft.updated.Status)
	}
	if ft.updated.Agentic == nil || *ft.updated.Agentic != ticket.AgenticComplex {
		t.Errorf("expected agentic COMPLEX, got %v", ft.updated.Agentic)
	}
	if fe.rows[0].Verdict != ticket.VerdictDecompose {
		t.Errorf("verdict wrong: %s", fe.rows[0].Verdict)
	}
	if len(fq.enqueues) != 1 || fq.enqueues[0].Kind != job.KindDecomposition {
		t.Fatalf("expected DECOMPOSITION only (outbound via ticketmove), got %+v", fq.enqueues)
	}
	var decompPayload map[string]any
	if err := json.Unmarshal(fq.enqueues[0].Payload, &decompPayload); err != nil {
		t.Fatalf("unmarshal decomposition payload: %v", err)
	}
	if decompPayload["ticket_id"] != "t-1" {
		t.Fatalf("ticket_id = %v, want t-1", decompPayload["ticket_id"])
	}
	if decompPayload["evaluation_ref"] != "eval-1" {
		t.Fatalf("evaluation_ref = %v, want eval-1", decompPayload["evaluation_ref"])
	}
	if _, ok := decompPayload["tickets"]; ok {
		t.Fatal("decomposition payload must not use legacy tickets[] shape")
	}
}

func TestExecute_LowConfidence_AmbiguousBlocksNoEnqueue(t *testing.T) {
	ft, fe, fq, uc := seed(ticket.StatusToDo)
	if _, err := uc.Execute(context.Background(), cmd(ticket.EffortModerate, ticket.VerdictExecute, 30)); err != nil {
		t.Fatal(err)
	}
	if ft.updated.Status != ticket.StatusBlocked {
		t.Errorf("low confidence must block, got %s", ft.updated.Status)
	}
	if ft.updated.Agentic == nil || *ft.updated.Agentic != ticket.AgenticAmbiguous {
		t.Errorf("expected agentic AMBIGUOUS, got %v", ft.updated.Agentic)
	}
	if fe.rows[0].Verdict != ticket.VerdictAmbiguous {
		t.Errorf("verdict wrong: %s", fe.rows[0].Verdict)
	}
	if len(fq.enqueues) != 0 {
		t.Errorf("ambiguous must not enqueue from apply (outbound via ticketmove): %+v", fq.enqueues)
	}
}

func TestExecute_ExecuteVerdict_OpenBlocker_NoExecutionEnqueue(t *testing.T) {
	ft, fe, fq, uc := seed(ticket.StatusToDo)
	ft.blockers = []ticket.Relation{{FromTicketID: "t-1", ToTicketID: "blocker-1", Type: ticket.RelationBlockedBy}}
	ft.byID = map[string]*ticket.Ticket{
		"blocker-1": {ID: "blocker-1", Status: ticket.StatusToDo},
	}
	if _, err := uc.Execute(context.Background(), cmd(ticket.EffortModerate, ticket.VerdictExecute, 85)); err != nil {
		t.Fatal(err)
	}
	if fe.rows[0].Verdict != ticket.VerdictExecute {
		t.Errorf("verdict = %s, want EXECUTE", fe.rows[0].Verdict)
	}
	if len(fq.enqueues) != 0 {
		t.Errorf("open BLOCKED_BY must not enqueue execution: %+v", fq.enqueues)
	}
}

func TestExecute_ExecuteVerdict_KeepsDependencyBlocked_NoExecutionEnqueue(t *testing.T) {
	dep := ticket.AgenticDependency
	ft, fe, fq, uc := seed(ticket.StatusBlocked)
	ft.t.Agentic = &dep
	if _, err := uc.Execute(context.Background(), cmd(ticket.EffortModerate, ticket.VerdictExecute, 85)); err != nil {
		t.Fatal(err)
	}
	if ft.t.Status != ticket.StatusBlocked {
		t.Errorf("status = %s, want BLOCKED", ft.t.Status)
	}
	if ft.t.Agentic == nil || *ft.t.Agentic != ticket.AgenticDependency {
		t.Errorf("agentic = %v, want DEPENDENCY", ft.t.Agentic)
	}
	if fe.rows[0].Verdict != ticket.VerdictExecute {
		t.Errorf("verdict = %s, want EXECUTE", fe.rows[0].Verdict)
	}
	if len(fq.enqueues) != 0 {
		t.Errorf("dependency-blocked execute must not enqueue execution: %+v", fq.enqueues)
	}
}

func TestExecute_AmbiguousVerdict_KeepsDependencyBlocked(t *testing.T) {
	dep := ticket.AgenticDependency
	ft, fe, fq, uc := seed(ticket.StatusBlocked)
	ft.t.Agentic = &dep
	if _, err := uc.Execute(context.Background(), cmd(ticket.EffortModerate, ticket.VerdictExecute, 30)); err != nil {
		t.Fatal(err)
	}
	if ft.updated.Status != ticket.StatusBlocked {
		t.Errorf("status = %s, want BLOCKED", ft.updated.Status)
	}
	if ft.updated.Agentic == nil || *ft.updated.Agentic != ticket.AgenticDependency {
		t.Errorf("agentic = %v, want DEPENDENCY", ft.updated.Agentic)
	}
	if fe.rows[0].Verdict != ticket.VerdictAmbiguous {
		t.Errorf("verdict = %s, want AMBIGUOUS", fe.rows[0].Verdict)
	}
	if len(fq.enqueues) != 0 {
		t.Errorf("dependency-blocked ambiguous must not enqueue: %+v", fq.enqueues)
	}
}

func TestExecute_Unworkable_BlocksNoEnqueue(t *testing.T) {
	ft, fe, fq, uc := seed(ticket.StatusToDo)
	if _, err := uc.Execute(context.Background(), cmd(ticket.EffortModerate, ticket.VerdictUnworkable, 90)); err != nil {
		t.Fatal(err)
	}
	if ft.updated.Status != ticket.StatusBlocked {
		t.Errorf("expected Blocked, got %s", ft.updated.Status)
	}
	if ft.updated.Agentic == nil || *ft.updated.Agentic != ticket.AgenticUnworkable {
		t.Errorf("expected agentic UNWORKABLE, got %v", ft.updated.Agentic)
	}
	if fe.rows[0].Verdict != ticket.VerdictUnworkable {
		t.Errorf("verdict wrong: %s", fe.rows[0].Verdict)
	}
	if len(fq.enqueues) != 0 {
		t.Errorf("unworkable must not enqueue: %+v", fq.enqueues)
	}
}

func TestExecute_TicketNotFound(t *testing.T) {
	ft, _, _, uc := seed(ticket.StatusToDo)
	ft.t = nil
	_, err := uc.Execute(context.Background(), cmd(ticket.EffortModerate, ticket.VerdictExecute, 80))
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestExecute_NoTicketsInResult(t *testing.T) {
	_, _, _, uc := seed(ticket.StatusToDo)
	_, err := uc.Execute(context.Background(), Command{JobID: "j"})
	if err == nil {
		t.Fatal("expected error on empty result")
	}
}

func TestExecute_PropagatesGetError(t *testing.T) {
	ft, _, _, uc := seed(ticket.StatusToDo)
	ft.err = errors.New("db down")
	_, err := uc.Execute(context.Background(), cmd(ticket.EffortModerate, ticket.VerdictExecute, 80))
	if err == nil {
		t.Fatal("expected propagated error")
	}
}

func (*fakeTickets) DeleteThread(context.Context, string) error               { panic("unused") }
func (*fakeTickets) UpdateThread(context.Context, ticket.Thread) error        { panic("unused") }
func (*fakeTickets) AddThreadMember(context.Context, string, string) error    { panic("unused") }
func (*fakeTickets) RemoveThreadMember(context.Context, string, string) error { panic("unused") }
func (*fakeTickets) ListThreadMemberAccountIDs(context.Context, string) ([]string, error) {
	panic("unused")
}
