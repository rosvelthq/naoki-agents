package boot_test

import (
	"context"
	"testing"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/services/environments/environmentimages"
	"naokiagents/service/core/application/services/jobdispatch"
	declaredreqs "naokiagents/service/core/application/services/projects"
	resolverepofile "naokiagents/service/core/application/services/workspace"
	bootenvironment "naokiagents/service/core/application/usecases/orchestrator/capabilities/environments/boot"
	"naokiagents/service/core/application/usecases/testutil"
)

func TestExecute_RequiresEnvironmentID(t *testing.T) {
	uc := bootenvironment.NewUseCase(
		bootenvironment.Config{},
		&testutil.MockEnvironmentRepository{},
		&testutil.MockTicketRepository{},
		&testutil.MockTicketTrackerRepository{},
		&testutil.MockVCSRepositoryLinkRepository{},
		&testutil.MockVCSInstallationRepository{},
		&testutil.MockVCSProviderRegistry{},
		&testutil.MockRepoImageBuildRepository{},
		stubWorkspace{}, &testutil.MockNaokifileParser{},
		stubProjects{}, &testutil.MockEcosystem{}, stubShellSteps{}, nil,
		environmentimages.NewService(&testutil.MockImageBuilder{}, &testutil.MockRepoImageBuildRepository{}, &testutil.MockJobQueue{}, jobdispatch.New(&testutil.MockJobQueue{}, nil)),
	)

	_, err := uc.Execute(context.Background(), bootenvironment.Command{})
	if err == nil {
		t.Fatal("expected error for missing environment_id")
	}
}

func TestNewUseCase_PanicsWithoutRequiredDeps(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic for nil environment repository")
		}
	}()
	bootenvironment.NewUseCase(bootenvironment.Config{}, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
}

type stubWorkspace struct{}

func (stubWorkspace) Resolve(context.Context, string) (*resolverepofile.ResolvedFile, error) {
	return nil, nil
}

type stubProjects struct{}

func (stubProjects) AggregateDeclared(context.Context, string, string, string) (*declaredreqs.DeclaredView, error) {
	return nil, nil
}

func (stubProjects) ResolveRuntime(context.Context, declaredreqs.ResolveRuntimeInput) (*declaredreqs.ResolvedRuntime, error) {
	return nil, nil
}

type stubShellSteps struct{}

func (stubShellSteps) Execute(context.Context, interfaces.WorkspaceShellStepsRequest) (interfaces.WorkspaceShellStepsResult, error) {
	return interfaces.WorkspaceShellStepsResult{}, nil
}
