package sessionagent

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/environment"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output/pod"
)

func TestEnableWorkspace_RunningEnsuresEntryHTTP(t *testing.T) {
	var probes atomic.Int32
	life := &countingLifecycle{}
	driver := &testutil.MockPodDriver{
		ExecFn: func(_ context.Context, _ string, command []string, _ string) (pod.ExecResult, error) {
			joined := strings.Join(command, " ")
			if strings.Contains(joined, "127.0.0.1") {
				probes.Add(1)
				return pod.ExecResult{ExitCode: 0}, nil
			}
			return pod.ExecResult{ExitCode: 0}, nil
		},
	}
	tool := newRunningEnableWorkspaceTool(life, driver)
	out, err := tool.Execute(context.Background(), outputCall())
	if err != nil {
		t.Fatal(err)
	}
	if life.n != 0 {
		t.Fatalf("must not re-provision: %d", life.n)
	}
	if probes.Load() < 1 {
		t.Fatal("expected HTTP probe against entry")
	}
	if strings.Contains(out.Content, "ok\":false") {
		t.Fatalf("content = %s", out.Content)
	}
	if !strings.Contains(out.Content, "environment ready") {
		t.Fatalf("content = %s", out.Content)
	}
}

func TestEnableWorkspace_RunningSoftRestartsWhenProbeFails(t *testing.T) {
	var probes, restarts atomic.Int32
	life := &countingLifecycle{}
	driver := &testutil.MockPodDriver{
		ExecFn: func(_ context.Context, _ string, command []string, _ string) (pod.ExecResult, error) {
			joined := strings.Join(command, " ")
			if strings.Contains(joined, "naoki-run.restart") {
				restarts.Add(1)
				return pod.ExecResult{ExitCode: 0}, nil
			}
			if strings.Contains(joined, "127.0.0.1") {
				n := probes.Add(1)
				if n == 1 {
					return pod.ExecResult{ExitCode: 1}, nil
				}
				return pod.ExecResult{ExitCode: 0}, nil
			}
			return pod.ExecResult{ExitCode: 0}, nil
		},
	}
	tool := newRunningEnableWorkspaceTool(life, driver)
	// Shrink ensure wait so the test stays fast if logic regresses.
	tool.svc.bootWait = time.Second
	out, err := tool.Execute(context.Background(), outputCall())
	if err != nil {
		t.Fatal(err)
	}
	if restarts.Load() < 1 {
		t.Fatal("expected soft restart touch")
	}
	if probes.Load() < 2 {
		t.Fatalf("expected probe before and after restart, got %d", probes.Load())
	}
	if strings.Contains(out.Content, "ok\":false") {
		t.Fatalf("content = %s", out.Content)
	}
}

func TestEnableWorkspace_RunningFailsWhenEntryNeverRecovers(t *testing.T) {
	life := &countingLifecycle{}
	driver := &testutil.MockPodDriver{
		ExecFn: func(_ context.Context, _ string, command []string, _ string) (pod.ExecResult, error) {
			joined := strings.Join(command, " ")
			if strings.Contains(joined, "127.0.0.1") {
				return pod.ExecResult{ExitCode: 1}, nil
			}
			return pod.ExecResult{ExitCode: 0}, nil
		},
	}
	tool := newRunningEnableWorkspaceTool(life, driver)
	// Override ensure timeout via tiny poll loop: patch by using short context?
	// ensureEntryReady uses entryEnsureTimeout constant — use cancelled-soon via shrinking
	// by replacing: call ensure directly with cancelled context after start is messy.
	// Instead call ensureEntryReady with a context that already has a short deadline.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	err := tool.svc.ensureEntryReady(ctx, "env-1")
	if err == nil {
		t.Fatal("expected ensure failure")
	}
}

func TestEnsurePreviewAfterTurn_EmitsReady(t *testing.T) {
	var ready int
	life := &countingLifecycle{}
	driver := &testutil.MockPodDriver{
		ExecFn: func(_ context.Context, _ string, command []string, _ string) (pod.ExecResult, error) {
			if strings.Contains(strings.Join(command, " "), "127.0.0.1") {
				return pod.ExecResult{ExitCode: 0}, nil
			}
			return pod.ExecResult{ExitCode: 0}, nil
		},
	}
	tool := newRunningEnableWorkspaceTool(life, driver)
	note := tool.svc.ensurePreviewAfterTurn(context.Background(), interfaces.SessionAgentTurnRequest{
		Ticket: &ticket.Ticket{ID: "t1"},
		Events: interfaces.SessionAgentTurnEvents{
			OnEnvironmentReady: func(context.Context, string, []map[string]any) { ready++ },
		},
	})
	if note != "" {
		t.Fatalf("note = %q", note)
	}
	if ready != 1 {
		t.Fatalf("ready events = %d", ready)
	}
}

func newRunningEnableWorkspaceTool(life *countingLifecycle, driver *testutil.MockPodDriver) *enableWorkspaceTool {
	svc := NewService(Deps{
		Lifecycle: life,
		Tickets:   &testutil.MockTicketRepository{},
		Trackers:  &testutil.MockTicketTrackerRepository{},
		Links:     &testutil.MockVCSRepositoryLinkRepository{},
		Envs: &testutil.MockEnvironmentRepository{
			GetActiveByTicketIDFn: func(context.Context, string) (*environment.Environment, error) {
				return &environment.Environment{ID: "env-1", Status: environment.StatusRunning, TicketID: "t1"}, nil
			},
			GetByIDFn: func(context.Context, string) (*environment.Environment, error) {
				return &environment.Environment{ID: "env-1", Status: environment.StatusRunning, TicketID: "t1"}, nil
			},
			ListEndpointsByEnvironmentIDFn: func(context.Context, string) ([]environment.Endpoint, error) {
				return []environment.Endpoint{{
					ID:            "ep-web",
					EnvironmentID: "env-1",
					ContainerName: "web",
					ContainerRef:  "ref-web",
					ContainerPort: 8080,
					HostPort:      18003,
				}}, nil
			},
		},
		Provider: driver,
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
