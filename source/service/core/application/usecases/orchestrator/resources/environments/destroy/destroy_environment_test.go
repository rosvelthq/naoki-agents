package destroy_test

import (
	"context"
	"errors"
	"testing"

	"naokiagents/service/core/application/interfaces"
	destroyenvironment "naokiagents/service/core/application/usecases/orchestrator/resources/environments/destroy"
	domainenvironment "naokiagents/service/core/domain/environment"
)

type fakeLifecycle struct {
	requested  []interfaces.EnvironmentTeardownRequest
	requestErr error
	tornDown   []string
}

func (fakeLifecycle) Provision(context.Context, interfaces.EnvironmentProvisionRequest) (*domainenvironment.Environment, error) {
	return nil, nil
}

func (fakeLifecycle) ProvisionBooting(context.Context, interfaces.EnvironmentProvisionRequest) (*domainenvironment.Environment, error) {
	return nil, nil
}

func (f *fakeLifecycle) RequestTeardown(_ context.Context, req interfaces.EnvironmentTeardownRequest) (interfaces.EnvironmentTeardownResult, error) {
	if f.requestErr != nil {
		return interfaces.EnvironmentTeardownResult{}, f.requestErr
	}
	f.requested = append(f.requested, req)
	return interfaces.EnvironmentTeardownResult{EnvironmentID: req.EnvironmentID, Status: "RUNNING"}, nil
}

func (f *fakeLifecycle) Teardown(_ context.Context, environmentID string) (interfaces.EnvironmentTeardownResult, error) {
	f.tornDown = append(f.tornDown, environmentID)
	return interfaces.EnvironmentTeardownResult{EnvironmentID: environmentID, Status: "STOPPED"}, nil
}

func TestExecute_EnqueuesTeardownInsteadOfBlocking(t *testing.T) {
	life := &fakeLifecycle{}
	uc := destroyenvironment.NewUseCase(life)

	resp, err := uc.Execute(context.Background(), destroyenvironment.Command{EnvironmentID: "env-1"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.ID != "env-1" || resp.Status != "RUNNING" {
		t.Fatalf("resp = %+v", resp)
	}
	if len(life.requested) != 1 || life.requested[0].EnvironmentID != "env-1" {
		t.Fatalf("requested = %+v", life.requested)
	}
	if life.requested[0].Reboot {
		t.Fatal("destroy must not request a reboot")
	}
	// The provider wait outlives the request deadline; doing it inline is what
	// stranded rows as RUNNING against infrastructure that was already gone.
	if len(life.tornDown) != 0 {
		t.Fatalf("teardown must not run inline: %v", life.tornDown)
	}
}

func TestExecute_PropagatesEnqueueFailure(t *testing.T) {
	uc := destroyenvironment.NewUseCase(&fakeLifecycle{requestErr: errors.New("queue down")})
	if _, err := uc.Execute(context.Background(), destroyenvironment.Command{EnvironmentID: "env-1"}); err == nil {
		t.Fatal("expected error")
	}
}

func TestExecute_RequiresEnvironmentID(t *testing.T) {
	uc := destroyenvironment.NewUseCase(&fakeLifecycle{})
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
