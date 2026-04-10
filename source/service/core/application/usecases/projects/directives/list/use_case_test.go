package list_test

import (
	"context"
	"errors"
	"testing"

	listdirectives "naokiagents/service/core/application/usecases/projects/directives/list"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/organization"
	"naokiagents/service/core/domain/project"
)

func orgFound() *testutil.MockOrganizationRepository {
	return &testutil.MockOrganizationRepository{
		GetByAccountIDFn: func(_ context.Context, _ string) (*organization.Organization, error) {
			return &organization.Organization{ID: "org-1"}, nil
		},
	}
}

func TestExecute_NoFilter(t *testing.T) {
	projects := &testutil.MockProjectRepository{
		GetByNameFn: func(_ context.Context, _, _ string) (*project.Project, error) {
			return &project.Project{ID: "p-1"}, nil
		},
		ListDirectivesFn: func(_ context.Context, _ string, kind *project.DirectiveKind) ([]project.Directive, error) {
			if kind != nil {
				t.Errorf("expected nil kind filter, got %v", *kind)
			}
			return []project.Directive{
				{Kind: project.DirectiveCommand, Name: "build", Content: "make"},
				{Kind: project.DirectiveRule, Name: "no-push", Content: "no force push"},
			}, nil
		},
	}
	uc := listdirectives.NewUseCase(orgFound(), projects)

	resp, err := uc.Execute(context.Background(), listdirectives.Command{
		AccountID: "a-1", ProjectName: "my-project", Kind: nil,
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
		GetByNameFn: func(_ context.Context, _, _ string) (*project.Project, error) {
			return &project.Project{ID: "p-1"}, nil
		},
		ListDirectivesFn: func(_ context.Context, _ string, k *project.DirectiveKind) ([]project.Directive, error) {
			if k == nil || *k != project.DirectiveCommand {
				t.Errorf("expected COMMAND kind filter")
			}
			return []project.Directive{
				{Kind: project.DirectiveCommand, Name: "build", Content: "make"},
			}, nil
		},
	}
	uc := listdirectives.NewUseCase(orgFound(), projects)

	resp, err := uc.Execute(context.Background(), listdirectives.Command{
		AccountID: "a-1", ProjectName: "my-project", Kind: &kind,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Directives) != 1 {
		t.Fatalf("len(Directives) = %d, want 1", len(resp.Directives))
	}
}

func TestExecute_OrgLookupError(t *testing.T) {
	orgs := &testutil.MockOrganizationRepository{
		GetByAccountIDFn: func(_ context.Context, _ string) (*organization.Organization, error) {
			return nil, errors.New("db connection lost")
		},
	}
	uc := listdirectives.NewUseCase(orgs, &testutil.MockProjectRepository{})

	_, err := uc.Execute(context.Background(), listdirectives.Command{
		AccountID: "a-1", ProjectName: "my-project",
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestExecute_OrgNotFound(t *testing.T) {
	orgs := &testutil.MockOrganizationRepository{
		GetByAccountIDFn: func(_ context.Context, _ string) (*organization.Organization, error) {
			return nil, nil
		},
	}
	uc := listdirectives.NewUseCase(orgs, &testutil.MockProjectRepository{})

	_, err := uc.Execute(context.Background(), listdirectives.Command{
		AccountID: "a-1", ProjectName: "my-project",
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestExecute_GetByNameError(t *testing.T) {
	projects := &testutil.MockProjectRepository{
		GetByNameFn: func(_ context.Context, _, _ string) (*project.Project, error) {
			return nil, errors.New("db error")
		},
	}
	uc := listdirectives.NewUseCase(orgFound(), projects)

	_, err := uc.Execute(context.Background(), listdirectives.Command{
		AccountID: "a-1", ProjectName: "my-project",
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestExecute_ProjectNotFound(t *testing.T) {
	projects := &testutil.MockProjectRepository{
		GetByNameFn: func(_ context.Context, _, _ string) (*project.Project, error) {
			return nil, nil
		},
	}
	uc := listdirectives.NewUseCase(orgFound(), projects)

	_, err := uc.Execute(context.Background(), listdirectives.Command{
		AccountID: "a-1", ProjectName: "missing",
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestExecute_ListFails(t *testing.T) {
	projects := &testutil.MockProjectRepository{
		GetByNameFn: func(_ context.Context, _, _ string) (*project.Project, error) {
			return &project.Project{ID: "p-1"}, nil
		},
		ListDirectivesFn: func(_ context.Context, _ string, _ *project.DirectiveKind) ([]project.Directive, error) {
			return nil, errors.New("db error")
		},
	}
	uc := listdirectives.NewUseCase(orgFound(), projects)

	_, err := uc.Execute(context.Background(), listdirectives.Command{
		AccountID: "a-1", ProjectName: "my-project",
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}
