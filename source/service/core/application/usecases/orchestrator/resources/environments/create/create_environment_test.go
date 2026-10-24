package create_test

import (
	"context"
	"testing"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/services/environments/environmentimages"
	"naokiagents/service/core/application/services/jobdispatch"
	declaredreqs "naokiagents/service/core/application/services/projects"
	resolverepofile "naokiagents/service/core/application/services/workspace"
	createenvironment "naokiagents/service/core/application/usecases/orchestrator/resources/environments/create"
	"naokiagents/service/core/application/usecases/testutil"
	domainenvironment "naokiagents/service/core/domain/environment"
)

func TestExecute_RequiresTicketID(t *testing.T) {
	uc := createenvironment.NewUseCase(
		createenvironment.Config{},
		&testutil.MockTicketRepository{},
		&testutil.MockTicketTrackerRepository{},
		&testutil.MockVCSRepositoryLinkRepository{},
		&testutil.MockVCSInstallationRepository{},
		&testutil.MockVCSProviderRegistry{},
		&testutil.MockRepoImageBuildRepository{},
		stubWorkspace{}, &testutil.MockNaokifileParser{},
		stubProjects{}, stubLifecycle{},
		environmentimages.NewService(&testutil.MockImageBuilder{}, &testutil.MockRepoImageBuildRepository{}, &testutil.MockJobQueue{}, jobdispatch.New(&testutil.MockJobQueue{}, nil)),
	)
	_, err := uc.Execute(context.Background(), createenvironment.Command{})
	if err == nil {
		t.Fatal("expected error for missing ticket_id")
	}
}

func TestNewUseCase_PanicsWithoutLifecycle(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic")
		}
	}()
	createenvironment.NewUseCase(
		createenvironment.Config{},
		&testutil.MockTicketRepository{},
		&testutil.MockTicketTrackerRepository{},
		&testutil.MockVCSRepositoryLinkRepository{},
		&testutil.MockVCSInstallationRepository{},
		&testutil.MockVCSProviderRegistry{},
		&testutil.MockRepoImageBuildRepository{},
		stubWorkspace{}, &testutil.MockNaokifileParser{},
		stubProjects{}, nil,
		environmentimages.NewService(&testutil.MockImageBuilder{}, &testutil.MockRepoImageBuildRepository{}, &testutil.MockJobQueue{}, jobdispatch.New(&testutil.MockJobQueue{}, nil)),
	)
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

type stubLifecycle struct{}

func (stubLifecycle) Provision(context.Context, interfaces.EnvironmentProvisionRequest) (*domainenvironment.Environment, error) {
	return nil, nil
}

func (stubLifecycle) ProvisionBooting(context.Context, interfaces.EnvironmentProvisionRequest) (*domainenvironment.Environment, error) {
	return nil, nil
}

func (stubLifecycle) RequestTeardown(context.Context, interfaces.EnvironmentTeardownRequest) (interfaces.EnvironmentTeardownResult, error) {
	return interfaces.EnvironmentTeardownResult{}, nil
}

func (stubLifecycle) Teardown(context.Context, string) (interfaces.EnvironmentTeardownResult, error) {
	return interfaces.EnvironmentTeardownResult{}, nil
}
