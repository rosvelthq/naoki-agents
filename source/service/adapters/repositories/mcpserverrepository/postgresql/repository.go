// Package postgresql is the [output.MCPServerRepository] adapter backed
// by the wsp_mcp_servers catalog and the wsp_mcp_server_projects link
// table. List/read returns masked header keys; cleartext lives in
// headers_cipher (pgcrypto). OAuth/token state lives in a separate table
// behind [output.MCPConnectionStore].
package postgresql

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"naokiagents/service/core/domain/mcpserver"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/postgresql"
)

var _ output.MCPServerRepository = (*Repository)(nil)

// serverColumns selects the masked view: `headers` holds header keys with
// empty values; cleartext lives in headers_cipher (see ResolveHeaders).
const serverColumns = `id, organization_id, name, url, description, enabled, is_org_scoped, is_all_projects, headers`

type Repository struct {
	pg  *postgresql.Client
	org input.CurrentOrganization
	// key is the pgcrypto symmetric key for header ciphertext (same
	// interim mechanism as the OAuth token columns). Empty means header
	// secrets cannot be stored/resolved.
	key string
}

func NewRepository(pg *postgresql.Client, org input.CurrentOrganization, key string) *Repository {
	return &Repository{pg: pg, org: org, key: key}
}

func (r *Repository) ListAll(ctx context.Context) ([]mcpserver.MCPServer, error) {
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT `+serverColumns+`
		 FROM wsp_mcp_servers
		 WHERE organization_id = $1
		 ORDER BY name`,
		r.org.ID(),
	)
	if err != nil {
		return nil, fmt.Errorf("query wsp_mcp_servers: %w", err)
	}
	return collectServers(rows)
}

func (r *Repository) ListForProject(ctx context.Context, projectID string) ([]mcpserver.MCPServer, error) {
	if projectID == "" {
		return nil, errors.New("project_id is required")
	}
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT `+serverColumns+`
		 FROM wsp_mcp_servers s
		 WHERE s.organization_id = $1
		   AND (
		     s.is_all_projects
		     OR EXISTS (
		       SELECT 1 FROM wsp_mcp_server_projects l
		       WHERE l.organization_id = s.organization_id
		         AND l.server_id = s.id
		         AND l.project_id = $2
		     )
		   )
		 ORDER BY s.name`,
		r.org.ID(), projectID,
	)
	if err != nil {
		return nil, fmt.Errorf("query wsp_mcp_servers: %w", err)
	}
	return collectServers(rows)
}

func (r *Repository) ListOrgScoped(ctx context.Context) ([]mcpserver.MCPServer, error) {
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT `+serverColumns+`
		 FROM wsp_mcp_servers
		 WHERE organization_id = $1 AND is_org_scoped
		 ORDER BY name`,
		r.org.ID(),
	)
	if err != nil {
		return nil, fmt.Errorf("query wsp_mcp_servers: %w", err)
	}
	return collectServers(rows)
}

func (r *Repository) GetByName(ctx context.Context, name string) (*mcpserver.MCPServer, error) {
	if name == "" {
		return nil, errors.New("name is required")
	}
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT `+serverColumns+`
		 FROM wsp_mcp_servers
		 WHERE organization_id = $1 AND name = $2`,
		r.org.ID(), name,
	)
	if err != nil {
		return nil, fmt.Errorf("query wsp_mcp_servers: %w", err)
	}
	defer rows.Close()

	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return nil, fmt.Errorf("query wsp_mcp_servers: %w", err)
		}
		return nil, nil
	}
	s, err := scanServer(rows)
	if err != nil {
		return nil, err
	}
	return &s, nil
}

func (r *Repository) Upsert(ctx context.Context, s mcpserver.MCPServer) error {
	if s.Name == "" {
		return errors.New("name is required")
	}
	if len(s.Headers) > 0 && r.key == "" {
		return errors.New("header secrets present but pgcrypto key is not configured")
	}

	// Masked view: keep only the keys (values '') so the header set is
	// listable without decryption. Cleartext goes to headers_cipher.
	masked := make(map[string]string, len(s.Headers))
	for k := range s.Headers {
		masked[k] = ""
	}
	maskedJSON, err := json.Marshal(masked)
	if err != nil {
		return fmt.Errorf("marshal headers: %w", err)
	}

	var cipherJSON []byte
	if len(s.Headers) > 0 {
		cipherJSON, err = json.Marshal(s.Headers)
		if err != nil {
			return fmt.Errorf("marshal header cipher: %w", err)
		}
	}

	_, err = r.pg.Conn(ctx).ExecContext(ctx,
		`INSERT INTO wsp_mcp_servers
		    (organization_id, name, url, description, enabled, is_org_scoped, is_all_projects, headers, headers_cipher, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8,
		    CASE WHEN $9::text = '' THEN NULL ELSE pgp_sym_encrypt($9, $10) END,
		    now(), now())
		 ON CONFLICT (organization_id, name) DO UPDATE SET
		    url             = EXCLUDED.url,
		    description     = EXCLUDED.description,
		    enabled         = EXCLUDED.enabled,
		    is_org_scoped   = EXCLUDED.is_org_scoped,
		    is_all_projects = EXCLUDED.is_all_projects,
		    headers         = EXCLUDED.headers,
		    headers_cipher  = EXCLUDED.headers_cipher,
		    updated_at      = now()`,
		r.org.ID(), s.Name, s.URL, s.Description, s.Enabled, s.IsOrgScoped, s.IsAllProjects, maskedJSON, string(cipherJSON), r.key,
	)
	if err != nil {
		return fmt.Errorf("upsert wsp_mcp_servers: %w", err)
	}
	return nil
}

func (r *Repository) ResolveHeaders(ctx context.Context, name string) (map[string]string, error) {
	if name == "" {
		return nil, errors.New("name is required")
	}
	if r.key == "" {
		return nil, errors.New("pgcrypto key is not configured")
	}
	var raw []byte
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT CASE WHEN headers_cipher IS NULL THEN NULL
		             ELSE pgp_sym_decrypt(headers_cipher, $3) END
		 FROM wsp_mcp_servers
		 WHERE organization_id = $1 AND name = $2`,
		r.org.ID(), name, r.key,
	).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("resolve mcp headers: %w", err)
	}
	if len(raw) == 0 {
		return nil, nil
	}
	out := map[string]string{}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("unmarshal mcp headers: %w", err)
	}
	return out, nil
}

func (r *Repository) Delete(ctx context.Context, name string) error {
	if name == "" {
		return errors.New("name is required")
	}
	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`DELETE FROM wsp_mcp_servers
		 WHERE organization_id = $1 AND name = $2`,
		r.org.ID(), name,
	)
	if err != nil {
		return fmt.Errorf("delete wsp_mcp_servers: %w", err)
	}
	return nil
}

func (r *Repository) LinkProject(ctx context.Context, serverID, projectID string) error {
	if serverID == "" || projectID == "" {
		return errors.New("server_id and project_id are required")
	}
	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`INSERT INTO wsp_mcp_server_projects (organization_id, server_id, project_id)
		 VALUES ($1, $2, $3)
		 ON CONFLICT (organization_id, server_id, project_id) DO NOTHING`,
		r.org.ID(), serverID, projectID,
	)
	if err != nil {
		return fmt.Errorf("link mcp server project: %w", err)
	}
	return nil
}

func (r *Repository) UnlinkProject(ctx context.Context, serverID, projectID string) error {
	if serverID == "" || projectID == "" {
		return errors.New("server_id and project_id are required")
	}
	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`DELETE FROM wsp_mcp_server_projects
		 WHERE organization_id = $1 AND server_id = $2 AND project_id = $3`,
		r.org.ID(), serverID, projectID,
	)
	if err != nil {
		return fmt.Errorf("unlink mcp server project: %w", err)
	}
	return nil
}

func (r *Repository) ProjectIDsFor(ctx context.Context, serverID string) ([]string, error) {
	if serverID == "" {
		return nil, errors.New("server_id is required")
	}
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT project_id FROM wsp_mcp_server_projects
		 WHERE organization_id = $1 AND server_id = $2
		 ORDER BY project_id`,
		r.org.ID(), serverID,
	)
	if err != nil {
		return nil, fmt.Errorf("query wsp_mcp_server_projects: %w", err)
	}
	defer rows.Close()

	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan wsp_mcp_server_projects: %w", err)
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// rows is the subset of *sql.Rows used by collectServers.
type rowsIter interface {
	Next() bool
	Err() error
	Close() error
	Scan(dest ...any) error
}

func collectServers(rows rowsIter) ([]mcpserver.MCPServer, error) {
	defer rows.Close()
	var out []mcpserver.MCPServer
	for rows.Next() {
		s, err := scanServer(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// scanRow is the subset of *sql.Rows used by scanServer.
type scanRow interface {
	Scan(dest ...any) error
}

func scanServer(row scanRow) (mcpserver.MCPServer, error) {
	var (
		s   mcpserver.MCPServer
		raw []byte
	)
	if err := row.Scan(&s.ID, &s.OrganizationID, &s.Name, &s.URL, &s.Description, &s.Enabled, &s.IsOrgScoped, &s.IsAllProjects, &raw); err != nil {
		return mcpserver.MCPServer{}, fmt.Errorf("scan wsp_mcp_servers: %w", err)
	}
	s.Headers = map[string]string{}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &s.Headers); err != nil {
			return mcpserver.MCPServer{}, fmt.Errorf("unmarshal headers: %w", err)
		}
	}
	return s, nil
}
