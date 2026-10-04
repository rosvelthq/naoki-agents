package process_test

import (
	"context"
	"sync"
	"testing"

	"naokiagents/service/core/application/interfaces"
	processticketactions "naokiagents/service/core/application/usecases/tickets/capabilities/ticketactions/process"
	"naokiagents/service/core/domain/actionrun"
	"naokiagents/service/core/domain/integration"
	"naokiagents/service/core/domain/supabaseintegration"
)

func TestExecute_SucceedsWhenLinkedProjectReadyNoMigrations(t *testing.T) {
	repo := &fakeActionRuns{
		byID: map[string]*actionrun.Run{
			"run-1": {
				ID:             "run-1",
				OrganizationID: "org-1",
				ProjectID:      "proj-1",
				TicketID:       "t-1",
				ActionKind:     actionrun.ActionKindSupabaseOnMerge,
				OccurrenceKey:  "merge:1",
				Status:         actionrun.StatusPending,
			},
		},
	}
	uc := processticketactions.NewUseCase(repo, &stubSupabase{links: []supabaseintegration.ProjectLink{{
		IntegrationResourceID: "res-1",
		RemoteProjectID:       "ref225900c2a49af1212",
		ResourceSlug:          "testiwi",
		ConnectionID:          "conn-1",
		Enabled:               true,
	}}}, nil, nil)
	resp, err := uc.Execute(context.Background(), processticketactions.Command{RunID: "run-1"})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Status != string(actionrun.StatusSucceeded) {
		t.Fatalf("status = %q", resp.Status)
	}
	got := repo.byID["run-1"]
	if got.Status != actionrun.StatusSucceeded {
		t.Fatalf("run status = %q", got.Status)
	}
	if got.CurrentStep != "apply_migrations" {
		t.Fatalf("current_step = %q", got.CurrentStep)
	}
}

func TestNewUseCase_NilRepoPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic")
		}
	}()
	processticketactions.NewUseCase(nil, nil, nil, nil)
}

type fakeActionRuns struct {
	mu   sync.Mutex
	byID map[string]*actionrun.Run
}

func (f *fakeActionRuns) Create(_ context.Context, run actionrun.Run) (*actionrun.Run, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	cp := run
	f.byID[cp.ID] = &cp
	return &cp, nil
}

func (f *fakeActionRuns) GetByID(_ context.Context, id string) (*actionrun.Run, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	r, ok := f.byID[id]
	if !ok {
		return nil, nil
	}
	cp := *r
	return &cp, nil
}

func (f *fakeActionRuns) Update(_ context.Context, run actionrun.Run) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	cp := run
	f.byID[run.ID] = &cp
	return nil
}

func (f *fakeActionRuns) GetByOccurrence(_ context.Context, ticketID string, actionKind actionrun.ActionKind, occurrenceKey string) (*actionrun.Run, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, r := range f.byID {
		if r.TicketID == ticketID && r.ActionKind == actionKind && r.OccurrenceKey == occurrenceKey {
			cp := *r
			return &cp, nil
		}
	}
	return nil, nil
}

func (f *fakeActionRuns) ListByProject(_ context.Context, projectID string, offset, limit int) ([]actionrun.Run, int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var all []actionrun.Run
	for _, r := range f.byID {
		if r.ProjectID == projectID {
			all = append(all, *r)
		}
	}
	total := len(all)
	if offset > total {
		offset = total
	}
	end := total
	if limit > 0 && offset+limit < end {
		end = offset + limit
	}
	return all[offset:end], total, nil
}

type stubSupabase struct {
	links []supabaseintegration.ProjectLink
}

func (s *stubSupabase) Discover(context.Context, string, string) ([]supabaseintegration.RemoteOrganization, []supabaseintegration.RemoteProject, error) {
	return nil, nil, nil
}
func (s *stubSupabase) EnsureTicketAssignments(context.Context, string, string, string) ([]supabaseintegration.Assignment, error) {
	return nil, nil
}
func (s *stubSupabase) ProvisionAssignment(context.Context, string, string) error { return nil }
func (s *stubSupabase) ResolveOutput(context.Context, string, string, string, integration.Reference) (interfaces.SupabaseResolvedOutput, error) {
	return interfaces.SupabaseResolvedOutput{}, nil
}
func (s *stubSupabase) ListProjectLinks(context.Context, string, string) ([]supabaseintegration.ProjectLink, error) {
	return s.links, nil
}
func (s *stubSupabase) PingConnection(context.Context, string, string) error { return nil }
func (s *stubSupabase) ApplyMigration(context.Context, string, string, string, string, string) error {
	return nil
}
func (s *stubSupabase) ListAppliedMigrations(context.Context, string, string, string) ([]supabaseintegration.AppliedMigration, error) {
	return nil, nil
}
