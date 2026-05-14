// Package secretstest provides fakes for secrets/* use-case tests.
package secretstest

import (
	"context"
	"errors"

	"naokiagents/service/core/domain/project"
	"naokiagents/service/core/domain/projectenv"
	"naokiagents/service/core/ports/output"
)

type FakeProjects struct {
	GetByIDFn func(ctx context.Context, organizationID, projectID string) (*project.Project, error)
}

var _ output.ProjectRepository = (*FakeProjects)(nil)

func (f *FakeProjects) Create(context.Context, project.Project) (string, error) {
	return "", errors.New("not implemented")
}
func (f *FakeProjects) GetByID(ctx context.Context, organizationID, projectID string) (*project.Project, error) {
	if f.GetByIDFn != nil {
		return f.GetByIDFn(ctx, organizationID, projectID)
	}
	return &project.Project{ID: projectID, Name: "p", OrganizationID: organizationID}, nil
}
func (f *FakeProjects) GetOrgIDByProjectID(_ context.Context, projectID string) (string, error) {
	return "org-1", nil
}
func (f *FakeProjects) List(context.Context, string, int, int) ([]project.Summary, int, error) {
	return nil, 0, errors.New("not implemented")
}
func (f *FakeProjects) Delete(context.Context, string, string) error { return nil }
func (f *FakeProjects) UpsertDirectives(context.Context, []project.Directive) error {
	return nil
}
func (f *FakeProjects) ListDirectives(context.Context, string, *project.DirectiveKind, int, int) ([]project.Directive, int, error) {
	return nil, 0, nil
}
func (f *FakeProjects) RemoveDirective(context.Context, string, string) error { return nil }

type FakeVault struct {
	ListFn    func(ctx context.Context, projectID string) ([]projectenv.SecretMetadata, error)
	ResolveFn func(ctx context.Context, projectID string, refs []string) (output.ResolveResult, error)
	PutFn     func(ctx context.Context, projectID, name, reference, value string) error
	DeleteFn  func(ctx context.Context, projectID, name string) error
}

var _ output.ProjectSecretVault = (*FakeVault)(nil)

func (f *FakeVault) ListMetadata(ctx context.Context, projectID string) ([]projectenv.SecretMetadata, error) {
	if f.ListFn != nil {
		return f.ListFn(ctx, projectID)
	}
	return nil, nil
}
func (f *FakeVault) Resolve(ctx context.Context, projectID string, refs []string) (output.ResolveResult, error) {
	if f.ResolveFn != nil {
		return f.ResolveFn(ctx, projectID, refs)
	}
	return output.ResolveResult{}, nil
}
func (f *FakeVault) Put(ctx context.Context, projectID, name, reference, value string) error {
	if f.PutFn != nil {
		return f.PutFn(ctx, projectID, name, reference, value)
	}
	return nil
}
func (f *FakeVault) Delete(ctx context.Context, projectID, name string) error {
	if f.DeleteFn != nil {
		return f.DeleteFn(ctx, projectID, name)
	}
	return nil
}
