// Package mcpserverstest provides fakes for mcpservers/* use-case tests.
package mcpserverstest

import (
	"context"
	"errors"

	"naokiagents/service/core/domain/mcpserver"
	"naokiagents/service/core/domain/project"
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

type FakeRepo struct {
	ListAllFn        func(ctx context.Context) ([]mcpserver.MCPServer, error)
	ListForProjectFn func(ctx context.Context, projectID string) ([]mcpserver.MCPServer, error)
	ListOrgScopedFn  func(ctx context.Context) ([]mcpserver.MCPServer, error)
	GetByNameFn      func(ctx context.Context, name string) (*mcpserver.MCPServer, error)
	ResolveHeadersFn func(ctx context.Context, name string) (map[string]string, error)
	UpsertFn         func(ctx context.Context, s mcpserver.MCPServer) error
	DeleteFn         func(ctx context.Context, name string) error
	LinkProjectFn    func(ctx context.Context, serverID, projectID string) error
	UnlinkProjectFn  func(ctx context.Context, serverID, projectID string) error
	ProjectIDsForFn  func(ctx context.Context, serverID string) ([]string, error)
}

var _ output.MCPServerRepository = (*FakeRepo)(nil)

func (f *FakeRepo) ListAll(ctx context.Context) ([]mcpserver.MCPServer, error) {
	if f.ListAllFn != nil {
		return f.ListAllFn(ctx)
	}
	return nil, nil
}
func (f *FakeRepo) ListForProject(ctx context.Context, projectID string) ([]mcpserver.MCPServer, error) {
	if f.ListForProjectFn != nil {
		return f.ListForProjectFn(ctx, projectID)
	}
	return nil, nil
}
func (f *FakeRepo) ListOrgScoped(ctx context.Context) ([]mcpserver.MCPServer, error) {
	if f.ListOrgScopedFn != nil {
		return f.ListOrgScopedFn(ctx)
	}
	return nil, nil
}
func (f *FakeRepo) GetByName(ctx context.Context, name string) (*mcpserver.MCPServer, error) {
	if f.GetByNameFn != nil {
		return f.GetByNameFn(ctx, name)
	}
	return nil, nil
}
func (f *FakeRepo) ResolveHeaders(ctx context.Context, name string) (map[string]string, error) {
	if f.ResolveHeadersFn != nil {
		return f.ResolveHeadersFn(ctx, name)
	}
	return nil, nil
}
func (f *FakeRepo) Upsert(ctx context.Context, s mcpserver.MCPServer) error {
	if f.UpsertFn != nil {
		return f.UpsertFn(ctx, s)
	}
	return nil
}
func (f *FakeRepo) Delete(ctx context.Context, name string) error {
	if f.DeleteFn != nil {
		return f.DeleteFn(ctx, name)
	}
	return nil
}
func (f *FakeRepo) LinkProject(ctx context.Context, serverID, projectID string) error {
	if f.LinkProjectFn != nil {
		return f.LinkProjectFn(ctx, serverID, projectID)
	}
	return nil
}
func (f *FakeRepo) UnlinkProject(ctx context.Context, serverID, projectID string) error {
	if f.UnlinkProjectFn != nil {
		return f.UnlinkProjectFn(ctx, serverID, projectID)
	}
	return nil
}
func (f *FakeRepo) ProjectIDsFor(ctx context.Context, serverID string) ([]string, error) {
	if f.ProjectIDsForFn != nil {
		return f.ProjectIDsForFn(ctx, serverID)
	}
	return nil, nil
}
func (f *FakeRepo) CountByOrganization(context.Context, string) (int64, error) { return 0, nil }

