package get_test

import (
	"context"
	"testing"

	getenvironment "naokiagents/service/core/application/usecases/orchestrator/resources/environments/get"
	"naokiagents/service/core/application/usecases/testutil"
	domainenvironment "naokiagents/service/core/domain/environment"
)

func TestExecute_RequiresEnvironmentID(t *testing.T) {
	uc := getenvironment.NewUseCase(getenvironment.Config{}, &testutil.MockEnvironmentRepository{})
	_, err := uc.Execute(context.Background(), getenvironment.Command{})
	if err == nil {
		t.Fatal("expected error for missing id")
	}
}

func TestExecute_NotFound(t *testing.T) {
	uc := getenvironment.NewUseCase(getenvironment.Config{}, &testutil.MockEnvironmentRepository{})
	_, err := uc.Execute(context.Background(), getenvironment.Command{EnvironmentID: "missing"})
	if err == nil {
		t.Fatal("expected not found error")
	}
}

func TestExecute_HappyPath(t *testing.T) {
	repo := &testutil.MockEnvironmentRepository{
		GetByIDFn: func(_ context.Context, id string) (*domainenvironment.Environment, error) {
			return &domainenvironment.Environment{ID: id, Status: domainenvironment.StatusRunning}, nil
		},
	}
	uc := getenvironment.NewUseCase(getenvironment.Config{}, repo)
	resp, err := uc.Execute(context.Background(), getenvironment.Command{EnvironmentID: "env-1"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.ID != "env-1" {
		t.Fatalf("resp = %+v", resp)
	}
}

func TestNewUseCase_PanicsWithoutRepository(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic")
		}
	}()
	getenvironment.NewUseCase(getenvironment.Config{}, nil)
}
