package destroy_test

import (
	"context"
	"testing"

	"naokiagents/service/core/application/interfaces"
	destroyenvironment "naokiagents/service/core/application/usecases/orchestrator/resources/environments/destroy"
	domainenvironment "naokiagents/service/core/domain/environment"
)

type fakeLifecycle struct{}

func (fakeLifecycle) Provision(context.Context, interfaces.EnvironmentProvisionRequest) (*domainenvironment.Environment, error) {
	return nil, nil
}

func (fakeLifecycle) Teardown(_ context.Context, environmentID string) (interfaces.EnvironmentTeardownResult, error) {
	return interfaces.EnvironmentTeardownResult{EnvironmentID: environmentID, Status: "STOPPED"}, nil
}

func TestExecute_HappyPath(t *testing.T) {
	uc := destroyenvironment.NewUseCase(fakeLifecycle{})
	resp, err := uc.Execute(context.Background(), destroyenvironment.Command{EnvironmentID: "env-1"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.ID != "env-1" || resp.Status != "STOPPED" {
		t.Fatalf("resp = %+v", resp)
	}
}

func TestExecute_RequiresEnvironmentID(t *testing.T) {
	uc := destroyenvironment.NewUseCase(fakeLifecycle{})
	_, err := uc.Execute(context.Background(), destroyenvironment.Command{})
	if err == nil {
		t.Fatal("expected error for missing id")
	}
}

func TestNewUseCase_PanicsWithoutLifecycle(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic")
		}
	}()
	destroyenvironment.NewUseCase(nil)
}
