package delete_test

import (
	"context"
	"testing"

	"naokiagents/service/core/application/usecases/projects/resources/variables/delete"
	"naokiagents/service/core/application/usecases/projects/resources/variables/library/variablestest"
	"naokiagents/service/core/domain/variable"
)

func TestExecute_HappyPath(t *testing.T) {
	called := false
	uc := delete.NewUseCase(&variablestest.FakeProjects{}, &variablestest.FakeLinks{}, &variablestest.FakeVars{
		DeleteFn: func(_ context.Context, projectID, repositoryID, name string, target variable.ValueTarget) error {
			called = true
			if projectID != "p" || repositoryID != "r" || name != "FOO" || target != variable.ValueTargetPreview {
				t.Fatalf("unexpected args %s %s %s %s", projectID, repositoryID, name, target)
			}
			return nil
		},
	})
	if _, err := uc.Execute(context.Background(), delete.Command{
		ProjectID: "p", RepositoryID: "r", Name: "FOO", ValueTarget: "preview",
	}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !called {
		t.Fatal("delete not called")
	}
}
