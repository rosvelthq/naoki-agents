package postgresql

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/llmmodelpolicy"
	"naokiagents/service/core/ports/output"
	pginfra "naokiagents/service/infrastructure/postgresql"
)

type Repository struct{ pg *pginfra.Client }

var _ output.LLMOrgModelRepository = (*Repository)(nil)

func NewRepository(pg *pginfra.Client) *Repository {
	if pg == nil || pg.DB == nil {
		panic("llm org models: postgres client is required")
	}
	return &Repository{pg: pg}
}

func (r *Repository) GetPolicy(ctx context.Context, organizationID string) (llmmodelpolicy.Policy, error) {
	conn := r.pg.Conn(ctx)
	rows, err := conn.QueryContext(ctx, `SELECT model, display_name, enabled
		FROM llm_org_models WHERE organization_id = $1::uuid ORDER BY created_at, model`, organizationID)
	if err != nil {
		return llmmodelpolicy.Policy{}, fmt.Errorf("list org models: %w", err)
	}
	defer rows.Close()
	policy := llmmodelpolicy.Policy{Defaults: map[llmmodelpolicy.Purpose]string{}}
	for rows.Next() {
		var m llmmodelpolicy.Model
		if err := rows.Scan(&m.ID, &m.DisplayName, &m.Enabled); err != nil {
			return llmmodelpolicy.Policy{}, fmt.Errorf("scan org model: %w", err)
		}
		policy.Models = append(policy.Models, m)
	}
	if err := rows.Err(); err != nil {
		return llmmodelpolicy.Policy{}, err
	}
	if len(policy.Models) == 0 {
		return policy, nil
	}
	defaults, err := conn.QueryContext(ctx, `SELECT purpose, model
		FROM llm_org_model_defaults WHERE organization_id = $1::uuid`, organizationID)
	if err != nil {
		return llmmodelpolicy.Policy{}, fmt.Errorf("list org model defaults: %w", err)
	}
	defer defaults.Close()
	for defaults.Next() {
		var purpose, model string
		if err := defaults.Scan(&purpose, &model); err != nil {
			return llmmodelpolicy.Policy{}, fmt.Errorf("scan org model default: %w", err)
		}
		policy.Defaults[llmmodelpolicy.Purpose(purpose)] = model
	}
	return policy, defaults.Err()
}

func (r *Repository) ReplacePolicy(ctx context.Context, organizationID string, policy llmmodelpolicy.Policy) error {
	tx, err := r.pg.DB.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin replace org models: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	// Defaults cascade from llm_org_models.
	if _, err := tx.ExecContext(ctx, `DELETE FROM llm_org_models WHERE organization_id = $1::uuid`, organizationID); err != nil {
		return fmt.Errorf("clear org models: %w", err)
	}
	for _, m := range policy.Models {
		if _, err := tx.ExecContext(ctx, `INSERT INTO llm_org_models (organization_id, model, display_name, enabled)
			VALUES ($1::uuid, $2, $3, $4)`, organizationID, m.ID, m.DisplayName, m.Enabled); err != nil {
			return fmt.Errorf("insert org model %s: %w", m.ID, err)
		}
	}
	for purpose, model := range policy.Defaults {
		if model == "" {
			continue
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO llm_org_model_defaults (organization_id, purpose, model)
			VALUES ($1::uuid, $2, $3)`, organizationID, string(purpose), model); err != nil {
			return fmt.Errorf("insert org model default %s: %w", purpose, err)
		}
	}
	return tx.Commit()
}
