package list_test

import (
	"context"
	"testing"

	"naokiagents/service/core/application/usecases/projects/resources/envs/library/envstest"
	"naokiagents/service/core/application/usecases/projects/resources/envs/list"
	"naokiagents/service/core/domain/project"
	"naokiagents/service/core/domain/projectenv"
)

func TestExecute_HappyPath_SortsByName(t *testing.T) {
	envs := &envstest.FakeEnvs{
		ListFn: func(_ context.Context, _ string) ([]projectenv.Env, error) {
			return []projectenv.Env{
				{Name: "FOO", Value: "1"},
				{Name: "BAR", Value: "2"},
			}, nil
		},
	}
	uc := list.NewUseCase(&envstest.FakeProjects{}, envs)

	resp, err := uc.Execute(context.Background(), list.Command{OrganizationID: "o", ProjectID: "p"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Envs) != 2 || resp.Envs[0].Name != "BAR" || resp.Envs[1].Name != "FOO" {
		t.Fatalf("unexpected order: %+v", resp.Envs)
	}
}

func TestExecute_ProjectNotFound(t *testing.T) {
	uc := list.NewUseCase(&envstest.FakeProjects{
		GetByIDFn: func(context.Context, string, string) (*project.Project, error) {
			return nil, nil
		},
	}, &envstest.FakeEnvs{})

	if _, err := uc.Execute(context.Background(), list.Command{OrganizationID: "o", ProjectID: "p"}); err == nil {
		t.Fatal("expected error")
	}
}
