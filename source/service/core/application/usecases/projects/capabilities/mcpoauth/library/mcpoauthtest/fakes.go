// Package mcpoauthtest provides fakes for mcpoauth start/complete tests.
package mcpoauthtest

import (
	"context"
	"encoding/json"
	"errors"

	"naokiagents/service/core/domain/mcpserver"
	"naokiagents/service/core/domain/project"
	"naokiagents/service/core/ports/output"
)

type FakeProjects struct{}

func (FakeProjects) Create(context.Context, project.Project) (string, error) { return "", nil }
func (FakeProjects) GetByID(_ context.Context, id string) (*project.Project, error) {
	return &project.Project{ID: id}, nil
}
func (FakeProjects) List(context.Context, int, int) ([]project.Summary, int, error) {
	return nil, 0, nil
}
func (FakeProjects) Update(context.Context, string, string) error { return nil }
func (FakeProjects) Delete(context.Context, string) error         { return nil }
func (FakeProjects) CountByOrganization(context.Context, string) (int64, error) {
	return 0, nil
}

type FakeServers struct {
	Server *mcpserver.MCPServer
}

func (f FakeServers) ListAll(context.Context) ([]mcpserver.MCPServer, error) { return nil, nil }
func (f FakeServers) ListForProject(context.Context, string) ([]mcpserver.MCPServer, error) {
	return nil, nil
}
func (f FakeServers) ListOrgScoped(context.Context) ([]mcpserver.MCPServer, error) { return nil, nil }
func (f FakeServers) GetByName(context.Context, string) (*mcpserver.MCPServer, error) {
	return f.Server, nil
}
func (f FakeServers) ResolveHeaders(context.Context, string) (map[string]string, error) {
	return nil, nil
}
func (f FakeServers) Upsert(context.Context, mcpserver.MCPServer) error   { return nil }
func (f FakeServers) Delete(context.Context, string) error                { return nil }
func (f FakeServers) LinkProject(context.Context, string, string) error   { return nil }
func (f FakeServers) UnlinkProject(context.Context, string, string) error { return nil }
func (f FakeServers) ProjectIDsFor(context.Context, string) ([]string, error) {
	return nil, nil
}
func (f FakeServers) CountByOrganization(context.Context, string) (int64, error) { return 0, nil }

type FakeOAuthClient struct {
	Discovery   output.MCPDiscovery
	ClientID    string
	Tokens      output.MCPOAuthTokens
	DiscoverErr error
	ExchangeErr error
}

func (f *FakeOAuthClient) Discover(context.Context, string) (output.MCPDiscovery, error) {
	return f.Discovery, f.DiscoverErr
}
func (f *FakeOAuthClient) Register(context.Context, output.MCPDiscovery, string) (string, error) {
	return f.ClientID, nil
}
func (f *FakeOAuthClient) AuthorizeURL(_ output.MCPDiscovery, _, state, _, _ string) string {
	return "https://as.example/authorize?state=" + state
}
func (f *FakeOAuthClient) ExchangeCode(context.Context, output.MCPDiscovery, string, string, string, string) (output.MCPOAuthTokens, error) {
	return f.Tokens, f.ExchangeErr
}
func (f *FakeOAuthClient) Refresh(context.Context, output.MCPDiscovery, string, string) (output.MCPOAuthTokens, error) {
	return f.Tokens, nil
}

type FakeStore struct {
	Begun     *output.MCPHandshake
	Handshake *output.MCPHandshake
	Saved     *output.MCPTokens
}

func (f *FakeStore) Get(context.Context, string, string) (*output.MCPConnection, error) {
	return nil, nil
}
func (f *FakeStore) UpsertDiscovery(context.Context, string, string, json.RawMessage) error {
	return nil
}
func (f *FakeStore) BeginHandshake(_ context.Context, _ string, h output.MCPHandshake) error {
	f.Begun = &h
	return nil
}
func (f *FakeStore) ConsumeHandshake(context.Context, string, string) (*output.MCPHandshake, error) {
	if f.Handshake == nil {
		return nil, nil
	}
	return f.Handshake, nil
}
func (f *FakeStore) SaveTokens(_ context.Context, _, _ string, t output.MCPTokens) error {
	f.Saved = &t
	return nil
}
func (f *FakeStore) AccessTokenFor(context.Context, string, string) (*output.MCPTokens, error) {
	return nil, nil
}
func (f *FakeStore) DeleteByServer(context.Context, string, string) error { return nil }

// StaticSigner is a trivial state signer for tests.
type StaticSigner struct {
	Payload output.MCPOAuthStatePayload
	Err     error
}

func (s StaticSigner) Sign(context.Context, output.MCPOAuthStatePayload) (string, error) {
	return "signed-state", s.Err
}
func (s StaticSigner) Verify(context.Context, string) (*output.MCPOAuthStatePayload, error) {
	if s.Err != nil {
		return nil, s.Err
	}
	p := s.Payload
	return &p, nil
}

var ErrBoom = errors.New("boom")
