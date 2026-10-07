// Package postgresql is the [output.MCPConnectionStore] adapter backed by
// wsp_mcp_server_connections. PR 2 uses the discovery-scoped methods;
// token read/refresh land in PR 3. HasLiveToken is derived by presence,
// expiry and refreshability (an expired access token with a refresh token is
// live: the dial path refreshes it) — ciphertext is never decrypted here.
package postgresql

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/postgresql"
)

var _ output.MCPConnectionStore = (*Store)(nil)

// errMissingOrg guards every query: the organization always comes from the
// caller, never from ambient request state, so a turn that runs outside the
// HTTP request (the assistant's MCP tools) reads the same row as the API.
var errMissingOrg = errors.New("organization_id is required")

type Store struct {
	pg *postgresql.Client
	// key is the pgp_sym_encrypt symmetric key for OAuth tokens (same
	// INTERNAL__SECRETS__PROJECT__KEY used for sensitive wsp_variables /
	// MCP headers_cipher). Empty disables the
	// token methods (discovery-only mode).
	key string
}

// NewStore builds the store. key is the pgcrypto symmetric key used for
// OAuth token columns; pass "" to run discovery-only (PR 2 mode) where the
// token methods return a typed error.
func NewStore(pg *postgresql.Client, key string) *Store {
	return &Store{pg: pg, key: key}
}

func (s *Store) Get(ctx context.Context, organizationID, serverID string) (*output.MCPConnection, error) {
	if organizationID == "" {
		return nil, errMissingOrg
	}
	if serverID == "" {
		return nil, errors.New("server_id is required")
	}
	row := s.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT handshake, discovery, client_id,
		        (access_token IS NOT NULL AND (expires_at IS NULL OR expires_at > now() OR refresh_token IS NOT NULL)) AS has_live_token,
		        expires_at
		 FROM wsp_mcp_server_connections
		 WHERE organization_id = $1 AND server_id = $2`,
		organizationID, serverID,
	)
	var (
		c         output.MCPConnection
		discovery []byte
		clientID  sql.NullString
	)
	err := row.Scan(&c.Handshake, &discovery, &clientID, &c.HasLiveToken, &c.ExpiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get mcp connection: %w", err)
	}
	c.ServerID = serverID
	c.ClientID = clientID.String
	if len(discovery) > 0 {
		c.Discovery = json.RawMessage(discovery)
	}
	return &c, nil
}

func (s *Store) UpsertDiscovery(ctx context.Context, organizationID, serverID string, discovery json.RawMessage) error {
	if organizationID == "" {
		return errMissingOrg
	}
	if serverID == "" {
		return errors.New("server_id is required")
	}
	_, err := s.pg.Conn(ctx).ExecContext(ctx,
		`INSERT INTO wsp_mcp_server_connections
		    (organization_id, server_id, handshake, discovery, created_at, updated_at)
		 VALUES ($1, $2, 'pending', $3, now(), now())
		 ON CONFLICT (organization_id, server_id) DO UPDATE SET
		    discovery  = EXCLUDED.discovery,
		    updated_at = now()`,
		organizationID, serverID, []byte(discovery),
	)
	if err != nil {
		return fmt.Errorf("upsert mcp discovery: %w", err)
	}
	return nil
}

func (s *Store) DeleteByServer(ctx context.Context, organizationID, serverID string) error {
	if organizationID == "" {
		return errMissingOrg
	}
	if serverID == "" {
		return errors.New("server_id is required")
	}
	_, err := s.pg.Conn(ctx).ExecContext(ctx,
		`DELETE FROM wsp_mcp_server_connections
		 WHERE organization_id = $1 AND server_id = $2`,
		organizationID, serverID,
	)
	if err != nil {
		return fmt.Errorf("delete mcp connection: %w", err)
	}
	return nil
}
