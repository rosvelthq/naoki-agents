package postgresql

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"naokiagents/service/core/ports/output"
)

// errNoKey is returned by the token methods when no encryption key is
// configured (discovery-only mode).
var errNoKey = errors.New("mcp connection store: encryption key not configured")

func (s *Store) BeginHandshake(ctx context.Context, organizationID string, h output.MCPHandshake) error {
	if organizationID == "" {
		return errMissingOrg
	}
	if h.ServerID == "" {
		return errors.New("server_id is required")
	}
	// The PKCE verifier and client_id are non-secret-enough to sit in
	// dedicated columns; but the verifier is single-use and short-lived.
	// discovery is stored as-is (cache, re-validated on complete).
	_, err := s.pg.Conn(ctx).ExecContext(ctx,
		`INSERT INTO wsp_mcp_server_connections
		    (organization_id, server_id, handshake, discovery, client_id, code_verifier, created_at, updated_at)
		 VALUES ($1, $2, 'pending', $3, $4, $5, now(), now())
		 ON CONFLICT (organization_id, server_id) DO UPDATE SET
		    handshake     = 'pending',
		    discovery     = EXCLUDED.discovery,
		    client_id     = EXCLUDED.client_id,
		    code_verifier = EXCLUDED.code_verifier,
		    -- A new authorization attempt must not break a working connection:
		    -- the tokens stay until the exchange saves new ones. Only a
		    -- different OAuth client invalidates them (they belong to it).
		    access_token  = CASE WHEN wsp_mcp_server_connections.client_id IS DISTINCT FROM EXCLUDED.client_id
		                         THEN NULL ELSE wsp_mcp_server_connections.access_token END,
		    refresh_token = CASE WHEN wsp_mcp_server_connections.client_id IS DISTINCT FROM EXCLUDED.client_id
		                         THEN NULL ELSE wsp_mcp_server_connections.refresh_token END,
		    expires_at    = CASE WHEN wsp_mcp_server_connections.client_id IS DISTINCT FROM EXCLUDED.client_id
		                         THEN NULL ELSE wsp_mcp_server_connections.expires_at END,
		    updated_at    = now()`,
		organizationID, h.ServerID, []byte(h.Discovery), nullStr(h.ClientID), nullStr(h.CodeVerifier),
	)
	if err != nil {
		return fmt.Errorf("begin mcp handshake: %w", err)
	}
	return nil
}

// ConsumeHandshake reads the pending handshake and clears the PKCE verifier
// in a single statement (CTE), so the verifier can be used exactly once.
func (s *Store) ConsumeHandshake(ctx context.Context, organizationID, serverID string) (*output.MCPHandshake, error) {
	if organizationID == "" {
		return nil, errMissingOrg
	}
	if serverID == "" {
		return nil, errors.New("server_id is required")
	}
	row := s.pg.Conn(ctx).QueryRowContext(ctx,
		`WITH cur AS (
		    SELECT organization_id, server_id, client_id, code_verifier, discovery
		    FROM wsp_mcp_server_connections
		    WHERE organization_id = $1 AND server_id = $2
		      AND handshake = 'pending' AND code_verifier IS NOT NULL
		 ), cleared AS (
		    UPDATE wsp_mcp_server_connections c
		    SET code_verifier = NULL, updated_at = now()
		    FROM cur
		    WHERE c.organization_id = cur.organization_id AND c.server_id = cur.server_id
		 )
		 SELECT client_id, code_verifier, discovery FROM cur`,
		organizationID, serverID,
	)
	var (
		clientID  sql.NullString
		verifier  sql.NullString
		discovery []byte
	)
	err := row.Scan(&clientID, &verifier, &discovery)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("consume mcp handshake: %w", err)
	}
	h := &output.MCPHandshake{
		ServerID:     serverID,
		ClientID:     clientID.String,
		CodeVerifier: verifier.String,
	}
	if len(discovery) > 0 {
		h.Discovery = json.RawMessage(discovery)
	}
	return h, nil
}

func (s *Store) SaveTokens(ctx context.Context, organizationID, serverID string, t output.MCPTokens) error {
	if organizationID == "" {
		return errMissingOrg
	}
	if serverID == "" {
		return errors.New("server_id is required")
	}
	if s.key == "" {
		return errNoKey
	}
	_, err := s.pg.Conn(ctx).ExecContext(ctx,
		`UPDATE wsp_mcp_server_connections
		    SET handshake     = 'completed',
		        access_token  = pgp_sym_encrypt($3, $5),
		        refresh_token = CASE WHEN $4 = '' THEN NULL ELSE pgp_sym_encrypt($4, $5) END,
		        expires_at    = $6,
		        code_verifier = NULL,
		        updated_at    = now()
		  WHERE organization_id = $1 AND server_id = $2`,
		organizationID, serverID, t.AccessToken, t.RefreshToken, s.key, t.ExpiresAt,
	)
	if err != nil {
		return fmt.Errorf("save mcp tokens: %w", err)
	}
	return nil
}

func (s *Store) AccessTokenFor(ctx context.Context, organizationID, serverID string) (*output.MCPTokens, error) {
	if organizationID == "" {
		return nil, errMissingOrg
	}
	if serverID == "" {
		return nil, errors.New("server_id is required")
	}
	if s.key == "" {
		return nil, errNoKey
	}
	row := s.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT
		    CASE WHEN access_token  IS NULL THEN NULL ELSE pgp_sym_decrypt(access_token, $3) END,
		    CASE WHEN refresh_token IS NULL THEN NULL ELSE pgp_sym_decrypt(refresh_token, $3) END,
		    expires_at
		 FROM wsp_mcp_server_connections
		 WHERE organization_id = $1 AND server_id = $2`,
		organizationID, serverID, s.key,
	)
	var (
		access, refresh sql.NullString
		t               output.MCPTokens
	)
	err := row.Scan(&access, &refresh, &t.ExpiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read mcp tokens: %w", err)
	}
	if !access.Valid || access.String == "" {
		return nil, nil
	}
	t.AccessToken = access.String
	t.RefreshToken = refresh.String
	return &t, nil
}

func nullStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}
