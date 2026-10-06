package ticketmove

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"naokiagents/service/core/application/services/jobdispatch"
	"naokiagents/service/core/application/usecases/tickets/capabilities/ticketsevaluation/library/payload"
	"naokiagents/service/core/domain/agent"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/project"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/tickettracker"
	"naokiagents/service/core/domain/vcs"
)

type fakeTickets struct{ t *ticket.Ticket }

func (f *fakeTickets) GetByID(_ context.Context, id string) (*ticket.Ticket, error) {
	if f.t == nil || f.t.ID != id {
		return nil, nil
	}
	return f.t, nil
}

func (*fakeTickets) Create(context.Context, ticket.Ticket) (string, error) { panic("unused") }
func (*fakeTickets) Update(context.Context, ticket.Ticket) error           { panic("unused") }
func (*fakeTickets) Delete(context.Context, string) error                  { panic("unused") }
func (*fakeTickets) ListByTracker(context.Context, string, int, int) ([]ticket.Ticket, int, error) {
	panic("unused")
}
func (*fakeTickets) ListByProjectAndStatuses(context.Context, string, []ticket.Status) ([]ticket.Ticket, error) {
	panic("unused")
}
func (*fakeTickets) ListByProjectAndKind(context.Context, string, ticket.Kind, int, int) ([]ticket.Ticket, int, error) {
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

type fakeTrackers struct{ t *tickettracker.TicketTracker }

func (f *fakeTrackers) GetByID(_ context.Context, id string) (*tickettracker.TicketTracker, error) {
	if f.t == nil || f.t.ID != id {
		return nil, nil
	}
	return f.t, nil
}
func (*fakeTrackers) Create(context.Context, tickettracker.TicketTracker) (string, error) {
	panic("unused")
}
func (*fakeTrackers) Update(context.Context, tickettracker.TicketTracker) error { panic("unused") }
func (*fakeTrackers) Delete(context.Context, string) error                      { panic("unused") }
func (*fakeTrackers) ListByProject(context.Context, string, int, int) ([]tickettracker.TicketTracker, int, error) {
	panic("unused")
}

type fakeProjects struct{ summaries []project.Summary }

func (f *fakeProjects) List(_ context.Context, _ string, _, _ int) ([]project.Summary, int, error) {
	return f.summaries, len(f.summaries), nil
}
func (*fakeProjects) Create(context.Context, project.Project) (string, error) { panic("unused") }
func (*fakeProjects) GetByID(context.Context, string, string) (*project.Project, error) {
	panic("unused")
}
func (*fakeProjects) Delete(context.Context, string, string) error { panic("unused") }

type fakeTicketAgents struct{ active bool }

func (f *fakeTicketAgents) GetByTicketID(context.Context, string) (*ticket.TicketAgent, error) {
	panic("unused")
}
func (f *fakeTicketAgents) SetAssignment(context.Context, string, *string) error {
	panic("unused")
}
func (f *fakeTicketAgents) HasActiveAssignment(context.Context, string) (bool, error) {
	return f.active, nil
}

type fakeLinks struct{ items []vcs.RepositoryLink }

func (f *fakeLinks) ListByProject(context.Context, string) ([]vcs.RepositoryLink, error) {
	return f.items, nil
}
func (*fakeLinks) ListByProjectWithRepo(context.Context, string) ([]vcs.RepositoryLinkWithRepo, error) {
	panic("unused")
}
func (*fakeLinks) Create(context.Context, vcs.RepositoryLink) (string, error) { panic("unused") }
func (*fakeLinks) GetByID(context.Context, string) (*vcs.RepositoryLink, error) {
	return nil, nil
}
func (*fakeLinks) Remove(context.Context, string) error { panic("unused") }
func (*fakeLinks) ExistsByProjectAndRepository(context.Context, string, string) (bool, error) {
	panic("unused")
}
func (*fakeLinks) GetProjectIDByRepositoryID(context.Context, string) (string, error) {
	panic("unused")
}
func (*fakeLinks) UpdateDefaultBranch(context.Context, string, string) error  { panic("unused") }
func (*fakeLinks) CountByOrganization(context.Context, string) (int64, error) { return 0, nil }
func (*fakeLinks) ListProjectIDsByRepositoryID(context.Context, string) ([]string, error) {
	return nil, nil
}

type fakeQueue struct {
	mu        sync.Mutex
	enqueues  []job.Job
	idemExist map[string]job.Job
}

func (f *fakeQueue) Enqueue(_ context.Context, j job.Job) (job.Job, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if existing, ok := f.idemExist[j.Idempotency]; ok {
		return existing, nil
	}
	j.ID = "job-new"
	f.enqueues = append(f.enqueues, j)
	if f.idemExist == nil {
		f.idemExist = map[string]job.Job{}
	}
	f.idemExist[j.Idempotency] = j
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

func seedEvalEnqueuer(agentic bool) (*fakeTickets, *fakeTrackers, *fakeTicketAgents, *fakeLinks, *fakeQueue, *EvalEnqueuer) {
	agentID := agent.FullstackAgentID
	ft := &fakeTickets{t: &ticket.Ticket{
		ID: "t-1", TicketTrackerID: "tt-1", Status: ticket.StatusToDo,
		AssignedAgentID: &agentID,
	}}
	ftr := &fakeTrackers{t: &tickettracker.TicketTracker{ID: "tt-1", ProjectID: "p-1", OrganizationID: "org-1"}}
	fta := &fakeTicketAgents{active: true}
	fl := &fakeLinks{items: []vcs.RepositoryLink{{
		ID: "l-1", ProjectID: "p-1", RepositoryID: "repo-1",
	}}}
	fq := &fakeQueue{}
	enq := NewEvalEnqueuer(ft, fta, ftr, fl, jobdispatch.New(fq, nil), agentic)
	return ft, ftr, fta, fl, fq, enq
}

func TestEvalEnqueuer_EnqueueIfWorkable_HappyPath(t *testing.T) {
	_, _, _, _, fq, enq := seedEvalEnqueuer(true)
	resp, err := enq.EnqueueIfWorkable(context.Background(), "t-1")
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if !resp.Enqueued || resp.JobID == "" {
		t.Errorf("expected enqueued job, got %+v", resp)
	}
	if len(fq.enqueues) != 1 {
		t.Fatalf("enqueues = %d", len(fq.enqueues))
	}

	var p payload.Payload
	if err := json.Unmarshal(fq.enqueues[0].Payload, &p); err != nil {
		t.Fatalf("payload: %v", err)
	}
	if len(p.Tickets) != 1 || p.Tickets[0] != "t-1" {
		t.Errorf("payload tickets = %+v", p.Tickets)
	}
	if p.SummaryRef != nil {
		t.Errorf("initial evaluation must not carry summary_ref, got %v", *p.SummaryRef)
	}
	if fq.enqueues[0].Idempotency != "org:org-1:ticket:t-1:tickets_evaluation" {
		t.Errorf("idempotency key = %q", fq.enqueues[0].Idempotency)
	}
}

func TestEvalEnqueuer_EnqueueIfWorkable_AgenticSwitch(t *testing.T) {
	tests := []struct {
		name         string
		agentic      bool
		ticketID     string
		wantEnqueued bool
		wantEnqueues int
	}{
		{name: "off skips all evaluation work", agentic: false, ticketID: "", wantEnqueued: false, wantEnqueues: 0},
		{name: "on preserves workable ticket evaluation", agentic: true, ticketID: "t-1", wantEnqueued: true, wantEnqueues: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, _, _, queue, enqueuer := seedEvalEnqueuer(tt.agentic)
			got, err := enqueuer.EnqueueIfWorkable(context.Background(), tt.ticketID)
			if err != nil {
				t.Fatalf("EnqueueIfWorkable: %v", err)
			}
			if got.Enqueued != tt.wantEnqueued {
				t.Fatalf("Enqueued = %v, want %v", got.Enqueued, tt.wantEnqueued)
			}
			if len(queue.enqueues) != tt.wantEnqueues {
				t.Fatalf("enqueues = %d, want %d", len(queue.enqueues), tt.wantEnqueues)
			}
		})
	}
}

func TestEvalEnqueuer_EnqueueIfWorkable_Idempotent(t *testing.T) {
	_, _, _, _, fq, enq := seedEvalEnqueuer(true)
	if _, err := enq.EnqueueIfWorkable(context.Background(), "t-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := enq.EnqueueIfWorkable(context.Background(), "t-1"); err != nil {
		t.Fatal(err)
	}
	if len(fq.enqueues) != 1 {
		t.Errorf("duplicate enqueue: %d", len(fq.enqueues))
	}
}

func TestEvalEnqueuer_EnqueueIfWorkable_NotWorkable_WrongStatus(t *testing.T) {
	ft, _, _, _, fq, enq := seedEvalEnqueuer(true)
	ft.t.Status = ticket.StatusBacklog
	resp, err := enq.EnqueueIfWorkable(context.Background(), "t-1")
	if err != nil || resp.Enqueued {
		t.Errorf("expected no-enqueue no-error, got resp=%+v err=%v", resp, err)
	}
	if len(fq.enqueues) != 0 {
		t.Errorf("unexpected enqueue: %+v", fq.enqueues)
	}
}

func TestEvalEnqueuer_EnqueueIfWorkable_BlockedDependency(t *testing.T) {
	ft, _, _, _, fq, enq := seedEvalEnqueuer(true)
	dep := ticket.AgenticDependency
	ft.t.Status = ticket.StatusBlocked
	ft.t.Agentic = &dep
	resp, err := enq.EnqueueIfWorkable(context.Background(), "t-1")
	if err != nil {
		t.Fatal(err)
	}
	if !resp.Enqueued || len(fq.enqueues) != 1 {
		t.Fatalf("blocked dependency ticket should enqueue eval, got %+v enqueues=%d", resp, len(fq.enqueues))
	}
}

func TestEvalEnqueuer_EnqueueIfWorkable_BlockedNonDependency(t *testing.T) {
	ft, _, _, _, fq, enq := seedEvalEnqueuer(true)
	unworkable := ticket.AgenticUnworkable
	ft.t.Status = ticket.StatusBlocked
	ft.t.Agentic = &unworkable
	resp, err := enq.EnqueueIfWorkable(context.Background(), "t-1")
	if err != nil || resp.Enqueued || len(fq.enqueues) != 0 {
		t.Errorf("non-dependency blocked ticket must not enqueue, got resp=%+v err=%v enqueues=%d", resp, err, len(fq.enqueues))
	}
}

func TestEvalEnqueuer_EnqueueIfWorkable_NotWorkable_NoAgent(t *testing.T) {
	_, _, fta, _, fq, enq := seedEvalEnqueuer(true)
	fta.active = false
	resp, _ := enq.EnqueueIfWorkable(context.Background(), "t-1")
	if resp.Enqueued || len(fq.enqueues) != 0 {
		t.Errorf("unassigned ticket must not enqueue")
	}
}

func TestEvalEnqueuer_EnqueueIfWorkable_NotWorkable_NoRepoLinks(t *testing.T) {
	_, _, _, fl, fq, enq := seedEvalEnqueuer(true)
	fl.items = nil
	resp, err := enq.EnqueueIfWorkable(context.Background(), "t-1")
	if err != nil || resp.Enqueued {
		t.Errorf("no repo links must not enqueue, got %+v err=%v", resp, err)
	}
	if len(fq.enqueues) != 0 {
		t.Errorf("unexpected enqueue")
	}
}

func TestEvalEnqueuer_EnqueueIfWorkable_TicketNotFound(t *testing.T) {
	_, _, _, _, _, enq := seedEvalEnqueuer(true)
	_, err := enq.EnqueueIfWorkable(context.Background(), "missing")
	if err == nil {
		t.Fatal("expected error on missing ticket")
	}
}

func TestEvalEnqueuer_EnqueueIfWorkable_InteractiveNeverEnqueues(t *testing.T) {
	ft, _, _, _, fq, enq := seedEvalEnqueuer(true)
	ft.t.Kind = ticket.KindInteractive
	resp, err := enq.EnqueueIfWorkable(context.Background(), "t-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Enqueued || len(fq.enqueues) != 0 {
		t.Fatalf("interactive ticket must not enqueue, got resp=%+v enqueues=%d", resp, len(fq.enqueues))
	}
}

func TestEvalEnqueuer_EnqueueIfWorkable_PriorityPropagated(t *testing.T) {
	ft, _, _, _, fq, enq := seedEvalEnqueuer(true)
	ft.t.Priority = 3
	_, err := enq.EnqueueIfWorkable(context.Background(), "t-1")
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if len(fq.enqueues) != 1 {
		t.Fatalf("enqueues = %d", len(fq.enqueues))
	}
	if fq.enqueues[0].Priority != 3 {
		t.Errorf("job priority = %d, want 3", fq.enqueues[0].Priority)
	}
}

func (*fakeTickets) DeleteThread(context.Context, string) error               { panic("unused") }
func (*fakeTickets) UpdateThread(context.Context, ticket.Thread) error        { panic("unused") }
func (*fakeTickets) AddThreadMember(context.Context, string, string) error    { panic("unused") }
func (*fakeTickets) RemoveThreadMember(context.Context, string, string) error { panic("unused") }
func (*fakeTickets) ListThreadMemberAccountIDs(context.Context, string) ([]string, error) {
	panic("unused")
}
