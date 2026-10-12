package postgresql

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"naokiagents/service/core/domain/llmcredential"
	"naokiagents/service/core/ports/output"
	pginfra "naokiagents/service/infrastructure/postgresql"
)

type Repository struct{ pg *pginfra.Client }

var _ output.LLMOrgCredentialRepository = (*Repository)(nil)

func NewRepository(pg *pginfra.Client) *Repository {
	if pg == nil || pg.DB == nil {
		panic("llm org credentials: postgres client is required")
	}
	return &Repository{pg: pg}
}

const columns = `id, organization_id, provider, label, sealed_secret, secret_last4,
	config, status, verified_at, COALESCE(last_error, ''), COALESCE(created_by::text, ''),
	created_at, updated_at`

func (r *Repository) List(ctx context.Context, organizationID string) ([]llmcredential.Credential, error) {
	rows, err := r.pg.Conn(ctx).QueryContext(ctx, `SELECT `+columns+`
		FROM llm_org_credentials WHERE organization_id = $1::uuid ORDER BY provider`, organizationID)
	if err != nil {
		return nil, fmt.Errorf("list LLM credentials: %w", err)
	}
	defer rows.Close()
	var out []llmcredential.Credential
	for rows.Next() {
		credential, scanErr := scan(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		out = append(out, credential)
	}
	return out, rows.Err()
}

func (r *Repository) Get(ctx context.Context, organizationID, id string) (*llmcredential.Credential, error) {
	return r.one(ctx, `SELECT `+columns+` FROM llm_org_credentials
		WHERE organization_id = $1::uuid AND id = $2::uuid`, organizationID, id)
}

func (r *Repository) GetByProvider(ctx context.Context, organizationID string, provider llmcredential.Provider) (*llmcredential.Credential, error) {
	return r.one(ctx, `SELECT `+columns+` FROM llm_org_credentials
		WHERE organization_id = $1::uuid AND provider = $2`, organizationID, provider)
}

func (r *Repository) one(ctx context.Context, query string, args ...any) (*llmcredential.Credential, error) {
	credential, err := scan(r.pg.Conn(ctx).QueryRowContext(ctx, query, args...))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &credential, nil
}

func (r *Repository) Upsert(ctx context.Context, credential llmcredential.Credential) (llmcredential.Credential, error) {
	config, err := json.Marshal(struct {
		BaseURL string   `json:"base_url,omitempty"`
		Models  []string `json:"models,omitempty"`
	}{BaseURL: credential.BaseURL, Models: credential.Models})
	if err != nil {
		return llmcredential.Credential{}, fmt.Errorf("marshal LLM credential config: %w", err)
	}
	return scan(r.pg.Conn(ctx).QueryRowContext(ctx, `
		INSERT INTO llm_org_credentials
			(organization_id, provider, label, sealed_secret, secret_last4, config, status, created_by)
		VALUES ($1::uuid, $2, $3, $4, $5, $6, 'unverified', NULLIF($7, '')::uuid)
		ON CONFLICT (organization_id, provider) DO UPDATE SET
			label = EXCLUDED.label, sealed_secret = EXCLUDED.sealed_secret,
			secret_last4 = EXCLUDED.secret_last4, config = EXCLUDED.config,
			status = 'unverified', verified_at = NULL, last_error = NULL, updated_at = now()
		RETURNING `+columns,
		credential.OrganizationID, credential.Provider, credential.Label, credential.SealedSecret,
		credential.SecretLast4, config, credential.CreatedBy))
}

func (r *Repository) Delete(ctx context.Context, organizationID, id string) error {
	result, err := r.pg.Conn(ctx).ExecContext(ctx, `DELETE FROM llm_org_credentials
		WHERE organization_id = $1::uuid AND id = $2::uuid`, organizationID, id)
	if err != nil {
		return fmt.Errorf("delete LLM credential: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("read deleted LLM credential count: %w", err)
	}
	if rows == 0 {
		return llmcredential.ErrNotFound
	}
	return nil
}

func (r *Repository) SetVerification(ctx context.Context, organizationID, id string, status llmcredential.Status, verifiedAt *time.Time, lastError string) error {
	result, err := r.pg.Conn(ctx).ExecContext(ctx, `UPDATE llm_org_credentials SET
		status = $3, verified_at = $4, last_error = NULLIF($5, ''), updated_at = now()
		WHERE organization_id = $1::uuid AND id = $2::uuid`, organizationID, id, status, verifiedAt, lastError)
	if err != nil {
		return fmt.Errorf("update LLM credential verification: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return llmcredential.ErrNotFound
	}
	return nil
}

func (r *Repository) CountByOrganization(ctx context.Context, organizationID string) (int64, error) {
	var count int64
	if err := r.pg.Conn(ctx).QueryRowContext(ctx, `SELECT COUNT(*) FROM llm_org_credentials
		WHERE organization_id = $1::uuid`, organizationID).Scan(&count); err != nil {
		return 0, fmt.Errorf("count LLM credentials: %w", err)
	}
	return count, nil
}

type scanner interface{ Scan(...any) error }

func scan(row scanner) (llmcredential.Credential, error) {
	var credential llmcredential.Credential
	var raw []byte
	if err := row.Scan(&credential.ID, &credential.OrganizationID, &credential.Provider, &credential.Label,
		&credential.SealedSecret, &credential.SecretLast4, &raw, &credential.Status,
		&credential.VerifiedAt, &credential.LastError, &credential.CreatedBy,
		&credential.CreatedAt, &credential.UpdatedAt); err != nil {
		return llmcredential.Credential{}, err
	}
	var config struct {
		BaseURL string   `json:"base_url"`
		Models  []string `json:"models"`
	}
	if err := json.Unmarshal(raw, &config); err != nil {
		return llmcredential.Credential{}, fmt.Errorf("unmarshal LLM credential config: %w", err)
	}
	credential.BaseURL = config.BaseURL
	credential.Models = config.Models
	return credential, nil
}
