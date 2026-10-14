package sessionagent

import (
	"context"
	"strings"
	"testing"
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/environment"
	"naokiagents/service/core/domain/integration"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/supabaseintegration"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/tickettracker"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
)

type countingLifecycle struct {
	n int
}

func (c *countingLifecycle) Provision(context.Context, interfaces.EnvironmentProvisionRequest) (*environment.Environment, error) {
	c.n++
	return &environment.Environment{ID: "env-1", Status: environment.StatusRunning}, nil
}
func (c *countingLifecycle) ProvisionBooting(context.Context, interfaces.EnvironmentProvisionRequest) (*environment.Environment, error) {
	return c.Provision(context.Background(), interfaces.EnvironmentProvisionRequest{})
}
func (c *countingLifecycle) RequestTeardown(context.Context, interfaces.EnvironmentTeardownRequest) (interfaces.EnvironmentTeardownResult, error) {
	return interfaces.EnvironmentTeardownResult{}, nil
}
func (c *countingLifecycle) Teardown(context.Context, string) (interfaces.EnvironmentTeardownResult, error) {
	return interfaces.EnvironmentTeardownResult{}, nil
}

type stubJobs struct{ n int }

func (s *stubJobs) Enqueue(context.Context, ...interfaces.JobEnqueueRequest) ([]job.Job, error) {
	s.n++
	return nil, nil
}

type stubSupabase struct {
	assignments []supabaseintegration.Assignment
}

func (s *stubSupabase) Discover(context.Context, string, string) ([]supabaseintegration.RemoteOrganization, []supabaseintegration.RemoteProject, error) {
	return nil, nil, nil
}
func (s *stubSupabase) EnsureTicketAssignments(context.Context, string, string, string) ([]supabaseintegration.Assignment, error) {
	return s.assignments, nil
}
func (s *stubSupabase) ProvisionAssignment(context.Context, string, string) error { return nil }
func (s *stubSupabase) ResolveOutput(context.Context, string, string, string, integration.Reference) (interfaces.SupabaseResolvedOutput, error) {
	return interfaces.SupabaseResolvedOutput{}, nil
}
func (s *stubSupabase) ListProjectLinks(context.Context, string, string) ([]supabaseintegration.ProjectLink, error) {
	return nil, nil
}
func (s *stubSupabase) PingConnection(context.Context, string, string) error { return nil }
func (s *stubSupabase) ApplyMigration(context.Context, string, string, string, string, string) error {
	return nil
}
func (s *stubSupabase) ListAppliedMigrations(context.Context, string, string, string) ([]supabaseintegration.AppliedMigration, error) {
	return nil, nil
}

func newEnableWorkspaceTool(life *countingLifecycle, sb *stubSupabase, jobs interfaces.JobDispatchService) *enableWorkspaceTool {
	svc := NewService(Deps{
		Lifecycle: life,
		Supabase:  sb,
		Jobs:      jobs,
		Tickets:   &testutil.MockTicketRepository{},
		Trackers: &testutil.MockTicketTrackerRepository{
			GetByIDFn: func(context.Context, string) (*tickettracker.TicketTracker, error) {
				return &tickettracker.TicketTracker{ID: "tr-1", ProjectID: "p1"}, nil
			},
		},
		Links: &testutil.MockVCSRepositoryLinkRepository{
			ListByProjectWithRepoFn: func(context.Context, string) ([]vcs.RepositoryLinkWithRepo, error) {
				return []vcs.RepositoryLinkWithRepo{{
					Link:       vcs.RepositoryLink{RepositoryID: "repo-1", DefaultBranch: "main"},
					Repository: vcs.Repository{FullName: "acme-org/example-app"},
				}}, nil
			},
		},
		Envs: &testutil.MockEnvironmentRepository{
			GetByIDFn: func(context.Context, string) (*environment.Environment, error) {
				return &environment.Environment{ID: "env-1", Status: environment.StatusRunning}, nil
			},
		},
		Provider: &testutil.MockEcosystem{},
		Loop:     stubLoop{},
		BootWait: time.Nanosecond,
	}).(*service)
	return &enableWorkspaceTool{
		svc:       svc,
		ticket:    &ticket.Ticket{ID: "t1", OrganizationID: "org-1", TicketTrackerID: "tr-1"},
		accountID: "acct-1",
		projectID: "p1",
		orgID:     "org-1",
	}
}

func TestEnableWorkspace_WaitsForReadyAssignmentBeforeProvision(t *testing.T) {
	life := &countingLifecycle{}
	jobs := &stubJobs{}
	tool := newEnableWorkspaceTool(life, &stubSupabase{assignments: []supabaseintegration.Assignment{
		{ID: "a1", Status: "ready"},
	}}, jobs)
	out, err := tool.Execute(context.Background(), outputCall())
	if err != nil {
		t.Fatal(err)
	}
	if life.n != 1 {
		t.Fatalf("provision calls = %d", life.n)
	}
	if jobs.n != 0 {
		t.Fatalf("enqueue calls = %d", jobs.n)
	}
	if strings.Contains(out.Content, "ok\":false") {
		t.Fatalf("content = %s", out.Content)
	}
}

func TestEnableWorkspace_AppFailureStillReturnsUsableWorkspace(t *testing.T) {
	life := &countingLifecycle{}
	tool := newEnableWorkspaceTool(life, nil, nil)
	tool.svc.envs = &testutil.MockEnvironmentRepository{
		GetActiveByTicketIDFn: func(context.Context, string) (*environment.Environment, error) {
			return &environment.Environment{
				ID: "env-1", Status: environment.StatusRunning,
				AppStatus: environment.AppStatusError, AppError: "setup exit 1",
			}, nil
		},
		ListEndpointsByEnvironmentIDFn: func(context.Context, string) ([]environment.Endpoint, error) {
			return []environment.Endpoint{{ContainerName: "web", ContainerRef: "unit-web"}}, nil
		},
	}
	out, err := tool.Execute(context.Background(), outputCall())
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"ok":true`, "workspace is ready; the app failed to start: setup exit 1", "naoki_restart_app", `"web"`} {
		if !strings.Contains(out.Content, want) {
			t.Fatalf("content %q missing %q", out.Content, want)
		}
	}
}

func TestEnableWorkspace_DoesNotProvisionWhenReconnectRequired(t *testing.T) {
	life := &countingLifecycle{}
	jobs := &stubJobs{}
	tool := newEnableWorkspaceTool(life, &stubSupabase{assignments: []supabaseintegration.Assignment{
		{ID: "a1", Status: "failed", LastErrorCode: "needs_reconnect"},
	}}, jobs)
	out, err := tool.Execute(context.Background(), outputCall())
	if err != nil {
		t.Fatal(err)
	}
	if life.n != 0 {
		t.Fatalf("must not provision: %d", life.n)
	}
	if !strings.Contains(out.Content, "reconnected") {
		t.Fatalf("content = %s", out.Content)
	}
}

func TestEnableWorkspace_EnqueuesAndTimesOutBeforeProvision(t *testing.T) {
	life := &countingLifecycle{}
	jobs := &stubJobs{}
	tool := newEnableWorkspaceTool(life, &stubSupabase{assignments: []supabaseintegration.Assignment{
		{ID: "a1", Status: "pending"},
	}}, jobs)
	out, err := tool.Execute(context.Background(), outputCall())
	if err != nil {
		t.Fatal(err)
	}
	if life.n != 0 {
		t.Fatalf("must not provision while pending: %d", life.n)
	}
	if jobs.n != 1 {
		t.Fatalf("enqueue calls = %d", jobs.n)
	}
	if !strings.Contains(out.Content, "timed out") {
		t.Fatalf("content = %s", out.Content)
	}
}

func outputCall() output.LLMToolCall {
	return output.LLMToolCall{ID: "c1", Name: "naoki_enable_workspace"}
}

// An app that exits names its own port; that must not read as a host port conflict,
// which tells the agent to hand the problem to the user instead of fixing the code.
func TestEnableWorkspaceFail_AppRetryHintPointsAtTheCode(t *testing.T) {
	out := enableWorkspaceFail("app_retry_failed", "the app (RUN) exited before listening on port 5173: Error: vite config is broken", false, "env-1")
	if strings.Contains(out, "Host port conflict") || !strings.Contains(out, "naoki_restart_app") {
		t.Fatalf("hint = %s", out)
	}
}
