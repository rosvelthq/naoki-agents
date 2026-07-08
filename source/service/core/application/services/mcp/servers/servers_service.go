// Package servers resolves a project's MCP servers for the ticket agent
// loops: a cheap metadata list (ListForProject) and a lazy per-call
// endpoint resolution (EndpointFor). It is the shared boundary the plan
// requires — the execution, evaluation and code review loops all need
// "give me this project's dial-ready MCP servers" in one step (repo +
// vault + connection store).
//
// Cleartext exists only for the duration of a tool call; runs that never
// touch MCP issue zero queries.
package servers

import (
	"sync"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

// Service implements [interfaces.MCPServersService].
type Service struct {
	repo        output.MCPServerRepository
	connections output.MCPConnectionStore
	// oauth is optional (PR 3): when set, EndpointFor refreshes and injects
	// OAuth access tokens for connected servers.
	oauth output.MCPOAuthClient

	// refreshMu serialises token refresh per server so concurrent loops do
	// not stampede the token endpoint (single-flight).
	refreshMu   sync.Mutex
	refreshKeys map[string]*sync.Mutex
}

// New builds the service. Header secrets are decrypted by the repository
// (pgcrypto), so the service no longer depends on the project vault.
func New(repo output.MCPServerRepository, connections output.MCPConnectionStore) *Service {
	return &Service{repo: repo, connections: connections, refreshKeys: map[string]*sync.Mutex{}}
}

// WithOAuth enables OAuth token resolution/refresh in EndpointFor.
func (s *Service) WithOAuth(client output.MCPOAuthClient) *Service {
	s.oauth = client
	return s
}

var _ interfaces.MCPServersService = (*Service)(nil)
