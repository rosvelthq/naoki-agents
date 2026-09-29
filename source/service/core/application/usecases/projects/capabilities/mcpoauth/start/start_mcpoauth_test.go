package start_test

import (
	"context"
	"strings"
	"testing"

	"naokiagents/service/core/application/usecases/projects/capabilities/mcpoauth/library/mcpoauthtest"
	"naokiagents/service/core/application/usecases/projects/capabilities/mcpoauth/start"
	"naokiagents/service/core/domain/mcpserver"
	"naokiagents/service/core/ports/output"
)

func TestStart_PersistsHandshakeAndReturnsURL(t *testing.T) {
	store := &mcpoauthtest.FakeStore{}
	uc := start.NewUseCase(
		mcpoauthtest.FakeProjects{},
		mcpoauthtest.FakeServers{Server: &mcpserver.MCPServer{ID: "s1", Name: "api", URL: "https://mcp.example/"}},
		&mcpoauthtest.FakeOAuthClient{
			Discovery: output.MCPDiscovery{AuthorizationEndpoint: "https://as.example/authorize", TokenEndpoint: "https://as.example/token"},
			ClientID:  "client-1",
		},
		store,
		mcpoauthtest.StaticSigner{},
		"https://naoki.example/v1/mcp/oauth/callback",
	)

	resp, err := uc.Execute(context.Background(), start.Command{
		AccountID: "acc", OrganizationID: "org", ProjectID: "prj", Name: "api",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(resp.RedirectURL, "state=signed-state") {
		t.Fatalf("redirect url missing state: %s", resp.RedirectURL)
	}
	if store.Begun == nil || store.Begun.CodeVerifier == "" || store.Begun.ClientID != "client-1" {
		t.Fatalf("handshake not persisted with verifier: %+v", store.Begun)
	}
	if resp.AuthorizationServer != "as.example" {
		t.Fatalf("expected consent host, got %q", resp.AuthorizationServer)
	}
}

func TestStart_UnknownServer(t *testing.T) {
	uc := start.NewUseCase(
		mcpoauthtest.FakeProjects{},
		mcpoauthtest.FakeServers{Server: nil},
		&mcpoauthtest.FakeOAuthClient{},
		&mcpoauthtest.FakeStore{},
		mcpoauthtest.StaticSigner{},
		"https://naoki.example/callback",
	)
	if _, err := uc.Execute(context.Background(), start.Command{AccountID: "a", ProjectID: "p", Name: "ghost"}); err == nil {
		t.Fatal("expected error for unknown server")
	}
}
