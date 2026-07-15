package list_test

import (
	"context"
	"testing"

	"naokiagents/service/core/application/usecases/projects/resources/variables/library/variablestest"
	"naokiagents/service/core/application/usecases/projects/resources/variables/list"
	"naokiagents/service/core/domain/project"
	"naokiagents/service/core/domain/variable"
)

func TestExecute_HappyPath_MasksSensitive(t *testing.T) {
	vars := &variablestest.FakeVars{
		ListFn: func(_ context.Context, _, _ string) ([]variable.Variable, error) {
			return []variable.Variable{
				{Name: "FOO", Value: "1", ValueTarget: variable.ValueTargetDevelopment},
				{Name: "SECRET", Sensitive: true, Reference: "ref-1", ValueTarget: variable.ValueTargetPreview},
			}, nil
		},
	}
	uc := list.NewUseCase(&variablestest.FakeProjects{}, &variablestest.FakeLinks{}, vars)

	resp, err := uc.Execute(context.Background(), list.Command{ProjectID: "p", RepositoryID: "r"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Variables) != 2 {
		t.Fatalf("got %d vars", len(resp.Variables))
	}
	if resp.Variables[0].Name != "FOO" || resp.Variables[0].Value != "1" || resp.Variables[0].Sensitive {
		t.Fatalf("FOO = %+v", resp.Variables[0])
	}
	if resp.Variables[1].Name != "SECRET" || resp.Variables[1].Value != "" || !resp.Variables[1].Sensitive {
		t.Fatalf("SECRET = %+v", resp.Variables[1])
	}
}

func TestExecute_ProjectNotFound(t *testing.T) {
	uc := list.NewUseCase(&variablestest.FakeProjects{
		GetByIDFn: func(context.Context, string) (*project.Project, error) { return nil, nil },
	}, &variablestest.FakeLinks{}, &variablestest.FakeVars{})
	if _, err := uc.Execute(context.Background(), list.Command{ProjectID: "p", RepositoryID: "r"}); err == nil {
		t.Fatal("expected error")
	}
}
