package list_test

import (
	"context"
	"errors"
	"testing"

	listdirectives "naokiagents/service/core/application/usecases/projects/directives/list"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/project"
)

func TestExecute_NoFilter(t *testing.T) {
	projects := &testutil.MockProjectRepository{
		GetByIDFn: func(_ context.Context, _, _ string) (*project.Project, error) {
			return &project.Project{ID: "p-1"}, nil
		},
		ListDirectivesFn: func(_ context.Context, _ string, kind *project.DirectiveKind, _, _ int) ([]project.Directive, int, error) {
			if kind != nil {
				t.Errorf("expected nil kind filter, got %v", *kind)
			}
			return []project.Directive{
				{ID: "d-1", Kind: project.DirectiveCommand, Name: "build", Content: "make"},
				{ID: "d-2", Kind: project.DirectiveRule, Name: "no-push", Content: "no force push"},
			}, 2, nil
		},
	}
	uc := listdirectives.NewUseCase(projects)

	resp, err := uc.Execute(context.Background(), listdirectives.Command{
		OrganizationID: "org-1", ProjectID: "p-1", Kind: nil,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Directives) != 2 {
		t.Fatalf("len(Directives) = %d, want 2", len(resp.Directives))
	}
}

func TestExecute_WithKindFilter(t *testing.T) {
	kind := project.DirectiveCommand
	projects := &testutil.MockProjectRepository{
		GetByIDFn: func(_ context.Context, _, _ string) (*project.Project, error) {
			return &project.Project{ID: "p-1"}, nil
		},
		ListDirectivesFn: func(_ context.Context, _ string, k *project.DirectiveKind, _, _ int) ([]project.Directive, int, error) {
			if k == nil || *k != project.DirectiveCommand {
				t.Errorf("expected COMMAND kind filter")
			}
			return []project.Directive{
				{ID: "d-1", Kind: project.DirectiveCommand, Name: "build", Content: "make"},
			}, 1, nil
		},
	}
	uc := listdirectives.NewUseCase(projects)

	resp, err := uc.Execute(context.Background(), listdirectives.Command{
		OrganizationID: "org-1", ProjectID: "p-1", Kind: &kind,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Directives) != 1 {
		t.Fatalf("len(Directives) = %d, want 1", len(resp.Directives))
	}
}

func TestExecute_GetByIDError(t *testing.T) {
	projects := &testutil.MockProjectRepository{
		GetByIDFn: func(_ context.Context, _, _ string) (*project.Project, error) {
			return nil, errors.New("db error")
		},
	}
	uc := listdirectives.NewUseCase(projects)

	_, err := uc.Execute(context.Background(), listdirectives.Command{
		OrganizationID: "org-1", ProjectID: "p-1",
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
	uc := listdirectives.NewUseCase(projects)

	_, err := uc.Execute(context.Background(), listdirectives.Command{
		OrganizationID: "org-1", ProjectID: "missing",
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestExecute_ListFails(t *testing.T) {
	projects := &testutil.MockProjectRepository{
		GetByIDFn: func(_ context.Context, _, _ string) (*project.Project, error) {
			return &project.Project{ID: "p-1"}, nil
		},
		ListDirectivesFn: func(_ context.Context, _ string, _ *project.DirectiveKind, _, _ int) ([]project.Directive, int, error) {
			return nil, 0, errors.New("db error")
		},
	}
	uc := listdirectives.NewUseCase(projects)

	_, err := uc.Execute(context.Background(), listdirectives.Command{
		OrganizationID: "org-1", ProjectID: "p-1",
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}
