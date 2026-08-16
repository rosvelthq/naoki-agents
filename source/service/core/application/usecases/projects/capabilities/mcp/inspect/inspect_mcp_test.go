package inspect_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/usecases/projects/capabilities/mcp/inspect"
	"naokiagents/service/core/domain/project"
	"naokiagents/service/core/ports/output"
)

type fakeProjects struct{}

func (fakeProjects) Create(context.Context, project.Project) (string, error) { return "", nil }
func (fakeProjects) GetByID(_ context.Context, id string) (*project.Project, error) {
	return &project.Project{ID: id}, nil
}
func (fakeProjects) List(context.Context, int, int) ([]project.Summary, int, error) {
	return nil, 0, nil
}
func (fakeProjects) Update(context.Context, string, string) error { return nil }
func (fakeProjects) Delete(context.Context, string) error         { return nil }
func (fakeProjects) CountByOrganization(context.Context, string) (int64, error) {
	return 0, nil
}

type fakeServers struct {
	ep  output.MCPServerEndpoint
	err error
}

func (f fakeServers) ListForProject(context.Context, string, string) ([]interfaces.MCPServerInfo, error) {
	return nil, nil
}
func (f fakeServers) ListForOrg(context.Context, string) ([]interfaces.MCPServerInfo, error) {
	return nil, nil
}
func (f fakeServers) EndpointFor(context.Context, string, string, string) (output.MCPServerEndpoint, error) {
	return f.ep, f.err
}
func (f fakeServers) EndpointForCatalog(context.Context, string, string) (output.MCPServerEndpoint, error) {
	return f.ep, f.err
}

type fakeProvider struct {
	tools []output.MCPToolDescriptor
	err   error
}

func (f fakeProvider) ListTools(context.Context, output.MCPServerEndpoint) ([]output.MCPToolDescriptor, error) {
	return f.tools, f.err
}
func (f fakeProvider) CallTool(context.Context, output.MCPServerEndpoint, string, json.RawMessage) (output.MCPToolResult, error) {
	return output.MCPToolResult{}, nil
}

func TestInspect_Reachable(t *testing.T) {
	uc := inspect.NewUseCase(fakeProjects{}, fakeServers{ep: output.MCPServerEndpoint{Name: "api"}}, fakeProvider{
		tools: []output.MCPToolDescriptor{{Name: "greet"}},
	})
	resp, err := uc.Execute(context.Background(), inspect.Command{ProjectID: "p", Name: "api"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !resp.Reachable || len(resp.Tools) != 1 || resp.Tools[0].Name != "greet" {
		t.Fatalf("unexpected response: %+v", resp)
	}
}

func TestInspect_NeedsAuthorization(t *testing.T) {
	uc := inspect.NewUseCase(fakeProjects{}, fakeServers{err: interfaces.ErrMCPNeedsAuthorization}, fakeProvider{})
	resp, err := uc.Execute(context.Background(), inspect.Command{ProjectID: "p", Name: "api"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Reachable || resp.Status != "needs_authorization" {
		t.Fatalf("unexpected response: %+v", resp)
	}
}

func TestInspect_DialFailureReported(t *testing.T) {
	uc := inspect.NewUseCase(fakeProjects{}, fakeServers{ep: output.MCPServerEndpoint{Name: "api"}}, fakeProvider{err: errors.New("boom")})
	resp, err := uc.Execute(context.Background(), inspect.Command{ProjectID: "p", Name: "api"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Reachable || resp.Error == "" {
		t.Fatalf("expected unreachable with error, got %+v", resp)
	}
}
