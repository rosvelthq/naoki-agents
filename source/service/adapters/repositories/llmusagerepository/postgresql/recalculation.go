package postgresql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"naokiagents/service/core/domain/appvars"
	"naokiagents/service/core/domain/llmusage"
	"naokiagents/service/core/ports/output"
)

func (r *Repository) GetMessageForPricing(ctx context.Context, messageID string) (llmusage.Message, error) {
	var message llmusage.Message
	err := r.pg.DB.QueryRowContext(ctx, `
		SELECT id, turn_id, COALESCE(organization_id::text, ''), iteration,
			COALESCE(model, ''), prompt_tokens, completion_tokens, total_tokens,
			cache_read_tokens, cache_creation_tokens, credential_source, created_at
		FROM orc_llm_usage_messages
		WHERE id = $1::uuid`, messageID).Scan(
		&message.ID, &message.TurnID, &message.OrganizationID, &message.Iteration,
		&message.Model, &message.PromptTokens, &message.CompletionTokens, &message.TotalTokens,
		&message.CacheReadTokens, &message.CacheCreationTokens, &message.CredentialSource, &message.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return llmusage.Message{}, output.ErrLLMUsageMessageNotFound
		}
		return llmusage.Message{}, fmt.Errorf("get llm usage message for pricing: %w", err)
	}
	return message, nil
}

func (r *Repository) AppendMessageCalculation(ctx context.Context, messageID string, quote appvars.PriceQuote, reason string) error {
	if quote.ModelPricingID == "" || quote.ConversionID == "" || quote.USDCreditID == "" {
		return fmt.Errorf("append llm usage calculation: complete provenance is required")
	}
	if quote.PricedAt.IsZero() {
		return fmt.Errorf("append llm usage calculation: priced_at is required")
	}
	if !llmusage.IsCalculationReason(reason) {
		return fmt.Errorf("append llm usage calculation: invalid reason %q", reason)
	}
	tx, err := r.pg.DB.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin llm usage recalculation: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var (
		lockedID, turnID, pricingStatus, plateKind, turnCurrency string
		organizationID, plateID                                  sql.NullString
		turnCompleted                                            bool
	)
	if err := tx.QueryRowContext(ctx, `
		SELECT message.id, message.turn_id, message.pricing_status,
			turn_row.organization_id, turn_row.plate_kind, turn_row.plate_id,
			turn_row.currency_code, turn_row.completed_at IS NOT NULL
		FROM orc_llm_usage_messages message
		JOIN orc_llm_usage_turns turn_row ON turn_row.id = message.turn_id
		WHERE message.id = $1::uuid
		FOR UPDATE OF message`, messageID).Scan(
		&lockedID, &turnID, &pricingStatus, &organizationID, &plateKind, &plateID,
		&turnCurrency, &turnCompleted,
	); err != nil {
		return fmt.Errorf("lock llm usage message: %w", err)
	}
	var currentCost, currentCostFactor, currentCredits, currentCreditsFactor int64
	var currentCurrency sql.NullString
	err = tx.QueryRowContext(ctx, `
		SELECT computed_usd_cost_scaled, computed_cost_scale_factor,
			computed_credits_scaled, computed_credits_scale_factor, currency
		FROM orc_llm_usage_message_calculations
		WHERE message_id = $1::uuid
		ORDER BY created_at DESC, id DESC
		LIMIT 1`, messageID).Scan(
		&currentCost, &currentCostFactor, &currentCredits, &currentCreditsFactor, &currentCurrency,
	)
	if err != nil && err != sql.ErrNoRows {
		return fmt.Errorf("load current llm usage calculation: %w", err)
	}
	hasCurrent := err != sql.ErrNoRows
	if (pricingStatus == llmusage.PricingStatusPriced) != hasCurrent {
		return fmt.Errorf("append llm usage calculation: message pricing state is inconsistent")
	}
	if hasCurrent && currentCurrency.String != quote.CurrencyCode {
		return fmt.Errorf("append llm usage calculation: currency change from %s to %s is not supported", currentCurrency.String, quote.CurrencyCode)
	}
	if turnCompleted && turnCurrency != quote.CurrencyCode {
		return fmt.Errorf("append llm usage calculation: turn currency %s differs from quote currency %s", turnCurrency, quote.CurrencyCode)
	}

	_, err = tx.ExecContext(ctx, `
		INSERT INTO orc_llm_usage_message_calculations (
			message_id, ich_tokens, icm_tokens, out_tokens,
			currency, model_slug, computed_usd_cost_scaled,
			computed_cost_scale_factor, computed_credits_scaled, computed_credits_scale_factor,
			computed_model_pricing_id,
			computed_conversion_id, computed_usd_credit_id, priced_at, reason
		)
		SELECT message.id, message.cache_read_tokens,
			message.prompt_tokens + message.cache_creation_tokens,
			message.completion_tokens, $5, message.model, $6, $7, $8, $9,
			$2::uuid, $3::uuid, $4::uuid, $10, $11
		FROM orc_llm_usage_messages message
		WHERE message.id = $1::uuid`, messageID, quote.ModelPricingID,
		quote.ConversionID, quote.USDCreditID, quote.CurrencyCode,
		quote.CostScaled, normalizeScaleFactor(quote.CostScaleFactor),
		quote.CreditsScaled, normalizeCreditsScaleFactor(quote.CreditsScaleFactor),
		quote.PricedAt.UTC(), reason)
	if err != nil {
		return fmt.Errorf("append llm usage calculation: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE orc_llm_usage_messages
		SET pricing_status = 'priced', pricing_error = NULL
		WHERE id = $1::uuid`, messageID); err != nil {
		return fmt.Errorf("mark llm usage message priced: %w", err)
	}
	deltaCost := llmusage.DeltaCanonicalCost(
		llmusage.Money{Scaled: quote.CostScaled, Factor: quote.CostScaleFactor},
		llmusage.Money{Scaled: currentCost, Factor: currentCostFactor},
	)
	deltaCredits := llmusage.DeltaCanonicalCredits(
		llmusage.Money{Scaled: quote.CreditsScaled, Factor: quote.CreditsScaleFactor},
		llmusage.Money{Scaled: currentCredits, Factor: currentCreditsFactor},
	)
	if turnCompleted {
		if _, err := tx.ExecContext(ctx, `
			UPDATE orc_llm_usage_turns
			SET cost_scaled = cost_scaled + $2,
				cost_scale_factor = 1000000,
				credits_scaled = credits_scaled + $3,
				credits_scale_factor = 1000000,
				updated_at = now()
			WHERE id = $1::uuid`, turnID, deltaCost, deltaCredits); err != nil {
			return fmt.Errorf("apply llm usage turn correction delta: %w", err)
		}
	}
	if turnCompleted && organizationID.Valid && plateKind != "" && plateKind != llmusage.PlateUnknown && plateID.Valid {
		unpricedReduction := 0
		if pricingStatus == llmusage.PricingStatusUnpriced {
			unpricedReduction = 1
		}
		result, updateErr := tx.ExecContext(ctx, `
			UPDATE orc_llm_usage_plates
			SET cost_scaled = cost_scaled + $5,
				cost_scale_factor = 1000000,
				credits_scaled = credits_scaled + $7,
				credits_scale_factor = 1000000,
				unpriced_messages = unpriced_messages - $6,
				updated_at = now()
			WHERE organization_id = $1::uuid AND plate_kind = $2
				AND plate_id = $3 AND currency_code = $4`,
			organizationID.String, plateKind, plateID.String, quote.CurrencyCode,
			deltaCost, unpricedReduction, deltaCredits,
		)
		if updateErr != nil {
			return fmt.Errorf("apply llm usage plate correction delta: %w", updateErr)
		}
		rows, rowsErr := result.RowsAffected()
		if rowsErr != nil {
			return fmt.Errorf("read llm usage plate correction result: %w", rowsErr)
		}
		if rows != 1 {
			return fmt.Errorf("apply llm usage plate correction delta: plate projection missing")
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit llm usage recalculation: %w", err)
	}
	return nil
}
