package reboot_test

import (
	"context"
	"testing"

	"naokiagents/service/core/application/interfaces"
	rebootenvironment "naokiagents/service/core/application/usecases/orchestrator/capabilities/environments/reboot"
	"naokiagents/service/core/application/usecases/testutil"
	domainenvironment "naokiagents/service/core/domain/environment"
)

func TestExecute_RequiresEnvironmentID(t *testing.T) {
	uc := rebootenvironment.NewUseCase(
		rebootenvironment.Config{},
		&testutil.MockEnvironmentRepository{},
		&testutil.MockEnvironmentsProvider{},
		stubLifecycle{},
		nil,
	)
	_, err := uc.Execute(context.Background(), rebootenvironment.Command{})
	if err == nil {
		t.Fatal("expected error for missing id")
	}
}

func TestNewUseCase_PanicsWithoutRepository(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic")
		}
	}()
	rebootenvironment.NewUseCase(rebootenvironment.Config{}, nil, &testutil.MockEnvironmentsProvider{}, stubLifecycle{}, nil)
}

type stubLifecycle struct{}

func (stubLifecycle) Provision(context.Context, interfaces.EnvironmentProvisionRequest) (*domainenvironment.Environment, error) {
	return nil, nil
}

func (stubLifecycle) Teardown(context.Context, string) (interfaces.EnvironmentTeardownResult, error) {
	return interfaces.EnvironmentTeardownResult{}, nil
}
