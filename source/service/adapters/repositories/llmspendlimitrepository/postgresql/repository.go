package postgresql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"naokiagents/service/core/domain/llmspendlimit"
	"naokiagents/service/core/ports/output"
	pginfra "naokiagents/service/infrastructure/postgresql"
)

type Repository struct{ pg *pginfra.Client }

var _ output.LLMSpendLimitRepository = (*Repository)(nil)

func NewRepository(pg *pginfra.Client) *Repository {
	if pg == nil || pg.DB == nil {
		panic("llm spend limits: postgres client is required")
	}
	return &Repository{pg: pg}
}

func (r *Repository) Get(ctx context.Context, organizationID string) (llmspendlimit.Limit, error) {
	out := llmspendlimit.Limit{OrganizationID: organizationID}
	if organizationID == "" {
		return out, nil
	}
	err := r.pg.Conn(ctx).QueryRowContext(ctx, `SELECT monthly_token_limit, monthly_credit_limit_scaled, updated_at, COALESCE(updated_by::text, '') FROM org_llm_monthly_limits WHERE organization_id = $1::uuid`, organizationID).Scan(&out.MonthlyTokenLimit, &out.MonthlyCreditLimitScaled, &out.UpdatedAt, &out.UpdatedBy)
	if errors.Is(err, sql.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return llmspendlimit.Limit{}, fmt.Errorf("get LLM spend limit: %w", err)
	}
	return out, nil
}

func (r *Repository) Put(ctx context.Context, limit llmspendlimit.Limit) error {
	if limit.OrganizationID == "" {
		return llmspendlimit.ErrInvalid
	}
	if err := limit.Validate(); err != nil {
		return err
	}
	_, err := r.pg.Conn(ctx).ExecContext(ctx, `INSERT INTO org_llm_monthly_limits (organization_id, monthly_token_limit, monthly_credit_limit_scaled, updated_by) VALUES ($1::uuid, $2, $3, NULLIF($4, '')::uuid) ON CONFLICT (organization_id) DO UPDATE SET monthly_token_limit = EXCLUDED.monthly_token_limit, monthly_credit_limit_scaled = EXCLUDED.monthly_credit_limit_scaled, updated_by = EXCLUDED.updated_by, updated_at = now()`, limit.OrganizationID, limit.MonthlyTokenLimit, limit.MonthlyCreditLimitScaled, limit.UpdatedBy)
	if err != nil {
		return fmt.Errorf("put LLM spend limit: %w", err)
	}
	return nil
}
