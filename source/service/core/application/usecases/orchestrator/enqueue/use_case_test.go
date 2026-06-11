package enqueue

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"naokiagents/service/core/application/usecases/tickets/evaluation/library/payload"
	"naokiagents/service/core/application/services/jobdispatch"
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
func (*fakeTickets) RemoveRelation(context.Context, string) error { panic("unused") }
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
func (*fakeProjects) UpsertDirectives(context.Context, []project.Directive) error {
	panic("unused")
}
func (*fakeProjects) ListDirectives(context.Context, string, *project.DirectiveKind, int, int) ([]project.Directive, int, error) {
	panic("unused")
}
func (*fakeProjects) RemoveDirective(context.Context, string, string) error { panic("unused") }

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
func (*fakeQueue) Complete(context.Context, string, job.LogStatus, string, json.RawMessage) error {
	panic("unused")
}
func (*fakeQueue) Fail(context.Context, string, string, time.Time) error     { panic("unused") }
func (*fakeQueue) Cancel(context.Context, string) error                      { panic("unused") }
func (*fakeQueue) ListByTicketID(context.Context, string) ([]job.Job, error) { return nil, nil }
func (*fakeQueue) GetByID(context.Context, string) (*job.Job, error)         { panic("unused") }
func (*fakeQueue) Snooze(context.Context, string, string, time.Time) error   { panic("unused") }

func seed() (*fakeTickets, *fakeTrackers, *fakeProjects, *fakeLinks, *fakeQueue, *UseCase) {
	agentID := agent.FullstackAgentID
	ft := &fakeTickets{t: &ticket.Ticket{
		ID: "t-1", TicketTrackerID: "tt-1", Status: ticket.StatusToDo,
		AssignedAgentID: &agentID,
	}}
	ftr := &fakeTrackers{t: &tickettracker.TicketTracker{ID: "tt-1", ProjectID: "p-1", OrganizationID: "o-1"}}
	fp := &fakeProjects{summaries: []project.Summary{{ID: "p-1", Name: "P"}}}
	fl := &fakeLinks{items: []vcs.RepositoryLink{{
		ID: "l-1", ProjectID: "p-1", RepositoryID: "repo-1",
	}}}
	fq := &fakeQueue{}
	uc := NewUseCase(ft, ftr, fl, jobdispatch.New(fq), Config{})
	return ft, ftr, fp, fl, fq, uc
}

func TestExecute_HappyPath(t *testing.T) {
	_, _, _, _, fq, uc := seed()
	resp, err := uc.Execute(context.Background(), Command{TicketID: "t-1"})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if !resp.Enqueued || resp.JobID == "" {
		t.Errorf("expected enqueued job, got %+v", resp)
	}
	if len(fq.enqueues) != 1 {
		t.Fatalf("enqueues = %d", len(fq.enqueues))
	}

	// Payload carries ONLY ticket UUIDs — topology is resolved at run time.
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
	if fq.enqueues[0].Idempotency != "ticket:t-1:tickets_evaluation" {
		t.Errorf("idempotency key = %q", fq.enqueues[0].Idempotency)
	}
}

func TestExecute_Idempotent(t *testing.T) {
	_, _, _, _, fq, uc := seed()
	if _, err := uc.Execute(context.Background(), Command{TicketID: "t-1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := uc.Execute(context.Background(), Command{TicketID: "t-1"}); err != nil {
		t.Fatal(err)
	}
	if len(fq.enqueues) != 1 {
		t.Errorf("duplicate enqueue: %d", len(fq.enqueues))
	}
}

func TestExecute_NotWorkable_WrongStatus(t *testing.T) {
	ft, _, _, _, fq, uc := seed()
	ft.t.Status = ticket.StatusBacklog
	resp, err := uc.Execute(context.Background(), Command{TicketID: "t-1"})
	if err != nil || resp.Enqueued {
		t.Errorf("expected no-enqueue no-error, got resp=%+v err=%v", resp, err)
	}
	if len(fq.enqueues) != 0 {
		t.Errorf("unexpected enqueue: %+v", fq.enqueues)
	}
}

func TestExecute_NotWorkable_NoAgent(t *testing.T) {
	ft, _, _, _, fq, uc := seed()
	ft.t.AssignedAgentID = nil
	resp, _ := uc.Execute(context.Background(), Command{TicketID: "t-1"})
	if resp.Enqueued || len(fq.enqueues) != 0 {
		t.Errorf("unassigned ticket must not enqueue")
	}
}

func TestExecute_NotWorkable_WrongAgent(t *testing.T) {
	ft, _, _, _, fq, uc := seed()
	other := "00000000-0000-4000-8000-000000000bad"
	ft.t.AssignedAgentID = &other
	resp, _ := uc.Execute(context.Background(), Command{TicketID: "t-1"})
	if resp.Enqueued || len(fq.enqueues) != 0 {
		t.Errorf("non-Naoki agent must not enqueue")
	}
}

func TestExecute_NotWorkable_NoRepoLinks(t *testing.T) {
	_, _, _, fl, fq, uc := seed()
	fl.items = nil
	resp, err := uc.Execute(context.Background(), Command{TicketID: "t-1"})
	if err != nil || resp.Enqueued {
		t.Errorf("no repo links must not enqueue, got %+v err=%v", resp, err)
	}
	if len(fq.enqueues) != 0 {
		t.Errorf("unexpected enqueue")
	}
}

func TestExecute_TicketNotFound(t *testing.T) {
	_, _, _, _, _, uc := seed()
	_, err := uc.Execute(context.Background(), Command{TicketID: "missing"})
	if err == nil {
		t.Fatal("expected error on missing ticket")
	}
}

func TestExecute_AnyBuiltinAgentIsWorkable(t *testing.T) {
	builtins := []string{
		agent.FullstackAgentID,
		agent.FrontendAgentID,
		agent.BackendAgentID,
		agent.DesignerAgentID,
		agent.ReactNativeAgentID,
		agent.SwiftAgentID,
		agent.SupabaseAgentID,
		agent.BugSolverAgentID,
		agent.NPMSolverAgentID,
	}
	for _, id := range builtins {
		id := id
		t.Run(id, func(t *testing.T) {
			ft, ftr, _, fl, fq, _ := seed()
			ft.t.AssignedAgentID = &id
			uc := NewUseCase(ft, ftr, fl, jobdispatch.New(fq), Config{})
			resp, err := uc.Execute(context.Background(), Command{TicketID: "t-1"})
			if err != nil {
				t.Fatalf("agent %s: execute error: %v", id, err)
			}
			if !resp.Enqueued {
				t.Errorf("agent %s: expected enqueued=true", id)
			}
		})
	}
}

func TestExecute_NonBuiltinAgentNotWorkable(t *testing.T) {
	ft, ftr, _, fl, fq, _ := seed()
	other := "00000000-0000-4000-8000-000000000bad"
	ft.t.AssignedAgentID = &other
	uc := NewUseCase(ft, ftr, fl, jobdispatch.New(fq), Config{})
	resp, _ := uc.Execute(context.Background(), Command{TicketID: "t-1"})
	if resp.Enqueued || len(fq.enqueues) != 0 {
		t.Error("non-builtin agent must not enqueue")
	}
}
