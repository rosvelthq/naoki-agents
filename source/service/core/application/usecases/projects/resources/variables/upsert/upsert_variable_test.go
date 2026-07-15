package upsert_test

import (
	"context"
	"errors"
	"testing"

	"naokiagents/service/core/application/usecases/projects/resources/variables/library/variablestest"
	"naokiagents/service/core/application/usecases/projects/resources/variables/upsert"
	"naokiagents/service/core/domain/variable"
)

func TestExecute_HappyPath(t *testing.T) {
	var got variable.Variable
	var gotTargets []variable.ValueTarget
	uc := upsert.NewUseCase(&variablestest.FakeProjects{}, &variablestest.FakeLinks{}, &variablestest.FakeVars{
		UpsertFn: func(_ context.Context, v variable.Variable, targets []variable.ValueTarget) error {
			got = v
			gotTargets = targets
			return nil
		},
	})
	resp, err := uc.Execute(context.Background(), upsert.Command{
		ProjectID: "p", RepositoryID: "r", Name: "NODE_ENV", Value: "production",
		ValueTarget: "development",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Name != "NODE_ENV" || resp.Value != "production" || resp.Sensitive || resp.ValueTarget != "development" {
		t.Fatalf("resp = %+v", resp)
	}
	if got.Name != "NODE_ENV" || len(gotTargets) != 1 || gotTargets[0] != variable.ValueTargetDevelopment {
		t.Fatalf("upsert args = %+v %+v", got, gotTargets)
	}
}

func TestExecute_UnlinkedRepository(t *testing.T) {
	uc := upsert.NewUseCase(&variablestest.FakeProjects{}, &variablestest.FakeLinks{
		ExistsFn: func(context.Context, string, string) (bool, error) { return false, nil },
	}, &variablestest.FakeVars{})
	_, err := uc.Execute(context.Background(), upsert.Command{
		ProjectID: "p", RepositoryID: "r", Name: "NODE_ENV", Value: "x", ValueTarget: "development",
	})
	if !errors.Is(err, variable.ErrRepositoryNotLinked) {
		t.Fatalf("want ErrRepositoryNotLinked, got %v", err)
	}
}

func TestExecute_RequiresValueTarget(t *testing.T) {
	uc := upsert.NewUseCase(&variablestest.FakeProjects{}, &variablestest.FakeLinks{}, &variablestest.FakeVars{})
	_, err := uc.Execute(context.Background(), upsert.Command{
		ProjectID: "p", RepositoryID: "r", Name: "NODE_ENV", Value: "x",
	})
	if err == nil {
		t.Fatal("expected error for missing value_target")
	}
}

func TestExecute_SensitiveOneWayPropagates(t *testing.T) {
	uc := upsert.NewUseCase(&variablestest.FakeProjects{}, &variablestest.FakeLinks{}, &variablestest.FakeVars{
		UpsertFn: func(context.Context, variable.Variable, []variable.ValueTarget) error {
			return variable.ErrSensitiveOneWay
		},
	})
	_, err := uc.Execute(context.Background(), upsert.Command{
		ProjectID: "p", RepositoryID: "r", Name: "API_KEY", Value: "x", ValueTarget: "development",
	})
	if !errors.Is(err, variable.ErrSensitiveOneWay) {
		t.Fatalf("want ErrSensitiveOneWay, got %v", err)
	}
}
