// Package postgresql persists Supabase integration state and provider-neutral resources.
package postgresql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/lib/pq"
	"naokiagents/service/core/domain/integration"
	"naokiagents/service/core/domain/supabaseintegration"
	"naokiagents/service/core/ports/output"
	pg "naokiagents/service/infrastructure/postgresql"
)

type Repository struct {
	pg *pg.Client
}

var (
	_ output.SupabaseIntegrationRepository = (*Repository)(nil)
	_ output.IntegrationResourceRepository = (*Repository)(nil)
)

func New(client *pg.Client) *Repository { return &Repository{pg: client} }

func (r *Repository) CreateOAuthState(ctx context.Context, input output.SupabaseOAuthStateInput) error {
	if input.State.OrganizationID == "" || input.State.AccountID == "" || len(input.StateHash) == 0 || input.Verifier == "" || input.VerifierEncryptionKey == "" || input.VerifierKeyID == "" {
		return errors.New("organization, account, state hash, verifier, encryption key, and key id are required")
	}
	tx, err := r.pg.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	stateID, err := localID(ctx, tx, input.State.ID)
	if err != nil {
		return err
	}
	secretID, err := localID(ctx, tx, "")
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO wsp_vault_secrets (
		organization_id, id, owner_kind, owner_id, purpose, ciphertext, key_id, expires_at
	) VALUES ($1, $2, 'supabase_oauth_state', $3, 'pkce_verifier', pgp_sym_encrypt($4, $5), $6, $7)`,
		input.State.OrganizationID, secretID, stateID, input.Verifier, input.VerifierEncryptionKey, input.VerifierKeyID, input.State.ExpiresAt)
	if err != nil {
		return fmt.Errorf("insert oauth verifier: %w", err)
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO wsp_supabase_oauth_states (
		organization_id, id, account_id, connection_id, intent, display_name,
		state_hash, code_verifier_secret_id, return_path, expires_at
	) VALUES ($1,$2,$3,NULLIF($4,'')::uuid,$5,NULLIF($6,''),$7,$8,$9,$10)`,
		input.State.OrganizationID, stateID, input.State.AccountID, input.State.ConnectionID,
		input.State.Intent, input.State.DisplayName, input.StateHash, secretID, input.State.ReturnPath, input.State.ExpiresAt)
	if err != nil {
		return fmt.Errorf("insert oauth state: %w", err)
	}
	return tx.Commit()
}

func (r *Repository) ConsumeOAuthState(ctx context.Context, stateHash []byte, accountID, encryptionKey string) (supabaseintegration.OAuthState, string, error) {
	if len(stateHash) == 0 || accountID == "" || encryptionKey == "" {
		return supabaseintegration.OAuthState{}, "", errors.New("state hash, account, and encryption key are required")
	}
	tx, err := r.pg.DB.BeginTx(ctx, nil)
	if err != nil {
		return supabaseintegration.OAuthState{}, "", err
	}
	defer func() { _ = tx.Rollback() }()
	var (
		state                     supabaseintegration.OAuthState
		connectionID, displayName sql.NullString
		verifier                  string
		verifierSecretID          string
	)
	err = tx.QueryRowContext(ctx, `WITH consumed AS (
		UPDATE wsp_supabase_oauth_states s
		SET consumed_at = now(), code_verifier_secret_id = NULL
		FROM wsp_vault_secrets v
		WHERE s.organization_id = v.organization_id
		  AND s.code_verifier_secret_id = v.id
		  AND s.state_hash = $1 AND s.account_id = $2
		  AND s.consumed_at IS NULL AND s.expires_at > now()
		RETURNING s.id, s.organization_id, s.account_id, s.connection_id, s.intent,
		          s.display_name, s.return_path, s.expires_at, s.consumed_at,
		          pgp_sym_decrypt(v.ciphertext, $3), v.id
	) SELECT * FROM consumed`, stateHash, accountID, encryptionKey).Scan(
		&state.ID, &state.OrganizationID, &state.AccountID, &connectionID, &state.Intent,
		&displayName, &state.ReturnPath, &state.ExpiresAt, &state.ConsumedAt, &verifier, &verifierSecretID)
	if errors.Is(err, sql.ErrNoRows) {
		return supabaseintegration.OAuthState{}, "", errors.New("oauth state is invalid, expired, consumed, or belongs to another account")
	}
	if err != nil {
		return supabaseintegration.OAuthState{}, "", fmt.Errorf("consume oauth state: %w", err)
	}
	state.ConnectionID = connectionID.String
	state.DisplayName = displayName.String
	if _, err := tx.ExecContext(ctx, `DELETE FROM wsp_vault_secrets
		WHERE organization_id=$1 AND id=$2 AND owner_kind='supabase_oauth_state' AND purpose='pkce_verifier'`, state.OrganizationID, verifierSecretID); err != nil {
		return supabaseintegration.OAuthState{}, "", fmt.Errorf("delete consumed oauth verifier: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return supabaseintegration.OAuthState{}, "", err
	}
	return state, verifier, nil
}

func (r *Repository) SaveConnection(ctx context.Context, input output.SupabaseConnectionTokens, encryptionKey string) (supabaseintegration.Connection, error) {
	if encryptionKey == "" || input.Tokens.AccessToken == "" {
		return supabaseintegration.Connection{}, errors.New("encryption key and access token are required")
	}
	tx, err := r.pg.DB.BeginTx(ctx, nil)
	if err != nil {
		return supabaseintegration.Connection{}, err
	}
	defer func() { _ = tx.Rollback() }()
	connectionID, err := localID(ctx, tx, input.State.ConnectionID)
	if err != nil {
		return supabaseintegration.Connection{}, err
	}
	accessID, err := upsertSecret(ctx, tx, input.State.OrganizationID, "supabase_connection", connectionID, "access_token", input.Tokens.AccessToken, encryptionKey, input.AccessKeyID, input.ExpiresAt)
	if err != nil {
		return supabaseintegration.Connection{}, err
	}
	var refreshID string
	if input.Tokens.RefreshToken != "" {
		refreshID, err = upsertSecret(ctx, tx, input.State.OrganizationID, "supabase_connection", connectionID, "refresh_token", input.Tokens.RefreshToken, encryptionKey, input.RefreshKeyID, nil)
		if err != nil {
			return supabaseintegration.Connection{}, err
		}
	}
	scopes := strings.Fields(input.Tokens.Scope)
	if input.State.Intent == "reconnect" {
		var result sql.Result
		result, err = tx.ExecContext(ctx, `UPDATE wsp_supabase_connections SET
			access_token_secret_id=$3, refresh_token_secret_id=NULLIF($4,'')::uuid,
			access_expires_at=$5, granted_scopes=$6, display_name=$7, revoked_at=NULL,
			disconnected_at=NULL, last_error_code=NULL, last_checked_at=now(), updated_at=now()
			WHERE organization_id=$1 AND id=$2 AND removed_at IS NULL`, input.State.OrganizationID, connectionID,
			accessID, refreshID, input.ExpiresAt, pq.Array(scopes), input.State.DisplayName)
		if err == nil {
			if affected, rowsErr := result.RowsAffected(); rowsErr != nil {
				err = rowsErr
			} else if affected != 1 {
				err = errors.New("supabase connection to reconnect was not found")
			}
		}
		if err == nil {
			_, err = tx.ExecContext(ctx, `UPDATE wsp_supabase_ticket_assignments a
				SET last_error_code=NULL,updated_at=now()
				FROM wsp_supabase_project_links l
				WHERE l.organization_id=a.organization_id AND l.id=a.project_link_id
				  AND l.organization_id=$1 AND l.connection_id=$2
				  AND a.status='failed' AND a.last_error_code IN ('needs_reconnect','missing_permission')`,
				input.State.OrganizationID, connectionID)
		}
	} else {
		_, err = tx.ExecContext(ctx, `INSERT INTO wsp_supabase_connections (
			organization_id,id,display_name,configured_by_account_id,granted_scopes,
			access_token_secret_id,refresh_token_secret_id,access_expires_at,last_checked_at
		) VALUES ($1,$2,$3,$4,$5,$6,NULLIF($7,'')::uuid,$8,now())`,
			input.State.OrganizationID, connectionID, input.State.DisplayName, input.State.AccountID,
			pq.Array(scopes), accessID, refreshID, input.ExpiresAt)
	}
	if err != nil {
		return supabaseintegration.Connection{}, fmt.Errorf("save supabase connection: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return supabaseintegration.Connection{}, err
	}
	connections, err := r.ListConnections(ctx, input.State.OrganizationID)
	if err != nil {
		return supabaseintegration.Connection{}, err
	}
	for _, connection := range connections {
		if connection.ID == connectionID {
			return connection, nil
		}
	}
	return supabaseintegration.Connection{}, errors.New("saved connection not found")
}

func (r *Repository) ListConnections(ctx context.Context, organizationID string) ([]supabaseintegration.Connection, error) {
	rows, err := r.pg.Conn(ctx).QueryContext(ctx, `SELECT id,organization_id,display_name,configured_by_account_id,
		COALESCE(remote_principal_rid,''),COALESCE(remote_principal_display,''),granted_scopes,
		access_expires_at,revoked_at,disconnected_at,last_checked_at,COALESCE(last_error_code,''),created_at,updated_at
		FROM wsp_supabase_connections WHERE organization_id=$1 AND removed_at IS NULL ORDER BY lower(display_name)`, organizationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]supabaseintegration.Connection, 0)
	for rows.Next() {
		var item supabaseintegration.Connection
		if err := rows.Scan(&item.ID, &item.OrganizationID, &item.DisplayName, &item.ConfiguredByAccountID,
			&item.RemotePrincipalID, &item.RemotePrincipalDisplay, pq.Array(&item.GrantedScopes),
			&item.AccessExpiresAt, &item.RevokedAt, &item.DisconnectedAt, &item.LastCheckedAt, &item.LastErrorCode, &item.CreatedAt, &item.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (r *Repository) DisconnectConnection(ctx context.Context, organizationID, connectionID string) error {
	tx, err := r.pg.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var disconnectedAt sql.NullTime
	if err := tx.QueryRowContext(ctx, `SELECT disconnected_at FROM wsp_supabase_connections
		WHERE organization_id=$1 AND id=$2 AND removed_at IS NULL FOR UPDATE`, organizationID, connectionID).Scan(&disconnectedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return errors.New("supabase connection was not found")
		}
		return err
	}
	if disconnectedAt.Valid {
		if _, err := tx.ExecContext(ctx, `DELETE FROM wsp_supabase_oauth_states
			WHERE organization_id=$1 AND connection_id=$2`, organizationID, connectionID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE wsp_supabase_connections
			SET removed_at=now(),updated_at=now()
			WHERE organization_id=$1 AND id=$2`, organizationID, connectionID); err != nil {
			return err
		}
		return tx.Commit()
	}
	if _, err := tx.ExecContext(ctx, `UPDATE wsp_supabase_connections SET access_token_secret_id=NULL,
		refresh_token_secret_id=NULL,access_expires_at=NULL,disconnected_at=now(),updated_at=now()
		WHERE organization_id=$1 AND id=$2`, organizationID, connectionID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM wsp_vault_secrets WHERE organization_id=$1
		AND owner_kind='supabase_connection' AND owner_id=$2`, organizationID, connectionID); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *Repository) ConnectionAccessToken(ctx context.Context, organizationID, connectionID, encryptionKey string) (string, error) {
	snapshot, err := r.ConnectionTokens(ctx, organizationID, connectionID, encryptionKey)
	return snapshot.AccessToken, err
}

func (r *Repository) ConnectionTokens(ctx context.Context, organizationID, connectionID, encryptionKey string) (output.SupabaseConnectionTokenSnapshot, error) {
	var snapshot output.SupabaseConnectionTokenSnapshot
	var refresh sql.NullString
	err := r.pg.Conn(ctx).QueryRowContext(ctx, `SELECT
		pgp_sym_decrypt(access.ciphertext,$3),
		CASE WHEN refresh.id IS NOT NULL THEN pgp_sym_decrypt(refresh.ciphertext,$3) ELSE NULL END,
		c.access_expires_at,c.updated_at
		FROM wsp_supabase_connections c
		JOIN wsp_vault_secrets access
		  ON access.organization_id=c.organization_id AND access.id=c.access_token_secret_id
		 AND access.owner_kind='supabase_connection' AND access.owner_id=c.id AND access.purpose='access_token'
		LEFT JOIN wsp_vault_secrets refresh
		  ON refresh.organization_id=c.organization_id AND refresh.id=c.refresh_token_secret_id
		 AND refresh.owner_kind='supabase_connection' AND refresh.owner_id=c.id AND refresh.purpose='refresh_token'
		WHERE c.organization_id=$1 AND c.id=$2 AND c.revoked_at IS NULL
		  AND c.disconnected_at IS NULL AND c.removed_at IS NULL`,
		organizationID, connectionID, encryptionKey).Scan(&snapshot.AccessToken, &refresh, &snapshot.ExpiresAt, &snapshot.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return output.SupabaseConnectionTokenSnapshot{}, errors.New("supabase connection unavailable")
	}
	if err != nil {
		return output.SupabaseConnectionTokenSnapshot{}, err
	}
	snapshot.RefreshToken = refresh.String
	return snapshot, nil
}

func (r *Repository) SaveRefreshedConnectionTokens(ctx context.Context, organizationID, connectionID string, expectedUpdatedAt time.Time, tokens supabaseintegration.TokenSet, expiresAt *time.Time, encryptionKey, keyID string) error {
	if organizationID == "" || connectionID == "" || tokens.AccessToken == "" || encryptionKey == "" || keyID == "" {
		return errors.New("organization, connection, access token, encryption key, and key id are required")
	}
	tx, err := r.pg.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var currentUpdatedAt time.Time
	if err := tx.QueryRowContext(ctx, `SELECT updated_at FROM wsp_supabase_connections
		WHERE organization_id=$1 AND id=$2 AND revoked_at IS NULL
		  AND disconnected_at IS NULL AND removed_at IS NULL
		FOR UPDATE`, organizationID, connectionID).Scan(&currentUpdatedAt); err != nil {
		return err
	}
	if !currentUpdatedAt.Equal(expectedUpdatedAt) {
		return output.ErrSupabaseConnectionChanged
	}
	accessID, err := upsertSecret(ctx, tx, organizationID, "supabase_connection", connectionID, "access_token", tokens.AccessToken, encryptionKey, keyID, expiresAt)
	if err != nil {
		return err
	}
	var refreshID string
	if tokens.RefreshToken != "" {
		refreshID, err = upsertSecret(ctx, tx, organizationID, "supabase_connection", connectionID, "refresh_token", tokens.RefreshToken, encryptionKey, keyID, nil)
		if err != nil {
			return err
		}
	}
	_, err = tx.ExecContext(ctx, `UPDATE wsp_supabase_connections SET
		access_token_secret_id=$3,
		refresh_token_secret_id=COALESCE(NULLIF($4,'')::uuid,refresh_token_secret_id),
		access_expires_at=$5,granted_scopes=CASE WHEN cardinality($6::text[])>0 THEN $6 ELSE granted_scopes END,
		last_checked_at=now(),last_error_code=NULL,updated_at=now()
		WHERE organization_id=$1 AND id=$2`, organizationID, connectionID, accessID, refreshID, expiresAt, pq.Array(strings.Fields(tokens.Scope)))
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (r *Repository) CreateProjectLink(ctx context.Context, resource integration.Resource, link supabaseintegration.ProjectLink) (supabaseintegration.ProjectLink, error) {
	if err := resource.Validate(); err != nil {
		return supabaseintegration.ProjectLink{}, err
	}
	tx, err := r.pg.DB.BeginTx(ctx, nil)
	if err != nil {
		return supabaseintegration.ProjectLink{}, err
	}
	defer func() { _ = tx.Rollback() }()
	resourceID, err := localID(ctx, tx, resource.ID)
	if err != nil {
		return supabaseintegration.ProjectLink{}, err
	}
	linkID, err := localID(ctx, tx, link.ID)
	if err != nil {
		return supabaseintegration.ProjectLink{}, err
	}
	var existing supabaseintegration.ProjectLink
	existing, err = scanProjectLink(tx.QueryRowContext(ctx, projectLinksQuery+` WHERE l.organization_id=$1 AND l.project_id=$2 AND l.remote_project_rid=$3 FOR UPDATE`,
		resource.OrganizationID, resource.ProjectID, link.RemoteProjectID))
	if err == nil {
		_, err = tx.ExecContext(ctx, `UPDATE wsp_supabase_project_links SET
			connection_id=$4,remote_organization_rid=$5,remote_organization_name=$6,
			remote_project_name=$7,last_verified_at=now(),last_error_code=NULL,updated_at=now()
			WHERE organization_id=$1 AND project_id=$2 AND id=$3`,
			resource.OrganizationID, resource.ProjectID, existing.ID, link.ConnectionID,
			link.RemoteOrganizationID, link.RemoteOrganizationName, link.RemoteProjectName)
		if err != nil {
			return supabaseintegration.ProjectLink{}, fmt.Errorf("reconnect supabase project link: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `UPDATE wsp_integration_resources SET enabled=true,updated_at=now()
			WHERE organization_id=$1 AND project_id=$2 AND id=$3`, resource.OrganizationID, resource.ProjectID, existing.IntegrationResourceID); err != nil {
			return supabaseintegration.ProjectLink{}, fmt.Errorf("reactivate integration resource: %w", err)
		}
		if err := tx.Commit(); err != nil {
			return supabaseintegration.ProjectLink{}, err
		}
		existing.ConnectionID = link.ConnectionID
		existing.Enabled = true
		existing.RemoteOrganizationID = link.RemoteOrganizationID
		existing.RemoteOrganizationName = link.RemoteOrganizationName
		existing.RemoteProjectName = link.RemoteProjectName
		existing.LastErrorCode = ""
		return existing, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return supabaseintegration.ProjectLink{}, fmt.Errorf("find existing supabase project link: %w", err)
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO wsp_integration_resources
		(organization_id,id,project_id,provider,slug,enabled,created_by_account_id)
		VALUES($1,$2,$3,$4,$5,true,$6)`, resource.OrganizationID, resourceID, resource.ProjectID, resource.Provider, resource.Slug, resource.CreatedByAccountID)
	if err != nil {
		return supabaseintegration.ProjectLink{}, fmt.Errorf("create integration resource: %w", err)
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO wsp_supabase_project_links
		(organization_id,id,project_id,integration_resource_id,connection_id,remote_organization_rid,
		 remote_organization_name,remote_project_rid,remote_project_name,created_by_account_id,last_verified_at)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,now())`, resource.OrganizationID, linkID, resource.ProjectID,
		resourceID, link.ConnectionID, link.RemoteOrganizationID, link.RemoteOrganizationName, link.RemoteProjectID, link.RemoteProjectName, resource.CreatedByAccountID)
	if err != nil {
		return supabaseintegration.ProjectLink{}, fmt.Errorf("create supabase project link: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return supabaseintegration.ProjectLink{}, err
	}
	link.ID = linkID
	link.IntegrationResourceID = resourceID
	link.ResourceSlug = resource.Slug
	link.ProjectID = resource.ProjectID
	link.OrganizationID = resource.OrganizationID
	link.Enabled = true
	return link, nil
}

func (r *Repository) ListProjectLinks(ctx context.Context, organizationID, projectID string) ([]supabaseintegration.ProjectLink, error) {
	rows, err := r.pg.Conn(ctx).QueryContext(ctx, projectLinksQuery+` WHERE l.organization_id=$1 AND l.project_id=$2 AND r.enabled ORDER BY r.slug`, organizationID, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]supabaseintegration.ProjectLink, 0)
	for rows.Next() {
		item, err := scanProjectLink(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (r *Repository) GetProjectLink(ctx context.Context, organizationID, projectID, resourceID string) (*supabaseintegration.ProjectLink, error) {
	item, err := scanProjectLink(r.pg.Conn(ctx).QueryRowContext(ctx, projectLinksQuery+` WHERE l.organization_id=$1 AND l.project_id=$2 AND l.integration_resource_id=$3`, organizationID, projectID, resourceID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &item, nil
}

const projectLinksQuery = `SELECT l.id,l.organization_id,l.project_id,l.integration_resource_id,r.slug,l.connection_id,
	c.display_name,l.remote_organization_rid,l.remote_organization_name,l.remote_project_rid,l.remote_project_name,
	r.enabled,l.last_verified_at,COALESCE(l.last_error_code,''),l.created_at,l.updated_at
	FROM wsp_supabase_project_links l JOIN wsp_integration_resources r
	ON r.organization_id=l.organization_id AND r.id=l.integration_resource_id
	JOIN wsp_supabase_connections c ON c.organization_id=l.organization_id AND c.id=l.connection_id`

func scanProjectLink(row interface{ Scan(...any) error }) (supabaseintegration.ProjectLink, error) {
	var item supabaseintegration.ProjectLink
	err := row.Scan(
		&item.ID, &item.OrganizationID, &item.ProjectID, &item.IntegrationResourceID, &item.ResourceSlug, &item.ConnectionID,
		&item.ConnectionDisplayName, &item.RemoteOrganizationID, &item.RemoteOrganizationName, &item.RemoteProjectID, &item.RemoteProjectName,
		&item.Enabled, &item.LastVerifiedAt, &item.LastErrorCode, &item.CreatedAt, &item.UpdatedAt)
	return item, err
}

func (r *Repository) RenameResource(ctx context.Context, organizationID, projectID, resourceID, slug, encryptionKey string) error {
	if !integration.ValidSlug(slug) {
		return fmt.Errorf("invalid integration slug %q", slug)
	}
	tx, err := r.pg.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var old string
	if err := tx.QueryRowContext(ctx, `SELECT slug FROM wsp_integration_resources WHERE organization_id=$1 AND project_id=$2 AND id=$3 FOR UPDATE`, organizationID, projectID, resourceID).Scan(&old); err != nil {
		return err
	}
	if encryptionKey == "" {
		var sensitive int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM wsp_variable_integration_references x JOIN wsp_variables v ON v.organization_id=x.organization_id AND v.id=x.variable_id WHERE x.organization_id=$1 AND x.integration_resource_id=$2 AND v.sensitive`, organizationID, resourceID).Scan(&sensitive); err != nil {
			return err
		}
		if sensitive > 0 {
			return errors.New("encryption key required to rename referenced sensitive templates")
		}
	}
	_, err = tx.ExecContext(ctx, `UPDATE wsp_variables v SET
		value=replace(v.value,$4,$5),updated_at=now()
		WHERE v.organization_id=$1 AND v.project_id=$2 AND NOT v.sensitive AND EXISTS(
		 SELECT 1 FROM wsp_variable_integration_references x WHERE x.organization_id=v.organization_id AND x.variable_id=v.id AND x.integration_resource_id=$3)`,
		organizationID, projectID, resourceID, "int."+old+".", "int."+slug+".")
	if err != nil {
		return err
	}
	if encryptionKey != "" {
		_, err = tx.ExecContext(ctx, `UPDATE wsp_vault_secrets s SET
			ciphertext=pgp_sym_encrypt(replace(pgp_sym_decrypt(s.ciphertext,$6),$4,$5),$6),rotated_at=now()
			FROM wsp_variables v
			WHERE s.organization_id=$1 AND v.organization_id=s.organization_id
			  AND v.project_id=$2 AND v.id=s.owner_id AND v.vault_secret_id=s.id
			  AND s.owner_kind='project_variable' AND s.purpose='reference_template'
			  AND EXISTS(SELECT 1 FROM wsp_variable_integration_references x
			    WHERE x.organization_id=v.organization_id AND x.variable_id=v.id AND x.integration_resource_id=$3)`,
			organizationID, projectID, resourceID, "int."+old+".", "int."+slug+".", encryptionKey)
		if err != nil {
			return err
		}
	}
	if _, err = tx.ExecContext(ctx, `UPDATE wsp_integration_resources SET slug=$4,updated_at=now() WHERE organization_id=$1 AND project_id=$2 AND id=$3`, organizationID, projectID, resourceID, slug); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *Repository) UnlinkProject(ctx context.Context, organizationID, projectID, resourceID string) error {
	tx, err := r.pg.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err = tx.ExecContext(ctx, `UPDATE wsp_integration_resources SET enabled=false,updated_at=now()
		WHERE organization_id=$1 AND project_id=$2 AND id=$3`, organizationID, projectID, resourceID); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE wsp_supabase_ticket_assignments SET status='failed',last_error_code='resource_unlinked',updated_at=now()
		WHERE organization_id=$1 AND project_id=$2 AND integration_resource_id=$3 AND status <> 'ready'`, organizationID, projectID, resourceID); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE wsp_supabase_operations SET status='failed',last_error_code='resource_unlinked',finished_at=now(),updated_at=now()
		WHERE organization_id=$1 AND project_id=$2 AND resource_id=$3 AND status IN('pending','running')`, organizationID, projectID, resourceID); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *Repository) ListIntegrationResources(ctx context.Context, organizationID, projectID string) ([]integration.Resource, error) {
	rows, err := r.pg.Conn(ctx).QueryContext(ctx, `SELECT id,organization_id,project_id,provider,slug,enabled,created_by_account_id,created_at,updated_at FROM wsp_integration_resources WHERE organization_id=$1 AND project_id=$2 ORDER BY slug`, organizationID, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]integration.Resource, 0)
	for rows.Next() {
		item, err := scanResource(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (r *Repository) GetIntegrationResourceBySlug(ctx context.Context, organizationID, projectID, slug string) (*integration.Resource, error) {
	return r.getResource(ctx, organizationID, projectID, "slug", slug)
}
func (r *Repository) GetIntegrationResourceByID(ctx context.Context, organizationID, projectID, id string) (*integration.Resource, error) {
	return r.getResource(ctx, organizationID, projectID, "id", id)
}
func (r *Repository) getResource(ctx context.Context, organizationID, projectID, column, value string) (*integration.Resource, error) {
	query := `SELECT id,organization_id,project_id,provider,slug,enabled,created_by_account_id,created_at,updated_at FROM wsp_integration_resources WHERE organization_id=$1 AND project_id=$2 AND ` + column + `=$3`
	item, err := scanResource(r.pg.Conn(ctx).QueryRowContext(ctx, query, organizationID, projectID, value))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &item, nil
}
func scanResource(row interface{ Scan(...any) error }) (integration.Resource, error) {
	var item integration.Resource
	err := row.Scan(&item.ID, &item.OrganizationID, &item.ProjectID, &item.Provider, &item.Slug, &item.Enabled, &item.CreatedByAccountID, &item.CreatedAt, &item.UpdatedAt)
	return item, err
}

func (r *Repository) EnsureTicketAssignments(ctx context.Context, organizationID, projectID, ticketID string) ([]supabaseintegration.Assignment, error) {
	tx, err := r.pg.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	_, err = tx.ExecContext(ctx, `INSERT INTO wsp_supabase_ticket_assignments(organization_id,project_id,integration_resource_id,project_link_id,ticket_id,provisioning_requested_at)
		SELECT l.organization_id,l.project_id,l.integration_resource_id,l.id,$3,now() FROM wsp_supabase_project_links l
		JOIN wsp_integration_resources r ON r.organization_id=l.organization_id AND r.id=l.integration_resource_id
		WHERE l.organization_id=$1 AND l.project_id=$2 AND r.enabled
		ON CONFLICT(organization_id,integration_resource_id,ticket_id) DO UPDATE SET
			provisioning_requested_at=now(),
			status=CASE
				WHEN wsp_supabase_ticket_assignments.status='ready' THEN 'ready'
				WHEN wsp_supabase_ticket_assignments.status='failed'
				 AND wsp_supabase_ticket_assignments.last_error_code IN ('needs_reconnect','missing_permission','resource_unlinked') THEN 'failed'
				ELSE 'pending'
			END,
			last_error_code=CASE
				WHEN wsp_supabase_ticket_assignments.status='ready'
				  OR (wsp_supabase_ticket_assignments.status='failed'
				   AND wsp_supabase_ticket_assignments.last_error_code IN ('needs_reconnect','missing_permission','resource_unlinked'))
				THEN wsp_supabase_ticket_assignments.last_error_code
				ELSE NULL
			END,
			updated_at=now()`, organizationID, projectID, ticketID)
	if err != nil {
		return nil, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO wsp_supabase_operations(
		organization_id,project_id,operation_kind,resource_id,project_link_id,ticket_assignment_id,status,idempotency_key
	) SELECT a.organization_id,a.project_id,'create_branch',a.integration_resource_id,a.project_link_id,a.id,
		CASE WHEN a.status='ready' THEN 'succeeded' ELSE 'pending' END,
		'supabase:ticket-environment:' || a.integration_resource_id::text || ':' || a.ticket_id::text
	FROM wsp_supabase_ticket_assignments a
	WHERE a.organization_id=$1 AND a.project_id=$2 AND a.ticket_id=$3
	ON CONFLICT(organization_id,idempotency_key) DO NOTHING`, organizationID, projectID, ticketID)
	if err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, assignmentQuery+` WHERE a.organization_id=$1 AND a.project_id=$2 AND a.ticket_id=$3 ORDER BY a.integration_resource_id`, organizationID, projectID, ticketID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]supabaseintegration.Assignment, 0)
	for rows.Next() {
		item, err := scanAssignment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return out, nil
}

const assignmentQuery = `SELECT a.id,a.organization_id,a.project_id,a.integration_resource_id,a.project_link_id,a.ticket_id,a.status,COALESCE(a.environment_rid,''),COALESCE(a.branch_rid,''),COALESCE(a.branch_name,''),COALESCE(a.last_error_code,''),a.created_at,a.updated_at,a.ready_at FROM wsp_supabase_ticket_assignments a`

func scanAssignment(row interface{ Scan(...any) error }) (supabaseintegration.Assignment, error) {
	var item supabaseintegration.Assignment
	err := row.Scan(&item.ID, &item.OrganizationID, &item.ProjectID, &item.IntegrationResourceID, &item.ProjectLinkID, &item.TicketID, &item.Status, &item.EnvironmentID, &item.BranchID, &item.BranchName, &item.LastErrorCode, &item.CreatedAt, &item.UpdatedAt, &item.ReadyAt)
	return item, err
}
func (r *Repository) GetTicketAssignment(ctx context.Context, organizationID, resourceID, ticketID string) (*supabaseintegration.Assignment, error) {
	item, err := scanAssignment(r.pg.Conn(ctx).QueryRowContext(ctx, assignmentQuery+` JOIN wsp_integration_resources r
		ON r.organization_id=a.organization_id AND r.id=a.integration_resource_id
		WHERE a.organization_id=$1 AND a.integration_resource_id=$2 AND a.ticket_id=$3 AND r.enabled`, organizationID, resourceID, ticketID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &item, nil
}
func (r *Repository) GetTicketAssignmentByID(ctx context.Context, organizationID, assignmentID string) (*supabaseintegration.Assignment, error) {
	item, err := scanAssignment(r.pg.Conn(ctx).QueryRowContext(ctx, assignmentQuery+` JOIN wsp_integration_resources r
		ON r.organization_id=a.organization_id AND r.id=a.integration_resource_id
		WHERE a.organization_id=$1 AND a.id=$2 AND r.enabled`, organizationID, assignmentID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &item, nil
}
func (r *Repository) MarkAssignmentProvisioning(ctx context.Context, organizationID, assignmentID string) error {
	tx, err := r.pg.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err = tx.ExecContext(ctx, `UPDATE wsp_supabase_ticket_assignments SET status='provisioning',last_error_code=NULL,updated_at=now() WHERE organization_id=$1 AND id=$2 AND status IN('pending','failed','provisioning')`, organizationID, assignmentID); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE wsp_supabase_operations SET status='running',attempt_count=attempt_count+1,last_error_code=NULL,finished_at=NULL,updated_at=now() WHERE organization_id=$1 AND ticket_assignment_id=$2 AND operation_kind='create_branch'`, organizationID, assignmentID); err != nil {
		return err
	}
	return tx.Commit()
}
func (r *Repository) MarkAssignmentReady(ctx context.Context, organizationID, assignmentID string, branch supabaseintegration.Branch) error {
	tx, err := r.pg.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err = tx.ExecContext(ctx, `UPDATE wsp_supabase_ticket_assignments SET status='ready',environment_rid=$3,branch_rid=$4,branch_name=$5,last_error_code=NULL,ready_at=now(),updated_at=now() WHERE organization_id=$1 AND id=$2`, organizationID, assignmentID, branch.ProjectRef, branch.ID, branch.Name); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE wsp_supabase_operations SET status='succeeded',remote_rid=$3,last_error_code=NULL,finished_at=now(),updated_at=now() WHERE organization_id=$1 AND ticket_assignment_id=$2 AND operation_kind='create_branch'`, organizationID, assignmentID, branch.ID); err != nil {
		return err
	}
	return tx.Commit()
}
func (r *Repository) MarkAssignmentFailed(ctx context.Context, organizationID, assignmentID, errorCode string) error {
	tx, err := r.pg.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err = tx.ExecContext(ctx, `UPDATE wsp_supabase_ticket_assignments SET status='failed',last_error_code=$3,updated_at=now() WHERE organization_id=$1 AND id=$2`, organizationID, assignmentID, errorCode); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE wsp_supabase_operations SET status='failed',last_error_code=$3,finished_at=now(),updated_at=now() WHERE organization_id=$1 AND ticket_assignment_id=$2 AND operation_kind='create_branch'`, organizationID, assignmentID, errorCode); err != nil {
		return err
	}
	return tx.Commit()
}
func (r *Repository) ListPendingAssignments(ctx context.Context, organizationID string, limit int) ([]supabaseintegration.Assignment, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := r.pg.Conn(ctx).QueryContext(ctx, assignmentQuery+` JOIN wsp_integration_resources r
		ON r.organization_id=a.organization_id AND r.id=a.integration_resource_id
		WHERE a.organization_id=$1 AND a.status IN('pending','provisioning','failed')
		AND (a.status <> 'failed' OR COALESCE(a.last_error_code,'') NOT IN ('needs_reconnect','missing_permission','resource_unlinked'))
		AND a.provisioning_requested_at IS NOT NULL AND r.enabled ORDER BY a.updated_at LIMIT $2`, organizationID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]supabaseintegration.Assignment, 0)
	for rows.Next() {
		item, err := scanAssignment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func localID(ctx context.Context, tx *sql.Tx, value string) (string, error) {
	if value != "" {
		return value, nil
	}
	var id string
	err := tx.QueryRowContext(ctx, `SELECT uuidv7()`).Scan(&id)
	return id, err
}
func upsertSecret(ctx context.Context, tx *sql.Tx, orgID, ownerKind, ownerID, purpose, value, encryptionKey, keyID string, expiresAt *time.Time) (string, error) {
	if keyID == "" {
		return "", errors.New("vault key id is required")
	}
	id, err := localID(ctx, tx, "")
	if err != nil {
		return "", err
	}
	var stored string
	err = tx.QueryRowContext(ctx, `INSERT INTO wsp_vault_secrets(organization_id,id,owner_kind,owner_id,purpose,ciphertext,key_id,expires_at)
		VALUES($1,$2,$3,$4,$5,pgp_sym_encrypt($6,$7),$8,$9)
		ON CONFLICT(organization_id,owner_kind,owner_id,purpose) DO UPDATE SET ciphertext=EXCLUDED.ciphertext,key_id=EXCLUDED.key_id,expires_at=EXCLUDED.expires_at,rotated_at=now()
		RETURNING id`, orgID, id, ownerKind, ownerID, purpose, value, encryptionKey, keyID, expiresAt).Scan(&stored)
	return stored, err
}
