package servers_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/services/mcp/servers"
	"naokiagents/service/core/domain/mcpserver"
	"naokiagents/service/core/ports/output"
)

// --- fakes ---

type fakeRepo struct {
	list    []mcpserver.MCPServer
	headers map[string]string
	links   map[string][]string // serverID → projectIDs
}

func (f *fakeRepo) ListAll(context.Context) ([]mcpserver.MCPServer, error) { return f.list, nil }
func (f *fakeRepo) ListForProject(_ context.Context, projectID string) ([]mcpserver.MCPServer, error) {
	var out []mcpserver.MCPServer
	for _, s := range f.list {
		if s.IsAllProjects || contains(f.links[s.ID], projectID) {
			out = append(out, s)
		}
	}
	return out, nil
}
func (f *fakeRepo) ListOrgScoped(context.Context) ([]mcpserver.MCPServer, error) {
	var out []mcpserver.MCPServer
	for _, s := range f.list {
		if s.IsOrgScoped {
			out = append(out, s)
		}
	}
	return out, nil
}
func (f *fakeRepo) GetByName(_ context.Context, name string) (*mcpserver.MCPServer, error) {
	for i := range f.list {
		if f.list[i].Name == name {
			return &f.list[i], nil
		}
	}
	return nil, nil
}
func (f *fakeRepo) ResolveHeaders(context.Context, string) (map[string]string, error) {
	return f.headers, nil
}
func (f *fakeRepo) Upsert(context.Context, mcpserver.MCPServer) error   { return nil }
func (f *fakeRepo) Delete(context.Context, string) error                { return nil }
func (f *fakeRepo) LinkProject(context.Context, string, string) error   { return nil }
func (f *fakeRepo) UnlinkProject(context.Context, string, string) error { return nil }
func (f *fakeRepo) ProjectIDsFor(_ context.Context, serverID string) ([]string, error) {
	return f.links[serverID], nil
}
func (f *fakeRepo) CountByOrganization(context.Context, string) (int64, error) { return 0, nil }

func contains(ss []string, v string) bool {
	for _, s := range ss {
		if s == v {
			return true
		}
	}
	return false
}

type fakeStore struct {
	conn   *output.MCPConnection
	tokens *output.MCPTokens
}

func (f *fakeStore) Get(context.Context, string, string) (*output.MCPConnection, error) {
	return f.conn, nil
}
func (f *fakeStore) UpsertDiscovery(context.Context, string, string, json.RawMessage) error {
	return nil
}
func (f *fakeStore) DeleteByServer(context.Context, string, string) error { return nil }
func (f *fakeStore) BeginHandshake(context.Context, string, output.MCPHandshake) error {
	return nil
}
func (f *fakeStore) ConsumeHandshake(context.Context, string, string) (*output.MCPHandshake, error) {
	return nil, nil
}
func (f *fakeStore) SaveTokens(context.Context, string, string, output.MCPTokens) error {
	return nil
}
func (f *fakeStore) AccessTokenFor(context.Context, string, string) (*output.MCPTokens, error) {
	return f.tokens, nil
}

// --- tests ---

func TestEndpointFor_ResolvesHeaders(t *testing.T) {
	repo := &fakeRepo{
		list: []mcpserver.MCPServer{{
			ID: "s1", Name: "api", URL: "https://mcp.example.com/", Enabled: true, IsAllProjects: true,
		}},
		headers: map[string]string{"Authorization": "Bearer tok"},
	}
	svc := servers.New(repo, &fakeStore{})

	ep, err := svc.EndpointFor(context.Background(), "org", "prj", "api")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ep.Headers["Authorization"] != "Bearer tok" {
		t.Fatalf("header not resolved: %q", ep.Headers["Authorization"])
	}
}

func TestEndpointFor_NotVisibleToProject(t *testing.T) {
	repo := &fakeRepo{list: []mcpserver.MCPServer{{ID: "s1", Name: "api", URL: "https://x/", Enabled: true}}}
	svc := servers.New(repo, &fakeStore{})

	if _, err := svc.EndpointFor(context.Background(), "org", "prj", "api"); err == nil {
		t.Fatal("expected not-available error for a server the project cannot see")
	}
}

func TestEndpointFor_NeedsAuthorization(t *testing.T) {
	repo := &fakeRepo{list: []mcpserver.MCPServer{{ID: "s1", Name: "api", URL: "https://x/", Enabled: true, IsAllProjects: true}}}
	store := &fakeStore{conn: &output.MCPConnection{Discovery: json.RawMessage(`{"x":1}`)}}
	svc := servers.New(repo, store)

	_, err := svc.EndpointFor(context.Background(), "org", "prj", "api")
	if !errors.Is(err, interfaces.ErrMCPNeedsAuthorization) {
		t.Fatalf("want ErrMCPNeedsAuthorization, got %v", err)
	}
}

func TestEndpointFor_InjectsOAuthBearer(t *testing.T) {
	repo := &fakeRepo{list: []mcpserver.MCPServer{{ID: "s1", Name: "api", URL: "https://x/", Enabled: true, IsAllProjects: true}}}
	store := &fakeStore{
		conn:   &output.MCPConnection{Discovery: json.RawMessage(`{"x":1}`), HasLiveToken: true},
		tokens: &output.MCPTokens{AccessToken: "live-token"},
	}
	svc := servers.New(repo, store)

	ep, err := svc.EndpointFor(context.Background(), "org", "prj", "api")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ep.Headers["Authorization"] != "Bearer live-token" {
		t.Fatalf("expected OAuth bearer, got %q", ep.Headers["Authorization"])
	}
}

func TestListForOrg_SkipsDisabledAndComputesStatus(t *testing.T) {
	repo := &fakeRepo{list: []mcpserver.MCPServer{
		{ID: "s1", Name: "on", URL: "https://a/", Enabled: true, IsOrgScoped: true},
		{ID: "s2", Name: "off", URL: "https://b/", Enabled: false, IsOrgScoped: true},
	}}
	svc := servers.New(repo, &fakeStore{})

	infos, err := svc.ListForOrg(context.Background(), "org")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(infos) != 1 || infos[0].Name != "on" {
		t.Fatalf("expected only enabled server, got %+v", infos)
	}
	if infos[0].Status != mcpserver.StatusStatic {
		t.Fatalf("status = %q, want static", infos[0].Status)
	}
}
