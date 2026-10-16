package boot

import (
	"context"
	"errors"
	"strings"
	"testing"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/usecases/testutil"
	domainenvironment "naokiagents/service/core/domain/environment"
	"naokiagents/services/ecosystem"
)

// cancellingSetup is a SETUP cut short by the worker shutting down: it cancels
// the boot's context and reports what an exec does when that happens.
type cancellingSetup struct{ cancel context.CancelFunc }

func (s cancellingSetup) Execute(ctx context.Context, _ interfaces.WorkspaceShellStepsRequest) (interfaces.WorkspaceShellStepsResult, error) {
	s.cancel()
	return interfaces.WorkspaceShellStepsResult{}, ctx.Err()
}

// A deploy shut the worker down mid SETUP. That is not an application error:
// nothing is recorded as one, the phase is cleared, and the job gets an error
// it requeues on.
func TestExecute_ShutdownMidSetupIsNotAnApplicationError(t *testing.T) {
	var writes []domainenvironment.Environment
	repo := tolerantRepo(&writes)
	eco := &testutil.MockEcosystem{
		Decl:          ecosystem.Declaration{Driver: "test", Capabilities: []ecosystem.Capability{ecosystem.CapBootCommand, ecosystem.CapPublishedPorts}},
		ProvisionFunc: func(context.Context, ecosystem.Spec) (ecosystem.Provisioned, error) { return provisionedOne(), nil },
		ExecFunc:      bootExecSuccess,
	}
	uc := newPhaseBootUseCase(repo, eco)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	uc.shellSteps = cancellingSetup{cancel: cancel}

	_, err := uc.Execute(ctx, Command{EnvironmentID: "env-1"})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	for _, w := range writes {
		if w.AppStatus == domainenvironment.AppStatusError || w.Status == domainenvironment.StatusError {
			t.Fatalf("an interrupted boot was recorded as a failure: %+v", w)
		}
	}
	if n := len(repo.PhasesRecorded); n == 0 || repo.PhasesRecorded[n-1] != "" {
		t.Fatalf("phases = %v, want the last one cleared", repo.PhasesRecorded)
	}
}

// The requeued boot finds the units up and the app phases stopped without an
// outcome. It runs them again instead of reporting the environment booted.
func TestExecute_ResumesInterruptedAppSetup(t *testing.T) {
	var writes []domainenvironment.Environment
	repo := &testutil.MockEnvironmentRepository{
		GetByIDFn: func(_ context.Context, id string) (*domainenvironment.Environment, error) {
			return &domainenvironment.Environment{ID: id, TicketID: "tkt-1", ProjectID: "proj-1", Branch: "main",
				Status: domainenvironment.StatusRunning, AppStatus: domainenvironment.AppStatusStarting}, nil
		},
		ListEndpointsByEnvironmentIDFn: func(context.Context, string) ([]domainenvironment.Endpoint, error) {
			return []domainenvironment.Endpoint{{ContainerName: "repo", ContainerRef: "unit-1"}}, nil
		},
		UpdateFn: func(_ context.Context, env domainenvironment.Environment) error {
			writes = append(writes, env)
			return nil
		},
	}
	eco := &testutil.MockEcosystem{
		Decl: ecosystem.Declaration{Driver: "test", Capabilities: []ecosystem.Capability{ecosystem.CapBootCommand, ecosystem.CapPublishedPorts}},
		ExecFunc: func(ctx context.Context, ref ecosystem.UnitRef, cmd ecosystem.Command) (ecosystem.ExecResult, error) {
			script := strings.Join(cmd.Argv, " ")
			if strings.HasPrefix(script, "pid=$(cat /tmp/naoki-supervisor.pid") {
				return ecosystem.ExecResult{ExitCode: 1}, nil
			}
			if strings.Contains(script, "probe_port=$(printf") {
				return ecosystem.ExecResult{Stdout: "wildcard\n"}, nil
			}
			return bootExecSuccess(ctx, ref, cmd)
		},
	}
	uc := newPhaseBootUseCase(repo, eco)
	setup := &countingSetup{}
	uc.shellSteps = setup

	response, err := uc.Execute(context.Background(), Command{EnvironmentID: "env-1"})
	if err != nil {
		t.Fatal(err)
	}
	if setup.calls != 1 {
		t.Fatalf("setup calls = %d, want the app phases run again", setup.calls)
	}
	if response.Status != string(domainenvironment.StatusRunning) || len(writes) == 0 ||
		writes[len(writes)-1].AppStatus != domainenvironment.AppStatusReady {
		t.Fatalf("response=%+v writes=%+v", response, writes)
	}
}

// A boot that is still running has a phase; a second job for it must not run
// the app phases on top of it.
func TestExecute_DoesNotResumeABootStillInProgress(t *testing.T) {
	repo := &testutil.MockEnvironmentRepository{
		GetByIDFn: func(_ context.Context, id string) (*domainenvironment.Environment, error) {
			return &domainenvironment.Environment{ID: id, TicketID: "tkt-1", Status: domainenvironment.StatusRunning,
				AppStatus: domainenvironment.AppStatusStarting, Phase: domainenvironment.PhaseInstalling}, nil
		},
		ListEndpointsByEnvironmentIDFn: func(context.Context, string) ([]domainenvironment.Endpoint, error) {
			return []domainenvironment.Endpoint{{ContainerName: "repo", ContainerRef: "unit-1"}}, nil
		},
	}
	uc := newPhaseBootUseCase(repo, &testutil.MockEcosystem{})
	setup := &countingSetup{}
	uc.shellSteps = setup
	if _, err := uc.Execute(context.Background(), Command{EnvironmentID: "env-1"}); err != nil {
		t.Fatal(err)
	}
	if setup.calls != 0 {
		t.Fatalf("setup calls = %d on a boot still in progress", setup.calls)
	}
}
