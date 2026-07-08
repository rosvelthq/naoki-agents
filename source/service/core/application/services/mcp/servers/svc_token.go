package servers

import (
	"context"
	"fmt"
	"sync"
	"time"

	"naokiagents/service/core/ports/output"
)

// refreshSkew refreshes a token slightly before expiry to avoid racing the
// clock mid-run.
const refreshSkew = 30 * time.Second

// accessToken returns a valid OAuth access token for a server, refreshing it
// single-flight if it is expired or about to expire. Returns "" when no
// OAuth client is configured (headers-only path).
func (s *Service) accessToken(ctx context.Context, organizationID, serverID, serverURL string) (string, error) {
	tokens, err := s.connections.AccessTokenFor(ctx, organizationID, serverID)
	if err != nil {
		return "", fmt.Errorf("read mcp tokens: %w", err)
	}
	if tokens == nil || tokens.AccessToken == "" {
		return "", nil
	}
	if !needsRefresh(tokens) {
		return tokens.AccessToken, nil
	}
	if s.oauth == nil || tokens.RefreshToken == "" {
		// Cannot refresh; return what we have and let a 401 surface as a
		// re-authorization tool result.
		return tokens.AccessToken, nil
	}

	// Single-flight per server: only one refresh in flight at a time.
	mu := s.refreshLock(serverID)
	mu.Lock()
	defer mu.Unlock()

	// Re-read under the lock: another goroutine may have refreshed.
	tokens, err = s.connections.AccessTokenFor(ctx, organizationID, serverID)
	if err != nil {
		return "", fmt.Errorf("read mcp tokens: %w", err)
	}
	if tokens == nil || tokens.AccessToken == "" {
		return "", nil
	}
	if !needsRefresh(tokens) {
		return tokens.AccessToken, nil
	}

	discovery, err := s.oauth.Discover(ctx, serverURL)
	if err != nil {
		return "", fmt.Errorf("discover for refresh: %w", err)
	}
	clientID, err := s.clientID(ctx, organizationID, serverID)
	if err != nil {
		return "", err
	}
	fresh, err := s.oauth.Refresh(ctx, discovery, clientID, tokens.RefreshToken)
	if err != nil {
		return "", fmt.Errorf("refresh token: %w", err)
	}
	refreshTok := fresh.RefreshToken
	if refreshTok == "" {
		refreshTok = tokens.RefreshToken // rotation optional
	}
	if err := s.connections.SaveTokens(ctx, organizationID, serverID, output.MCPTokens{
		AccessToken:  fresh.AccessToken,
		RefreshToken: refreshTok,
		ExpiresAt:    fresh.ExpiresAt,
	}); err != nil {
		return "", fmt.Errorf("save refreshed tokens: %w", err)
	}
	return fresh.AccessToken, nil
}

func needsRefresh(t *output.MCPTokens) bool {
	if t.ExpiresAt == nil {
		return false
	}
	return time.Now().Add(refreshSkew).After(*t.ExpiresAt)
}

// clientID reads the registered client_id from the connection row.
func (s *Service) clientID(ctx context.Context, organizationID, serverID string) (string, error) {
	conn, err := s.connections.Get(ctx, organizationID, serverID)
	if err != nil {
		return "", fmt.Errorf("get connection: %w", err)
	}
	if conn == nil || conn.ClientID == "" {
		return "", fmt.Errorf("mcp server has no registered oauth client")
	}
	return conn.ClientID, nil
}

func (s *Service) refreshLock(serverID string) *sync.Mutex {
	s.refreshMu.Lock()
	defer s.refreshMu.Unlock()
	mu, ok := s.refreshKeys[serverID]
	if !ok {
		mu = &sync.Mutex{}
		s.refreshKeys[serverID] = mu
	}
	return mu
}
