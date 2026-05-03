package apply

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	processexecution "naokiagents/service/core/application/usecases/tickets/execution/process"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/ticketexecution"
)

type fakeTickets struct {
	t        *ticket.Ticket
	updates  []ticket.Ticket
	getErr   error
	updErr   error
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
func (*fakeTickets) AddLabel(context.Context, string, string) error    { panic("unused") }
func (*fakeTickets) RemoveLabel(context.Context, string, string) error { panic("unused") }
func (*fakeTickets) ListLabels(context.Context, string, int, int) ([]ticket.Label, int, error) {
	panic("unused")
}
func (*fakeTickets) AddRelation(context.Context, ticket.Relation) (string, error) {
	panic("unused")
}
func (*fakeTickets) LinkChildren(context.Context, string, []string) error { panic("unused") }
func (*fakeTickets) RemoveRelation(context.Context, string) error         { panic("unused") }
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
func (*fakeTickets) CreateMessage(context.Context, ticket.Message) (string, error) {
	panic("unused")
}
func (*fakeTickets) ListMessages(context.Context, string, int, int) ([]ticket.Message, int, error) {
	panic("unused")
}

type fakeExecutions struct {
	mu       sync.Mutex
	updates  []ticketexecution.Attempt
	outcomes []ticketexecution.WorkspaceOutcome
	updErr   error
}

func (f *fakeExecutions) Create(context.Context, ticketexecution.Attempt) (string, error) {
	panic("unused")
}
func (f *fakeExecutions) Update(_ context.Context, a ticketexecution.Attempt) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.updErr != nil {
		return f.updErr
	}
	f.updates = append(f.updates, a)
	return nil
}
func (*fakeExecutions) GetLatestForTicket(context.Context, string) (*ticketexecution.Attempt, error) {
	panic("unused")
}
func (*fakeExecutions) ListRunningStartedBefore(context.Context, time.Time) ([]ticketexecution.Attempt, error) {
	panic("unused")
}
func (f *fakeExecutions) InsertWorkspaceOutcome(_ context.Context, o ticketexecution.WorkspaceOutcome) (string, error) {
	f.outcomes = append(f.outcomes, o)
	return fmt.Sprintf("ow-%d", len(f.outcomes)), nil
}
func (*fakeExecutions) UpdateWorkspaceOutcomePR(context.Context, string, int) error {
	panic("unused")
}
func (*fakeExecutions) ListWorkspaceOutcomes(context.Context, string) ([]ticketexecution.WorkspaceOutcome, error) {
	panic("unused")
}

type fakeQueue struct {
	mu       sync.Mutex
	enqueues []job.Job
	enqErr   error
}

func (q *fakeQueue) Enqueue(_ context.Context, j job.Job) (job.Job, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.enqErr != nil {
		return job.Job{}, q.enqErr
	}
	j.ID = "queued-1"
	q.enqueues = append(q.enqueues, j)
	return j, nil
}
func (*fakeQueue) Claim(context.Context, string, []job.Kind) (job.Job, error) { panic("unused") }
func (*fakeQueue) Complete(context.Context, string, job.Status, string) error {
	panic("unused")
}
func (*fakeQueue) Fail(context.Context, string, string) error                { panic("unused") }
func (*fakeQueue) Cancel(context.Context, string) error                      { panic("unused") }
func (*fakeQueue) ListByTicketID(context.Context, string) ([]job.Job, error) { return nil, nil }
func (*fakeQueue) GetByID(context.Context, string) (*job.Job, error)          { panic("unused") }
func (*fakeQueue) Redrive(context.Context, string, bool, bool) error          { panic("unused") }
func (*fakeQueue) ListRedriveable(context.Context, int) ([]string, error)     { panic("unused") }

func seed(status ticket.Status, cfg Config) (*fakeTickets, *fakeExecutions, *fakeQueue, *UseCase) {
	ft := &fakeTickets{t: &ticket.Ticket{ID: "t-1", TicketTrackerID: "tt-1", Status: status, Name: "n", Description: "d"}}
	fe := &fakeExecutions{}
	fq := &fakeQueue{}
	uc := NewUseCase(ft, fe, fq, cfg)
	return ft, fe, fq, uc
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

func outcome() ticketexecution.WorkspaceOutcome {
	return ticketexecution.WorkspaceOutcome{
		AttemptID:    "att-1",
		RepositoryID: "repo-1",
		BranchName:   "naoki/exec/t-1/1",
		BaseSHA:      "deadbeef",
		HeadSHA:      "cafebabe",
		Diff:         "diff --git a/x b/x\n",
	}
}

func cmd(att ticketexecution.Attempt) Command {
	return Command{JobID: "job-X", Result: processexecution.Result{
		JobID: "job-X", Attempt: att,
		Outcomes:      []ticketexecution.WorkspaceOutcome{outcome()},
		PublishRoutes: []processexecution.WorkspacePublishRoute{{RepoKey: "acme/repo", BaseBranch: "main", InstallationID: "inst-1"}},
		FinalMessage:  "all good",
	}}
}

func TestExecute_Succeeded_TransitionsThroughDoingAndEnqueuesCodeReview(t *testing.T) {
	ft, fe, fq, uc := seed(ticket.StatusTodo, Config{EnqueueCodeReview: true})
	att := attempt(ticketexecution.StatusSucceeded, ticketexecution.StoppedReasonDone)
	resp, err := uc.Execute(context.Background(), cmd(att))
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if len(fe.updates) != 1 || fe.updates[0].ID != "att-1" {
		t.Fatalf("execution row not updated: %+v", fe.updates)
	}
	if ft.t.Status != ticket.StatusReviewing {
		t.Errorf("ticket status = %s, want Reviewing", ft.t.Status)
	}
	if len(fq.enqueues) != 1 || fq.enqueues[0].Kind != job.KindCodeReview {
		t.Fatalf("expected one CODE_REVIEW enqueue, got %+v", fq.enqueues)
	}
	var p codeReviewPayload
	if err := json.Unmarshal(fq.enqueues[0].Payload, &p); err != nil {
		t.Fatalf("payload: %v", err)
	}
	if p.TicketID != "t-1" || p.AttemptID != "att-1" {
		t.Errorf("payload wrong: %+v", p)
	}
	if resp.AttemptID != "att-1" || resp.EnqueuedJobID != "queued-1" {
		t.Errorf("response = %+v", resp)
	}
}

func TestExecute_Succeeded_FromDoing_DirectTransition(t *testing.T) {
	ft, _, _, uc := seed(ticket.StatusDoing, Config{})
	att := attempt(ticketexecution.StatusSucceeded, ticketexecution.StoppedReasonDone)
	if _, err := uc.Execute(context.Background(), cmd(att)); err != nil {
		t.Fatal(err)
	}
	if ft.t.Status != ticket.StatusReviewing {
		t.Errorf("status = %s, want Reviewing", ft.t.Status)
	}
}

func TestExecute_Succeeded_CodeReviewFlagOff_NoEnqueue(t *testing.T) {
	_, _, fq, uc := seed(ticket.StatusTodo, Config{EnqueueCodeReview: false})
	att := attempt(ticketexecution.StatusSucceeded, ticketexecution.StoppedReasonDone)
	if _, err := uc.Execute(context.Background(), cmd(att)); err != nil {
		t.Fatal(err)
	}
	if len(fq.enqueues) != 0 {
		t.Errorf("expected no enqueue with flag off, got %+v", fq.enqueues)
	}
}

func TestExecute_GaveUp_BlocksNoEnqueue(t *testing.T) {
	ft, _, fq, uc := seed(ticket.StatusTodo, Config{EnqueueCodeReview: true})
	att := attempt(ticketexecution.StatusGaveUp, ticketexecution.StoppedReasonGaveUp)
	if _, err := uc.Execute(context.Background(), cmd(att)); err != nil {
		t.Fatal(err)
	}
	if ft.t.Status != ticket.StatusBlocked {
		t.Errorf("status = %s, want Blocked", ft.t.Status)
	}
	if len(fq.enqueues) != 0 {
		t.Errorf("GaveUp must not enqueue CODE_REVIEW: %+v", fq.enqueues)
	}
}

func TestExecute_Failed_Blocks(t *testing.T) {
	ft, _, _, uc := seed(ticket.StatusTodo, Config{})
	att := attempt(ticketexecution.StatusFailed, ticketexecution.StoppedReasonProviderError)
	if _, err := uc.Execute(context.Background(), cmd(att)); err != nil {
		t.Fatal(err)
	}
	if ft.t.Status != ticket.StatusBlocked {
		t.Errorf("status = %s, want Blocked", ft.t.Status)
	}
}

func TestExecute_Aborted_Blocks(t *testing.T) {
	ft, _, _, uc := seed(ticket.StatusDoing, Config{})
	att := attempt(ticketexecution.StatusAborted, ticketexecution.StoppedReasonCancelled)
	if _, err := uc.Execute(context.Background(), cmd(att)); err != nil {
		t.Fatal(err)
	}
	if ft.t.Status != ticket.StatusBlocked {
		t.Errorf("status = %s, want Blocked", ft.t.Status)
	}
}

func TestExecute_Idempotent_SecondCallNoOp(t *testing.T) {
	ft, fe, fq, uc := seed(ticket.StatusTodo, Config{EnqueueCodeReview: true})
	att := attempt(ticketexecution.StatusSucceeded, ticketexecution.StoppedReasonDone)
	if _, err := uc.Execute(context.Background(), cmd(att)); err != nil {
		t.Fatal(err)
	}
	// Replay: ticket is now Reviewing, so the per-verdict target matches
	// current status — TransitionTo is a no-op and Update isn't called
	// again. Update on the attempt row is the only repeated write
	// (idempotent on ID).
	if _, err := uc.Execute(context.Background(), cmd(att)); err != nil {
		t.Fatalf("replay: %v", err)
	}
	if ft.t.Status != ticket.StatusReviewing {
		t.Errorf("status drifted on replay: %s", ft.t.Status)
	}
	if len(ft.updates) != 1 {
		t.Errorf("ticket Update called %d times on replay, want 1", len(ft.updates))
	}
	if len(fe.updates) != 2 {
		t.Errorf("execution Update called %d times, want 2 (idempotent)", len(fe.updates))
	}
	// CODE_REVIEW idempotency relies on the queue's idempotency key
	// dedupe — out of scope for this fake (we asserted the key is set).
	if fq.enqueues[0].IdempotencyKey != "ticket:t-1:code_review" {
		t.Errorf("idempotency key wrong: %q", fq.enqueues[0].IdempotencyKey)
	}
}

func TestExecute_QueueFailurePropagates(t *testing.T) {
	_, _, fq, uc := seed(ticket.StatusTodo, Config{EnqueueCodeReview: true})
	fq.enqErr = errors.New("queue down")
	att := attempt(ticketexecution.StatusSucceeded, ticketexecution.StoppedReasonDone)
	if _, err := uc.Execute(context.Background(), cmd(att)); err == nil {
		t.Fatal("expected propagated queue error")
	}
}

func TestExecute_RejectsNonTerminalStatus(t *testing.T) {
	_, _, _, uc := seed(ticket.StatusTodo, Config{})
	att := attempt(ticketexecution.StatusRunning, "")
	if _, err := uc.Execute(context.Background(), cmd(att)); err == nil {
		t.Fatal("expected error on non-terminal status")
	}
}

func TestExecute_RejectsMissingIDs(t *testing.T) {
	_, _, _, uc := seed(ticket.StatusTodo, Config{})
	att := attempt(ticketexecution.StatusSucceeded, ticketexecution.StoppedReasonDone)
	att.ID = ""
	if _, err := uc.Execute(context.Background(), cmd(att)); err == nil {
		t.Fatal("expected error for empty attempt ID")
	}
	att = attempt(ticketexecution.StatusSucceeded, ticketexecution.StoppedReasonDone)
	att.TicketID = ""
	if _, err := uc.Execute(context.Background(), cmd(att)); err == nil {
		t.Fatal("expected error for empty ticket ID")
	}
}

func TestExecute_TicketNotFound(t *testing.T) {
	ft, _, _, uc := seed(ticket.StatusTodo, Config{})
	ft.t = nil
	att := attempt(ticketexecution.StatusSucceeded, ticketexecution.StoppedReasonDone)
	if _, err := uc.Execute(context.Background(), cmd(att)); err == nil {
		t.Fatal("expected error when ticket missing")
	}
}

func TestExecute_OutcomesLandInChildTable(t *testing.T) {
	_, fe, _, uc := seed(ticket.StatusTodo, Config{})
	att := attempt(ticketexecution.StatusSucceeded, ticketexecution.StoppedReasonDone)
	if _, err := uc.Execute(context.Background(), cmd(att)); err != nil {
		t.Fatalf("execute: %v", err)
	}
	if len(fe.outcomes) != 1 {
		t.Fatalf("InsertWorkspaceOutcome calls = %d, want 1", len(fe.outcomes))
	}
	o := fe.outcomes[0]
	if o.AttemptID != "att-1" {
		t.Errorf("outcome.AttemptID = %q, want att-1", o.AttemptID)
	}
	if o.RepositoryID != "repo-1" {
		t.Errorf("outcome.RepositoryID = %q, want repo-1", o.RepositoryID)
	}
	if o.BranchName != "naoki/exec/t-1/1" {
		t.Errorf("outcome.BranchName = %q", o.BranchName)
	}
	if len(fe.updates) != 1 {
		t.Fatalf("attempt Update calls = %d, want 1", len(fe.updates))
	}
}

func TestExecute_ZeroOutcomesNoInsert(t *testing.T) {
	_, fe, _, uc := seed(ticket.StatusTodo, Config{})
	att := attempt(ticketexecution.StatusSucceeded, ticketexecution.StoppedReasonDone)
	noOutcomes := Command{JobID: "job-X", Result: processexecution.Result{
		JobID: "job-X", Attempt: att,
		Outcomes:     nil,
		PublishRoutes: nil,
		FinalMessage: "all good",
	}}
	if _, err := uc.Execute(context.Background(), noOutcomes); err != nil {
		t.Fatalf("execute: %v", err)
	}
	if len(fe.outcomes) != 0 {
		t.Errorf("InsertWorkspaceOutcome called %d times with no outcomes", len(fe.outcomes))
	}
}
