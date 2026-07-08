// Package complete finishes the MCP OAuth flow: verify the signed state,
// consume the single-use PKCE handshake, exchange the code for tokens, and
// persist them encrypted. The metadata is re-validated (re-discovered) at
// this step, not just at start.
package complete

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	projects    output.ProjectRepository
	servers     output.MCPServerRepository
	client      output.MCPOAuthClient
	store       output.MCPConnectionStore
	signer      output.MCPOAuthStateSigner
	redirectURI string
}

func NewUseCase(
	projects output.ProjectRepository,
	servers output.MCPServerRepository,
	client output.MCPOAuthClient,
	store output.MCPConnectionStore,
	signer output.MCPOAuthStateSigner,
	redirectURI string,
) *UseCase {
	return &UseCase{
		projects:    projects,
		servers:     servers,
		client:      client,
		store:       store,
		signer:      signer,
		redirectURI: redirectURI,
	}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
