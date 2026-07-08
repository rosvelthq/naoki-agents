package complete

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/mcpserver"
	"naokiagents/service/core/ports/output"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.Code == "" || cmd.State == "" {
		return Response{}, fmt.Errorf("code and state are required")
	}
	if cmd.AuthenticatedAccountID == "" {
		return Response{}, fmt.Errorf("authenticated account is required")
	}

	payload, err := u.signer.Verify(ctx, cmd.State)
	if err != nil {
		return Response{}, fmt.Errorf("verify oauth state: %w", err)
	}
	if payload.AccountID != cmd.AuthenticatedAccountID {
		return Response{}, fmt.Errorf("state does not match authenticated account")
	}

	srv, err := u.servers.GetByName(ctx, payload.ServerName)
	if err != nil {
		return Response{}, fmt.Errorf("get mcp server: %w", err)
	}
	if srv == nil {
		return Response{}, fmt.Errorf("mcp server %q not found", payload.ServerName)
	}

	// Consume the single-use handshake (PKCE verifier + client_id).
	handshake, err := u.store.ConsumeHandshake(ctx, payload.OrganizationID, srv.ID)
	if err != nil {
		return Response{}, fmt.Errorf("consume handshake: %w", err)
	}
	if handshake == nil {
		return Response{}, fmt.Errorf("no pending authorization for %q", payload.ServerName)
	}

	// Re-validate discovery at complete, not just at start.
	discovery, err := u.client.Discover(ctx, srv.URL)
	if err != nil {
		return Response{}, fmt.Errorf("discover oauth: %w", err)
	}

	tokens, err := u.client.ExchangeCode(ctx, discovery, handshake.ClientID, cmd.Code, handshake.CodeVerifier, u.redirectURI)
	if err != nil {
		return Response{}, fmt.Errorf("exchange code: %w", err)
	}

	if err := u.store.SaveTokens(ctx, payload.OrganizationID, srv.ID, output.MCPTokens(tokens)); err != nil {
		return Response{}, fmt.Errorf("save tokens: %w", err)
	}

	return Response{
		ProjectID:  payload.ProjectID,
		ServerName: payload.ServerName,
		Status:     string(mcpserver.StatusConnected),
	}, nil
}
