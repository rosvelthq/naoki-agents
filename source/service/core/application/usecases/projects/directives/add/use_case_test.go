package add_test

import (
	"context"
	"errors"
	"testing"

	adddirectives "naokiagents/service/core/application/usecases/projects/directives/add"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/project"
)

func TestExecute_HappyPath(t *testing.T) {
	projects := &testutil.MockProjectRepository{
		GetByIDFn: func(_ context.Context, _, _ string) (*project.Project, error) {
			return &project.Project{ID: "p-1"}, nil
		},
		UpsertDirectivesFn: func(_ context.Context, dirs []project.Directive) error {
			for i := range dirs {
				dirs[i].ID = "d-new"
				if i > 0 {
					dirs[i].ID = "d-new-2"
				}
			}
			return nil
		},
	}
	uc := adddirectives.NewUseCase(projects)

	resp, err := uc.Execute(context.Background(), adddirectives.Command{
		OrganizationID: "org-1",
		ProjectID:      "p-1",
		Directives: []adddirectives.DirectiveRef{
			{Kind: project.DirectiveCommand, Name: "build", Content: "make build"},
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Directives) != 1 {
		t.Fatalf("len(Directives) = %d, want 1", len(resp.Directives))
	}
	if resp.Directives[0].Kind != "COMMAND" {
		t.Errorf("Kind = %q, want %q", resp.Directives[0].Kind, "COMMAND")
	}
	if resp.Directives[0].Name != "build" {
		t.Errorf("Name = %q, want %q", resp.Directives[0].Name, "build")
	}
	if resp.Directives[0].ID != "d-new" {
		t.Errorf("ID = %q, want %q", resp.Directives[0].ID, "d-new")
	}
}

func TestExecute_GetByIDError(t *testing.T) {
	projects := &testutil.MockProjectRepository{
		GetByIDFn: func(_ context.Context, _, _ string) (*project.Project, error) {
			return nil, errors.New("db error")
		},
	}
	uc := adddirectives.NewUseCase(projects)

	_, err := uc.Execute(context.Background(), adddirectives.Command{
		OrganizationID: "org-1", ProjectID: "p-1",
		Directives: []adddirectives.DirectiveRef{{Kind: project.DirectiveCommand, Name: "build", Content: "x"}},
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestExecute_ProjectNotFound(t *testing.T) {
	projects := &testutil.MockProjectRepository{
		GetByIDFn: func(_ context.Context, _, _ string) (*project.Project, error) {
			return nil, nil
		},
	}
	uc := adddirectives.NewUseCase(projects)

	_, err := uc.Execute(context.Background(), adddirectives.Command{
		OrganizationID: "org-1", ProjectID: "missing",
		Directives: []adddirectives.DirectiveRef{{Kind: project.DirectiveCommand, Name: "build", Content: "x"}},
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestExecute_UpsertFails(t *testing.T) {
	projects := &testutil.MockProjectRepository{
		GetByIDFn: func(_ context.Context, _, _ string) (*project.Project, error) {
			return &project.Project{ID: "p-1"}, nil
		},
		UpsertDirectivesFn: func(_ context.Context, _ []project.Directive) error {
			return errors.New("upsert failed")
		},
	}
	uc := adddirectives.NewUseCase(projects)

	_, err := uc.Execute(context.Background(), adddirectives.Command{
		OrganizationID: "org-1", ProjectID: "p-1",
		Directives: []adddirectives.DirectiveRef{{Kind: project.DirectiveCommand, Name: "build", Content: "x"}},
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}
