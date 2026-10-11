package postgresql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"naokiagents/service/core/domain/llmusage"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/postgresql"
)

var _ output.LLMUsageRepository = (*Repository)(nil)

type Repository struct {
	pg *postgresql.Client
}

func NewRepository(pg *postgresql.Client) *Repository {
	if pg == nil || pg.DB == nil {
		panic("llmusagerepository: postgres client is required")
	}
	return &Repository{pg: pg}
}

const turnColumns = `
	id, organization_id, project_id, account_id, turn_kind, plate_kind, plate_id, job_id,
	model, stop_reason, iteration_count, prompt_tokens, completion_tokens, total_tokens,
	cache_read_tokens, cache_creation_tokens, cost_scaled, cost_scale_factor,
	credits_scaled, credits_scale_factor, currency_code,
	credential_source,
	started_at, completed_at, created_at, updated_at`

const insertTurnSQL = `
		INSERT INTO orc_llm_usage_turns (
			organization_id, project_id, account_id, turn_kind, plate_kind, plate_id, job_id,
			model, currency_code, credential_source
		) VALUES (
			NULLIF($1, '')::uuid, NULLIF($2, '')::uuid, NULLIF($3, '')::uuid,
			$4, $5, NULLIF($6, ''), NULLIF($7, '')::uuid,
			NULLIF($8, ''), $9, $10
		)
		RETURNING ` + turnColumns

const insertMessageSQL = `
		WITH upserted AS (
		INSERT INTO orc_llm_usage_messages (
			turn_id, organization_id, iteration, model,
			prompt_tokens, completion_tokens, total_tokens,
			cache_read_tokens, cache_creation_tokens,
			cost_scaled, cost_scale_factor, credits_scaled, credits_scale_factor, currency_code,
			finish_reason, error, credential_source, pricing_status, pricing_error
		) VALUES (
			$1, NULLIF($2, '')::uuid, $3, NULLIF($4, ''),
			$5, $6, $7, $8, $9, $10, $20, $21, $22, $11,
			NULLIF($12, ''), NULLIF($13, ''), $23, $18, NULLIF($19, '')
		)
		ON CONFLICT (turn_id, iteration) DO UPDATE SET
			iteration = orc_llm_usage_messages.iteration
		RETURNING id, pricing_status
		)
		INSERT INTO orc_llm_usage_message_calculations (
			message_id, ich_tokens, icm_tokens, out_tokens,
			currency, model_slug, computed_usd_cost_scaled,
			computed_cost_scale_factor, computed_credits_scaled, computed_credits_scale_factor,
			computed_model_pricing_id,
			computed_conversion_id, computed_usd_credit_id, priced_at, reason
		)
		SELECT id, $8, $5 + $9, $6, $11, $4, $10, $20, $21, $22,
			NULLIF($14, '')::uuid, NULLIF($15, '')::uuid,
			NULLIF($16, '')::uuid, $17, 'initial'
		FROM upserted
		WHERE pricing_status = 'priced' AND NULLIF($14, '') IS NOT NULL
			AND NOT EXISTS (
				SELECT 1 FROM orc_llm_usage_message_calculations calculation
				WHERE calculation.message_id = upserted.id
			)`

// sqlRescale mirrors llmusage.MulDivRound / Rescale for aggregate queries.
// Third arg must be bigint-typed so Postgres resolves orc_llm_rescale_scaled(bigint,bigint,bigint).
const sqlRescaleCostExpr = `orc_llm_rescale_scaled(message.cost_scaled, message.cost_scale_factor, 1000000::bigint)`
const sqlRescaleCreditsExpr = `orc_llm_rescale_scaled(message.credits_scaled, message.credits_scale_factor, 1000000::bigint)`

const bumpPlateSQL = `
		INSERT INTO orc_llm_usage_plates (
			organization_id, plate_kind, plate_id, currency_code, turn_count,
			prompt_tokens, completion_tokens, total_tokens,
			cache_read_tokens, cache_creation_tokens, cost_scaled, cost_scale_factor,
			credits_scaled, credits_scale_factor,
			unpriced_messages, updated_at
		)
		SELECT turn_row.organization_id, turn_row.plate_kind, turn_row.plate_id,
			turn_row.currency_code, 1,
			COALESCE(SUM(message.prompt_tokens), 0),
			COALESCE(SUM(message.completion_tokens), 0),
			COALESCE(SUM(message.total_tokens), 0),
			COALESCE(SUM(message.cache_read_tokens), 0),
			COALESCE(SUM(message.cache_creation_tokens), 0),
			COALESCE(SUM(` + sqlRescaleCostExpr + `), 0),
			1000000,
			COALESCE(SUM(` + sqlRescaleCreditsExpr + `), 0),
			1000000,
			COUNT(*) FILTER (WHERE message.pricing_status = 'unpriced'), now()
		FROM orc_llm_usage_turns turn_row
		LEFT JOIN orc_llm_usage_message_effective message
			ON message.turn_id = turn_row.id
			AND message.currency_code = turn_row.currency_code
		WHERE turn_row.id = $1
			AND turn_row.completed_at IS NOT NULL
			AND turn_row.organization_id IS NOT NULL
			AND turn_row.plate_id IS NOT NULL
		GROUP BY turn_row.organization_id, turn_row.plate_kind,
			turn_row.plate_id, turn_row.currency_code
		ON CONFLICT (organization_id, plate_kind, plate_id, currency_code) DO UPDATE SET
			turn_count = orc_llm_usage_plates.turn_count + 1,
			prompt_tokens = orc_llm_usage_plates.prompt_tokens + EXCLUDED.prompt_tokens,
			completion_tokens = orc_llm_usage_plates.completion_tokens + EXCLUDED.completion_tokens,
			total_tokens = orc_llm_usage_plates.total_tokens + EXCLUDED.total_tokens,
			cache_read_tokens = orc_llm_usage_plates.cache_read_tokens + EXCLUDED.cache_read_tokens,
			cache_creation_tokens = orc_llm_usage_plates.cache_creation_tokens + EXCLUDED.cache_creation_tokens,
			cost_scaled = orc_llm_usage_plates.cost_scaled + EXCLUDED.cost_scaled,
			cost_scale_factor = EXCLUDED.cost_scale_factor,
			credits_scaled = orc_llm_usage_plates.credits_scaled + EXCLUDED.credits_scaled,
			credits_scale_factor = EXCLUDED.credits_scale_factor,
			unpriced_messages = orc_llm_usage_plates.unpriced_messages + EXCLUDED.unpriced_messages,
			updated_at = now()
		RETURNING organization_id, plate_kind, plate_id, currency_code, turn_count,
			prompt_tokens, completion_tokens, total_tokens, cost_scaled, cost_scale_factor,
			credits_scaled, credits_scale_factor, unpriced_messages`

const sumOrganizationSQL = `
		SELECT COUNT(DISTINCT turn_row.id)::bigint,
			COALESCE(SUM(message.prompt_tokens), 0)::bigint,
			COALESCE(SUM(message.completion_tokens), 0)::bigint,
			COALESCE(SUM(message.total_tokens), 0)::bigint,
			COALESCE(SUM(` + sqlRescaleCostExpr + `), 0)::bigint,
			1000000::bigint,
			COALESCE(SUM(` + sqlRescaleCreditsExpr + `), 0)::bigint,
			1000000::bigint,
			COUNT(*) FILTER (WHERE message.pricing_status = 'unpriced')::bigint
		FROM orc_llm_usage_turns turn_row
		LEFT JOIN orc_llm_usage_message_effective message ON message.turn_id = turn_row.id
		WHERE turn_row.organization_id = $1::uuid
			AND turn_row.currency_code = $2
			AND COALESCE(message.currency_code, $2) = $2
			AND turn_row.completed_at IS NOT NULL
			AND ($3::timestamptz IS NULL OR turn_row.completed_at >= $3)
			AND ($4::timestamptz IS NULL OR turn_row.completed_at < $4)`

const recoverOpenTurnsSQL = `
		WITH stale AS (
			SELECT id
			FROM orc_llm_usage_turns
			WHERE completed_at IS NULL AND started_at < $1
			ORDER BY started_at ASC
			LIMIT $2
			FOR UPDATE SKIP LOCKED
		), agg AS (
			SELECT
				stale.id AS turn_id,
				COUNT(message.id)::int AS iteration_count,
				COALESCE(SUM(message.prompt_tokens), 0) AS prompt_tokens,
				COALESCE(SUM(message.completion_tokens), 0) AS completion_tokens,
				COALESCE(SUM(message.total_tokens), 0) AS total_tokens,
				COALESCE(SUM(message.cache_read_tokens), 0) AS cache_read_tokens,
				COALESCE(SUM(message.cache_creation_tokens), 0) AS cache_creation_tokens,
				COALESCE(SUM(` + sqlRescaleCostExpr + `), 0) AS cost_scaled,
				1000000 AS cost_scale_factor,
				COALESCE(SUM(` + sqlRescaleCreditsExpr + `), 0) AS credits_scaled,
				1000000 AS credits_scale_factor
			FROM stale
			JOIN orc_llm_usage_turns turn_row ON turn_row.id = stale.id
			LEFT JOIN orc_llm_usage_message_effective message
				ON message.turn_id = stale.id
				AND message.currency_code = turn_row.currency_code
			GROUP BY stale.id
		), closed AS (
			UPDATE orc_llm_usage_turns turn_row SET
				iteration_count = agg.iteration_count,
				prompt_tokens = agg.prompt_tokens,
				completion_tokens = agg.completion_tokens,
				total_tokens = agg.total_tokens,
				cache_read_tokens = agg.cache_read_tokens,
				cache_creation_tokens = agg.cache_creation_tokens,
				cost_scaled = agg.cost_scaled,
				cost_scale_factor = agg.cost_scale_factor,
				credits_scaled = agg.credits_scaled,
				credits_scale_factor = agg.credits_scale_factor,
				completed_at = now(),
				updated_at = now()
			FROM agg
			WHERE turn_row.id = agg.turn_id AND turn_row.completed_at IS NULL
			RETURNING turn_row.id, turn_row.organization_id, turn_row.plate_kind, turn_row.plate_id
		)
		SELECT id, organization_id, plate_kind, plate_id FROM closed`

func (r *Repository) StartTurn(ctx context.Context, attr llmusage.Attribution) (llmusage.Turn, error) {
	return insertTurn(ctx, r.pg.DB, normalizeAttr(attr))
}

func (r *Repository) FinalizeTurn(ctx context.Context, in output.FinalizeTurnInput) (llmusage.Turn, llmusage.PlateTotals, error) {
	attr := normalizeAttr(in.Attr)
	patch := in.Patch
	completedAt := time.Now().UTC()
	if patch.CompletedAt != nil {
		completedAt = patch.CompletedAt.UTC()
	}

	tx, err := r.pg.DB.BeginTx(ctx, nil)
	if err != nil {
		return llmusage.Turn{}, llmusage.PlateTotals{}, fmt.Errorf("begin llm usage finalize: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	turnID := in.TurnID
	if turnID == "" {
		created, createErr := insertTurn(ctx, tx, attr)
		if createErr != nil {
			return llmusage.Turn{}, llmusage.PlateTotals{}, fmt.Errorf("late start llm usage turn: %w", createErr)
		}
		turnID = created.ID
	}

	for _, msg := range in.Messages {
		if err := insertMessage(ctx, tx, turnID, attr.OrganizationID, msg, attr.CurrencyCode); err != nil {
			return llmusage.Turn{}, llmusage.PlateTotals{}, err
		}
	}

	turn, err := scanTurn(tx.QueryRowContext(ctx, `
		UPDATE orc_llm_usage_turns SET
			model = COALESCE(NULLIF($2, ''), model),
			stop_reason = NULLIF($3, ''),
			iteration_count = $4,
			prompt_tokens = $5,
			completion_tokens = $6,
			total_tokens = $7,
			cache_read_tokens = $8,
			cache_creation_tokens = $9,
			cost_scaled = COALESCE((
				SELECT SUM(`+sqlRescaleCostExpr+`)
				FROM orc_llm_usage_message_effective message
				WHERE message.turn_id = $1
					AND message.currency_code = $11
			), $10),
			cost_scale_factor = 1000000,
			credits_scaled = COALESCE((
				SELECT SUM(`+sqlRescaleCreditsExpr+`)
				FROM orc_llm_usage_message_effective message
				WHERE message.turn_id = $1
					AND message.currency_code = $11
			), $13),
			credits_scale_factor = 1000000,
			currency_code = $11,
			credential_source = $14,
			completed_at = $12,
			updated_at = now()
		WHERE id = $1 AND completed_at IS NULL
		RETURNING `+turnColumns,
		turnID, patch.Model, patch.StopReason, patch.IterationCount,
		patch.PromptTokens, patch.CompletionTokens, patch.TotalTokens,
		patch.CacheReadTokens, patch.CacheCreationTokens,
		llmusage.CanonicalCost(patch.CostScaled, patch.CostScaleFactor),
		attr.CurrencyCode, completedAt,
		llmusage.CanonicalCredits(patch.CreditsScaled, patch.CreditsScaleFactor),
		attr.CredentialSource,
	))
	if errors.Is(err, sql.ErrNoRows) {
		existing, loadErr := scanTurn(tx.QueryRowContext(ctx, `
			SELECT `+turnColumns+` FROM orc_llm_usage_turns WHERE id = $1`, turnID))
		if loadErr != nil {
			return llmusage.Turn{}, llmusage.PlateTotals{}, loadErr
		}
		plate, sumErr := r.sumPlateTx(ctx, tx, existing.OrganizationID, existing.PlateKind, existing.PlateID, existing.CurrencyCode)
		if sumErr != nil {
			return llmusage.Turn{}, llmusage.PlateTotals{}, sumErr
		}
		if commitErr := tx.Commit(); commitErr != nil {
			return llmusage.Turn{}, llmusage.PlateTotals{}, fmt.Errorf("commit llm usage finalize (noop): %w", commitErr)
		}
		return existing, plate, nil
	}
	if err != nil {
		return llmusage.Turn{}, llmusage.PlateTotals{}, err
	}

	var plate llmusage.PlateTotals
	if turn.OrganizationID != "" &&
		turn.PlateKind != "" &&
		turn.PlateKind != llmusage.PlateUnknown &&
		turn.PlateID != "" {
		plate, err = bumpPlateTx(ctx, tx, turn.ID)
		if err != nil {
			return llmusage.Turn{}, llmusage.PlateTotals{}, err
		}
	}

	if err := tx.Commit(); err != nil {
		return llmusage.Turn{}, llmusage.PlateTotals{}, fmt.Errorf("commit llm usage finalize: %w", err)
	}
	return turn, plate, nil
}

func (r *Repository) RecordMessage(ctx context.Context, msg llmusage.Message) error {
	if msg.TurnID == "" {
		return fmt.Errorf("llmusage: turn_id is required")
	}
	return insertMessage(ctx, r.pg.DB, msg.TurnID, msg.OrganizationID, msg, llmusage.CurrencyUSD)
}

func (r *Repository) ListOpenTurns(ctx context.Context, startedBefore time.Time, limit int) ([]llmusage.Turn, error) {
	if limit <= 0 {
		limit = 100
	}
	if limit > 1000 {
		limit = 1000
	}
	if startedBefore.IsZero() {
		startedBefore = time.Now().UTC()
	}
	rows, err := r.pg.DB.QueryContext(ctx, `
		SELECT `+turnColumns+`
		FROM orc_llm_usage_turns
		WHERE completed_at IS NULL AND started_at < $1
		ORDER BY started_at ASC
		LIMIT $2`, startedBefore.UTC(), limit)
	if err != nil {
		return nil, fmt.Errorf("list open llm usage turns: %w", err)
	}
	defer rows.Close()
	var out []llmusage.Turn
	for rows.Next() {
		turn, scanErr := scanTurn(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		out = append(out, turn)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list open llm usage turns: %w", err)
	}
	return out, nil
}

func (r *Repository) RecoverOpenTurns(ctx context.Context, startedBefore time.Time, limit int) (int, error) {
	if limit <= 0 {
		limit = 100
	}
	if limit > 1000 {
		limit = 1000
	}
	if startedBefore.IsZero() {
		startedBefore = time.Now().UTC()
	}

	tx, err := r.pg.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("begin llm usage recover: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	rows, err := tx.QueryContext(ctx, recoverOpenTurnsSQL, startedBefore.UTC(), limit)
	if err != nil {
		return 0, fmt.Errorf("recover open llm usage turns: %w", err)
	}

	type closedTurn struct {
		id, orgID, plateKind, plateID string
	}
	var closed []closedTurn
	for rows.Next() {
		var row closedTurn
		var orgID, plateID sql.NullString
		if scanErr := rows.Scan(&row.id, &orgID, &row.plateKind, &plateID); scanErr != nil {
			rows.Close()
			return 0, fmt.Errorf("scan recovered llm usage turn: %w", scanErr)
		}
		row.orgID = orgID.String
		row.plateID = plateID.String
		closed = append(closed, row)
	}
	if err := rows.Close(); err != nil {
		return 0, err
	}
	if err := rows.Err(); err != nil {
		return 0, fmt.Errorf("recover open llm usage turns: %w", err)
	}

	for _, turn := range closed {
		if turn.orgID == "" || turn.plateKind == "" || turn.plateKind == llmusage.PlateUnknown || turn.plateID == "" {
			continue
		}
		if _, err := bumpPlateTx(ctx, tx, turn.id); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("commit llm usage recover: %w", err)
	}
	return len(closed), nil
}

func (r *Repository) SumPlate(ctx context.Context, organizationID, plateKind, plateID, currencyCode string) (llmusage.PlateTotals, error) {
	currencyCode = llmusage.NormalizeCurrencyCode(currencyCode)
	if organizationID == "" || plateKind == "" || plateID == "" {
		return llmusage.PlateTotals{}, nil
	}
	return r.sumPlateTx(ctx, r.pg.DB, organizationID, plateKind, plateID, currencyCode)
}

func (r *Repository) SumOrganization(ctx context.Context, organizationID, currencyCode string, from, to time.Time) (llmusage.PeriodTotals, error) {
	currencyCode = llmusage.NormalizeCurrencyCode(currencyCode)
	out := llmusage.PeriodTotals{OrganizationID: organizationID, CurrencyCode: currencyCode}
	if organizationID == "" {
		return out, nil
	}
	err := r.pg.DB.QueryRowContext(ctx, sumOrganizationSQL,
		organizationID, currencyCode, nullableTime(from), nullableTime(to),
	).Scan(
		&out.TurnCount, &out.PromptTokens, &out.CompletionTokens, &out.TotalTokens,
		&out.CostScaled, &out.CostScaleFactor, &out.CreditsScaled, &out.CreditsScaleFactor,
		&out.UnpricedMessages,
	)
	if err != nil {
		return llmusage.PeriodTotals{}, fmt.Errorf("sum organization usage: %w", err)
	}
	return out, nil
}

func nullableTime(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t.UTC()
}

type queryRower interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func (r *Repository) sumPlateTx(ctx context.Context, q queryRower, organizationID, plateKind, plateID, currencyCode string) (llmusage.PlateTotals, error) {
	currencyCode = llmusage.NormalizeCurrencyCode(currencyCode)
	if organizationID == "" || plateKind == "" || plateID == "" {
		return llmusage.PlateTotals{OrganizationID: organizationID, PlateKind: plateKind, PlateID: plateID, CurrencyCode: currencyCode}, nil
	}
	var out llmusage.PlateTotals
	err := q.QueryRowContext(ctx, `
		SELECT organization_id, plate_kind, plate_id, currency_code, turn_count,
			prompt_tokens, completion_tokens, total_tokens, cost_scaled, cost_scale_factor,
			credits_scaled, credits_scale_factor, unpriced_messages
		FROM orc_llm_usage_plates
		WHERE organization_id = $1::uuid AND plate_kind = $2
			AND plate_id = $3 AND currency_code = $4`,
		organizationID, plateKind, plateID, currencyCode,
	).Scan(
		&out.OrganizationID, &out.PlateKind, &out.PlateID, &out.CurrencyCode, &out.TurnCount,
		&out.PromptTokens, &out.CompletionTokens, &out.TotalTokens,
		&out.CostScaled, &out.CostScaleFactor, &out.CreditsScaled, &out.CreditsScaleFactor,
		&out.UnpricedMessages,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return llmusage.PlateTotals{OrganizationID: organizationID, PlateKind: plateKind, PlateID: plateID, CurrencyCode: currencyCode}, nil
	}
	if err != nil {
		return llmusage.PlateTotals{}, fmt.Errorf("sum plate usage: %w", err)
	}
	return out, nil
}

func bumpPlateTx(ctx context.Context, q queryRower, turnID string) (llmusage.PlateTotals, error) {
	var out llmusage.PlateTotals
	err := q.QueryRowContext(ctx, bumpPlateSQL, turnID).Scan(
		&out.OrganizationID, &out.PlateKind, &out.PlateID, &out.CurrencyCode, &out.TurnCount,
		&out.PromptTokens, &out.CompletionTokens, &out.TotalTokens,
		&out.CostScaled, &out.CostScaleFactor, &out.CreditsScaled, &out.CreditsScaleFactor,
		&out.UnpricedMessages,
	)
	if err != nil {
		return llmusage.PlateTotals{}, fmt.Errorf("bump llm usage plate: %w", err)
	}
	return out, nil
}

func normalizeAttr(attr llmusage.Attribution) llmusage.Attribution {
	attr = llmusage.NormalizeAttribution(attr)
	if attr.ProjectID != "" && attr.OrganizationID == "" {
		attr.ProjectID = ""
	}
	return attr
}

func insertTurn(ctx context.Context, q queryRower, attr llmusage.Attribution) (llmusage.Turn, error) {
	turn, err := scanTurn(q.QueryRowContext(ctx, insertTurnSQL, turnInsertArgs(attr)...))
	if err != nil && attr.ProjectID != "" && postgresql.IsForeignKeyViolation(err) {
		// Stale/mismatched project must not drop the billed turn; keep org.
		attr.ProjectID = ""
		turn, err = scanTurn(q.QueryRowContext(ctx, insertTurnSQL, turnInsertArgs(attr)...))
	}
	return turn, err
}

func turnInsertArgs(attr llmusage.Attribution) []any {
	return []any{
		attr.OrganizationID, attr.ProjectID, attr.AccountID,
		attr.TurnKind, attr.PlateKind, attr.PlateID, attr.JobID,
		attr.Model, attr.CurrencyCode,
		attr.CredentialSource,
	}
}

type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

func insertMessage(ctx context.Context, q execer, turnID, orgID string, msg llmusage.Message, fallbackCurrency string) error {
	if msg.Iteration < 1 {
		return fmt.Errorf("llmusage: iteration must be >= 1")
	}
	currency := msg.CurrencyCode
	if strings.TrimSpace(currency) == "" {
		currency = fallbackCurrency
	}
	currency = llmusage.NormalizeCurrencyCode(currency)
	status := msg.PricingStatus
	pricingError := msg.PricingError
	if status == "" {
		if msg.ModelPricingID != "" {
			status = llmusage.PricingStatusPriced
		} else {
			status = llmusage.PricingStatusUnpriced
			pricingError = llmusage.PricingErrorCatalogMiss
		}
	}
	_, err := q.ExecContext(ctx, insertMessageSQL,
		turnID, orgID, msg.Iteration, msg.Model,
		msg.PromptTokens, msg.CompletionTokens, msg.TotalTokens,
		msg.CacheReadTokens, msg.CacheCreationTokens, msg.CostScaled, currency,
		msg.FinishReason, llmusage.SanitizeMessageError(msg.Error),
		msg.ModelPricingID, msg.ConversionID, msg.USDCreditID,
		msg.PricedAt, status, pricingError,
		normalizeScaleFactor(msg.CostScaleFactor),
		msg.CreditsScaled, normalizeCreditsScaleFactor(msg.CreditsScaleFactor),
		normalizeCredentialSource(msg.CredentialSource),
	)
	if err != nil {
		return fmt.Errorf("record llm usage message: %w", err)
	}
	return nil
}

func scanTurn(row interface {
	Scan(dest ...any) error
}) (llmusage.Turn, error) {
	var (
		turn                                 llmusage.Turn
		orgID, projectID, accountID, plateID sql.NullString
		jobID, model, stopReason             sql.NullString
		completedAt                          sql.NullTime
	)
	err := row.Scan(
		&turn.ID, &orgID, &projectID, &accountID, &turn.TurnKind, &turn.PlateKind, &plateID, &jobID,
		&model, &stopReason, &turn.IterationCount, &turn.PromptTokens, &turn.CompletionTokens, &turn.TotalTokens,
		&turn.CacheReadTokens, &turn.CacheCreationTokens,
		&turn.CostScaled, &turn.CostScaleFactor, &turn.CreditsScaled, &turn.CreditsScaleFactor,
		&turn.CurrencyCode,
		&turn.CredentialSource,
		&turn.StartedAt, &completedAt, &turn.CreatedAt, &turn.UpdatedAt,
	)
	if err != nil {
		return llmusage.Turn{}, fmt.Errorf("scan llm usage turn: %w", err)
	}
	turn.OrganizationID = orgID.String
	turn.ProjectID = projectID.String
	turn.AccountID = accountID.String
	turn.PlateID = plateID.String
	turn.JobID = jobID.String
	turn.Model = model.String
	turn.StopReason = stopReason.String
	if completedAt.Valid {
		t := completedAt.Time
		turn.CompletedAt = &t
	}
	return turn, nil
}

func normalizeScaleFactor(scaleFactor int64) int64 {
	return llmusage.NormalizeFactor(scaleFactor)
}

func normalizeCreditsScaleFactor(scaleFactor int64) int64 {
	return llmusage.NormalizeCreditsFactor(scaleFactor)
}

func normalizeCredentialSource(source string) string {
	if source == llmusage.CredentialSourceOrg {
		return source
	}
	return llmusage.CredentialSourcePlatform
}
