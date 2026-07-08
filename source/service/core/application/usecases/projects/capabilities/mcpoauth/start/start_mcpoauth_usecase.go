// Package start begins the MCP OAuth 2.1 authorization flow for one server:
// discover → dynamic client registration → PKCE + signed state → persist the
// in-flight handshake → return the browser authorization URL.
//
// Calcs the GitHub user-OAuth start pattern; the PKCE verifier is stored
// server-side (never in the browser state).
package start

import (
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

const (
	stateTTL   = 10 * time.Minute
	nonceBytes = 24
)

type UseCase struct {
	projects    output.ProjectRepository
	servers     output.MCPServerRepository
	client      output.MCPOAuthClient
	store       output.MCPConnectionStore
	signer      output.MCPOAuthStateSigner
	redirectURI string
	now         func() time.Time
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
		now:         time.Now,
	}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
