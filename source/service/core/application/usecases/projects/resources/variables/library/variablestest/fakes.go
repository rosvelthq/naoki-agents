// Package variablestest provides fakes for variables/* use-case tests.
package variablestest

import (
	"context"
	"errors"

	"naokiagents/service/core/domain/project"
	"naokiagents/service/core/domain/variable"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
)

type FakeProjects struct {
	GetByIDFn func(ctx context.Context, projectID string) (*project.Project, error)
}

var _ output.ProjectRepository = (*FakeProjects)(nil)

func (f *FakeProjects) Create(context.Context, project.Project) (string, error) {
	return "", errors.New("not implemented")
}
func (f *FakeProjects) GetByID(ctx context.Context, projectID string) (*project.Project, error) {
	if f.GetByIDFn != nil {
		return f.GetByIDFn(ctx, projectID)
	}
	return &project.Project{ID: projectID, Name: "p", OrganizationID: "org-1"}, nil
}
func (f *FakeProjects) List(context.Context, int, int) ([]project.Summary, int, error) {
	return nil, 0, errors.New("not implemented")
}
func (f *FakeProjects) Update(context.Context, string, string) error { return nil }
func (f *FakeProjects) Delete(context.Context, string) error         { return nil }
func (f *FakeProjects) CountByOrganization(context.Context, string) (int64, error) {
	return 0, nil
}

type FakeLinks struct {
	ExistsFn func(ctx context.Context, projectID, repositoryID string) (bool, error)
}

var _ output.VCSRepositoryLinkRepository = (*FakeLinks)(nil)

func (f *FakeLinks) Create(context.Context, vcs.RepositoryLink) (string, error) {
	return "", errors.New("not implemented")
}
func (f *FakeLinks) ListByProject(context.Context, string) ([]vcs.RepositoryLink, error) {
	return nil, nil
}
func (f *FakeLinks) ListByProjectWithRepo(context.Context, string) ([]vcs.RepositoryLinkWithRepo, error) {
	return nil, nil
}
func (f *FakeLinks) GetByID(context.Context, string) (*vcs.RepositoryLink, error) {
	return nil, nil
}
func (f *FakeLinks) Remove(context.Context, string) error { return nil }
func (f *FakeLinks) ExistsByProjectAndRepository(ctx context.Context, projectID, repositoryID string) (bool, error) {
	if f.ExistsFn != nil {
		return f.ExistsFn(ctx, projectID, repositoryID)
	}
	return true, nil
}
func (f *FakeLinks) GetProjectIDByRepositoryID(context.Context, string) (string, error) {
	return "", nil
}
func (f *FakeLinks) UpdateDefaultBranch(context.Context, string, string) error  { return nil }
func (f *FakeLinks) CountByOrganization(context.Context, string) (int64, error) { return 0, nil }
func (f *FakeLinks) ListProjectIDsByRepositoryID(context.Context, string) ([]string, error) {
	return nil, nil
}

type FakeVars struct {
	ListFn   func(ctx context.Context, projectID, repositoryID string) ([]variable.Variable, error)
	UpsertFn func(ctx context.Context, v variable.Variable, targets []variable.ValueTarget) error
	DeleteFn func(ctx context.Context, projectID, repositoryID, name string, target variable.ValueTarget) error
	GetFn    func(ctx context.Context, projectID, repositoryID, name string, target variable.ValueTarget) (*variable.Variable, error)
}

var _ output.VariableRepository = (*FakeVars)(nil)

func (f *FakeVars) ListByRepo(ctx context.Context, projectID, repositoryID string) ([]variable.Variable, error) {
	if f.ListFn != nil {
		return f.ListFn(ctx, projectID, repositoryID)
	}
	return nil, nil
}
func (f *FakeVars) GetByName(ctx context.Context, projectID, repositoryID, name string, target variable.ValueTarget) (*variable.Variable, error) {
	if f.GetFn != nil {
		return f.GetFn(ctx, projectID, repositoryID, name, target)
	}
	return nil, nil
}
func (f *FakeVars) Upsert(ctx context.Context, v variable.Variable, targets []variable.ValueTarget) error {
	if f.UpsertFn != nil {
		return f.UpsertFn(ctx, v, targets)
	}
	return nil
}
func (f *FakeVars) Delete(ctx context.Context, projectID, repositoryID, name string, target variable.ValueTarget) error {
	if f.DeleteFn != nil {
		return f.DeleteFn(ctx, projectID, repositoryID, name, target)
	}
	return nil
}
func (f *FakeVars) ResolveInjectMap(context.Context, string, string, variable.ValueTarget, string) (map[string]string, error) {
	return map[string]string{}, nil
}
