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

type failingSetup struct{}

func (failingSetup) Execute(_ context.Context, _ interfaces.WorkspaceShellStepsRequest) (interfaces.WorkspaceShellStepsResult, error) {
	return interfaces.WorkspaceShellStepsResult{ExitCode: 1, LastStderr: "dependency resolution failed"}, nil
}

type countingSetup struct{ calls int }

func (s *countingSetup) Execute(_ context.Context, _ interfaces.WorkspaceShellStepsRequest) (interfaces.WorkspaceShellStepsResult, error) {
	s.calls++
	return interfaces.WorkspaceShellStepsResult{}, nil
}

func provisionedOne() ecosystem.Provisioned {
	return ecosystem.Provisioned{
		Ref: "eco-1",
		Units: []ecosystem.ProvisionedUnit{{
			Name: "repo", Ref: "unit-1",
			Address: ecosystem.Address{Ports: []ecosystem.PortBinding{{UnitPort: 8080, PublishedPort: 18080}}},
		}},
	}
}

func tolerantRepo(writes *[]domainenvironment.Environment) *testutil.MockEnvironmentRepository {
	return &testutil.MockEnvironmentRepository{
		GetByIDFn: func(_ context.Context, id string) (*domainenvironment.Environment, error) {
			return &domainenvironment.Environment{ID: id, TicketID: "tkt-1", ProjectID: "proj-1", Status: domainenvironment.StatusBooting}, nil
		},
		UpdateFn: func(_ context.Context, env domainenvironment.Environment) error {
			*writes = append(*writes, env)
			return nil
		},
	}
}

func TestSetupFailureKeepsUnitsAndMarksApplicationError(t *testing.T) {
	var writes []domainenvironment.Environment
	destroyed := 0
	repo := tolerantRepo(&writes)
	eco := &testutil.MockEcosystem{
		Decl:          ecosystem.Declaration{Driver: "test", Capabilities: []ecosystem.Capability{ecosystem.CapBootCommand, ecosystem.CapPublishedPorts}},
		ProvisionFunc: func(context.Context, ecosystem.Spec) (ecosystem.Provisioned, error) { return provisionedOne(), nil },
		ExecFunc:      bootExecSuccess,
		DestroyFunc: func(context.Context, ecosystem.EcosystemRef) error {
			destroyed++
			return nil
		},
	}
	uc := newPhaseBootUseCase(repo, eco)
	uc.shellSteps = failingSetup{}

	response, err := uc.Execute(context.Background(), Command{EnvironmentID: "env-1"})
	if err != nil {
		t.Fatal(err)
	}
	if response.Status != string(domainenvironment.StatusRunning) || destroyed != 0 {
		t.Fatalf("response=%+v destroyed=%d", response, destroyed)
	}
	if len(repo.EndpointsRecorded) == 0 {
		t.Fatal("unit references were not persisted before SETUP")
	}
	last := writes[len(writes)-1]
	if last.Status != domainenvironment.StatusRunning || last.AppStatus != domainenvironment.AppStatusError || !strings.Contains(last.AppError, "dependency resolution failed") {
		t.Fatalf("last write = %+v", last)
	}
}

func TestReadinessFailureKeepsUnits(t *testing.T) {
	var writes []domainenvironment.Environment
	destroyed := 0
	repo := tolerantRepo(&writes)
	eco := &testutil.MockEcosystem{
		Decl:          ecosystem.Declaration{Driver: "test", Capabilities: []ecosystem.Capability{ecosystem.CapBootCommand, ecosystem.CapPublishedPorts}},
		ProvisionFunc: func(context.Context, ecosystem.Spec) (ecosystem.Provisioned, error) { return provisionedOne(), nil },
		ExecFunc: func(ctx context.Context, ref ecosystem.UnitRef, cmd ecosystem.Command) (ecosystem.ExecResult, error) {
			script := strings.Join(cmd.Argv, " ")
			if strings.Contains(script, "naoki-run.status") {
				return ecosystem.ExecResult{Stdout: "crashed\n"}, nil
			}
			if strings.Contains(script, "probe_port=$(printf") {
				return ecosystem.ExecResult{Stdout: "none\n"}, nil
			}
			return bootExecSuccess(ctx, ref, cmd)
		},
		DestroyFunc: func(context.Context, ecosystem.EcosystemRef) error { destroyed++; return nil },
	}
	uc := newPhaseBootUseCase(repo, eco)
	if _, err := uc.Execute(context.Background(), Command{EnvironmentID: "env-1"}); err != nil {
		t.Fatal(err)
	}
	last := writes[len(writes)-1]
	if destroyed != 0 || last.Status != domainenvironment.StatusRunning || last.AppStatus != domainenvironment.AppStatusError {
		t.Fatalf("destroyed=%d last=%+v", destroyed, last)
	}
}

func TestProvisionFailureStillDestroysAndMarksInfrastructureError(t *testing.T) {
	var writes []domainenvironment.Environment
	destroyed := 0
	repo := tolerantRepo(&writes)
	eco := &testutil.MockEcosystem{
		ProvisionFunc: func(context.Context, ecosystem.Spec) (ecosystem.Provisioned, error) {
			return ecosystem.Provisioned{Ref: "partial-eco"}, errors.New("provider unavailable")
		},
		DestroyFunc: func(_ context.Context, ref ecosystem.EcosystemRef) error {
			if ref != "partial-eco" {
				t.Fatalf("destroy ref = %q", ref)
			}
			destroyed++
			return nil
		},
	}
	uc := newPhaseBootUseCase(repo, eco)
	if _, err := uc.Execute(context.Background(), Command{EnvironmentID: "env-1"}); err == nil {
		t.Fatal("expected infrastructure failure")
	}
	last := writes[len(writes)-1]
	if destroyed != 1 || last.Status != domainenvironment.StatusError || last.AppStatus != "" {
		t.Fatalf("destroyed=%d last=%+v", destroyed, last)
	}
}

func TestRetryAppRerunsSetupAndReadinessInExistingUnit(t *testing.T) {
	readinessChecks := 0
	repo := &testutil.MockEnvironmentRepository{
		GetByIDFn: func(_ context.Context, id string) (*domainenvironment.Environment, error) {
			return &domainenvironment.Environment{ID: id, TicketID: "tkt-1", ProjectID: "proj-1", Branch: "main", Status: domainenvironment.StatusRunning}, nil
		},
		ListEndpointsByEnvironmentIDFn: func(context.Context, string) ([]domainenvironment.Endpoint, error) {
			return []domainenvironment.Endpoint{{ContainerName: "repo", ContainerRef: "unit-1"}}, nil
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
				readinessChecks++
				return ecosystem.ExecResult{Stdout: "wildcard\n"}, nil
			}
			return bootExecSuccess(ctx, ref, cmd)
		},
	}
	uc := newPhaseBootUseCase(repo, eco)
	setup := &countingSetup{}
	uc.shellSteps = setup

	if err := uc.RetryApp(context.Background(), "env-1"); err != nil {
		t.Fatal(err)
	}
	if setup.calls != 1 || readinessChecks != 1 {
		t.Fatalf("setup calls=%d readiness checks=%d", setup.calls, readinessChecks)
	}
}
