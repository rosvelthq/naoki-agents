package complete_test

import (
	"context"
	"testing"

	"naokiagents/service/core/application/usecases/projects/capabilities/mcpoauth/complete"
	"naokiagents/service/core/application/usecases/projects/capabilities/mcpoauth/library/mcpoauthtest"
	"naokiagents/service/core/domain/mcpserver"
	"naokiagents/service/core/ports/output"
)

func newUC(store *mcpoauthtest.FakeStore, signer mcpoauthtest.StaticSigner) *complete.UseCase {
	return complete.NewUseCase(
		mcpoauthtest.FakeProjects{},
		mcpoauthtest.FakeServers{Server: &mcpserver.MCPServer{ID: "s1", Name: "api", URL: "https://mcp.example/"}},
		&mcpoauthtest.FakeOAuthClient{
			Discovery: output.MCPDiscovery{TokenEndpoint: "https://as.example/token"},
			Tokens:    output.MCPOAuthTokens{AccessToken: "access-1", RefreshToken: "refresh-1"},
		},
		store,
		signer,
		"https://naoki.example/callback",
	)
}

func TestComplete_ExchangesAndSavesTokens(t *testing.T) {
	store := &mcpoauthtest.FakeStore{Handshake: &output.MCPHandshake{ServerID: "s1", ClientID: "client-1", CodeVerifier: "v"}}
	signer := mcpoauthtest.StaticSigner{Payload: output.MCPOAuthStatePayload{
		AccountID: "acc", OrganizationID: "org", ProjectID: "prj", ServerName: "api",
	}}
	uc := newUC(store, signer)

	resp, err := uc.Execute(context.Background(), complete.Command{
		AuthenticatedAccountID: "acc", Code: "code-1", State: "signed",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if store.Saved == nil || store.Saved.AccessToken != "access-1" {
		t.Fatalf("tokens not saved: %+v", store.Saved)
	}
	if resp.Status != string(mcpserver.StatusConnected) {
		t.Fatalf("status = %q", resp.Status)
	}
}

func TestComplete_RejectsAccountMismatch(t *testing.T) {
	store := &mcpoauthtest.FakeStore{Handshake: &output.MCPHandshake{ServerID: "s1"}}
	signer := mcpoauthtest.StaticSigner{Payload: output.MCPOAuthStatePayload{AccountID: "other", ServerName: "api"}}
	uc := newUC(store, signer)

	if _, err := uc.Execute(context.Background(), complete.Command{
		AuthenticatedAccountID: "acc", Code: "c", State: "s",
	}); err == nil {
		t.Fatal("expected account mismatch error")
	}
}

func TestComplete_NoPendingHandshake(t *testing.T) {
	store := &mcpoauthtest.FakeStore{Handshake: nil}
	signer := mcpoauthtest.StaticSigner{Payload: output.MCPOAuthStatePayload{AccountID: "acc", ServerName: "api"}}
	uc := newUC(store, signer)

	if _, err := uc.Execute(context.Background(), complete.Command{
		AuthenticatedAccountID: "acc", Code: "c", State: "s",
	}); err == nil {
		t.Fatal("expected error when no pending handshake")
	}
}
