package list_test

import (
	"context"
	"errors"
	"testing"

	listprojects "naokiagents/service/core/application/usecases/projects/resources/projects/list"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/project"
)

func TestExecute_HappyPath(t *testing.T) {
	projects := &testutil.MockProjectRepository{
		ListFn: func(_ context.Context, _ string, _, _ int) ([]project.Summary, int, error) {
			return []project.Summary{
				{ID: "pa", Name: "proj-a", Repositories: 2},
				{ID: "pb", Name: "proj-b", Repositories: 0},
			}, 2, nil
		},
	}
	uc := listprojects.NewUseCase(projects)

	resp, err := uc.Execute(context.Background(), listprojects.Command{OrganizationID: "org-1"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Items) != 2 {
		t.Fatalf("len(Items) = %d, want 2", len(resp.Items))
	}
	if resp.Items[0].ID != "pa" {
		t.Errorf("Items[0].ID = %q, want %q", resp.Items[0].ID, "pa")
	}
	if resp.Items[0].Name != "proj-a" {
		t.Errorf("Items[0].Name = %q, want %q", resp.Items[0].Name, "proj-a")
	}
	if resp.Items[0].Repositories != 2 {
		t.Errorf("Items[0].Repositories = %d, want 2", resp.Items[0].Repositories)
	}
}

func TestExecute_EmptyList(t *testing.T) {
	projects := &testutil.MockProjectRepository{
		ListFn: func(_ context.Context, _ string, _, _ int) ([]project.Summary, int, error) {
			return []project.Summary{}, 0, nil
		},
	}
	uc := listprojects.NewUseCase(projects)

	resp, err := uc.Execute(context.Background(), listprojects.Command{OrganizationID: "org-1"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Items) != 0 {
		t.Errorf("len(Items) = %d, want 0", len(resp.Items))
	}
}

func TestExecute_ListFails(t *testing.T) {
	projects := &testutil.MockProjectRepository{
		ListFn: func(_ context.Context, _ string, _, _ int) ([]project.Summary, int, error) {
			return nil, 0, errors.New("db error")
		},
	}
	uc := listprojects.NewUseCase(projects)

	_, err := uc.Execute(context.Background(), listprojects.Command{OrganizationID: "org-1"})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}
