package postgresql

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"
	"strings"
	"time"

	"naokiagents/service/core/domain/appvars"
	"naokiagents/service/core/ports/output"
)

var functionNameRE = regexp.MustCompile(`^apv_fnload_[a-z0-9_]+$`)

type Repository struct{ db *sql.DB }

var _ output.AppvarsSource = (*Repository)(nil)

func New(db *sql.DB) *Repository {
	if db == nil {
		panic("appvarsrepository: database is required")
	}
	return &Repository{db: db}
}

func (r *Repository) LoadAppvars(ctx context.Context) (appvars.SnapshotData, error) {
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return appvars.SnapshotData{}, err
	}
	defer func() { _ = tx.Rollback() }()

	data := appvars.SnapshotData{Entries: map[string]appvars.Entry{}}
	if err = loadEntries(ctx, tx, data.Entries); err != nil {
		return appvars.SnapshotData{}, err
	}
	if data.Models, err = loadModels(ctx, tx); err != nil {
		return appvars.SnapshotData{}, err
	}
	if data.Pricings, err = loadPricings(ctx, tx); err != nil {
		return appvars.SnapshotData{}, err
	}
	if data.Conversions, err = loadConversions(ctx, tx); err != nil {
		return appvars.SnapshotData{}, err
	}
	if data.Credits, err = loadCredits(ctx, tx); err != nil {
		return appvars.SnapshotData{}, err
	}
	if err := tx.Commit(); err != nil {
		return appvars.SnapshotData{}, err
	}
	return data, nil
}

func loadEntries(ctx context.Context, tx *sql.Tx, out map[string]appvars.Entry) error {
	rows, err := tx.QueryContext(ctx, `SELECT function_name FROM apv_loaders ORDER BY function_name`)
	if err != nil {
		return fmt.Errorf("list loaders: %w", err)
	}
	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			rows.Close()
			return err
		}
		names = append(names, name)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, name := range names {
		if !functionNameRE.MatchString(name) {
			return fmt.Errorf("refused loader name %q", name)
		}
		loaderRows, err := tx.QueryContext(ctx, fmt.Sprintf(`SELECT env_key, env_value, override FROM %s()`, name))
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		for loaderRows.Next() {
			var key string
			var value sql.NullString
			var override bool
			if err := loaderRows.Scan(&key, &value, &override); err != nil {
				loaderRows.Close()
				return fmt.Errorf("%s: %w", name, err)
			}
			// A SQL NULL has dotenv semantics: the key is intentionally absent.
			if value.Valid && strings.TrimSpace(key) != "" {
				if _, exists := out[key]; exists {
					loaderRows.Close()
					return fmt.Errorf("%s: duplicate env key %q", name, key)
				}
				out[key] = appvars.Entry{Value: value.String, Override: override}
			}
		}
		if err := loaderRows.Close(); err != nil {
			return err
		}
		if err := loaderRows.Err(); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}
	return nil
}

func loadModels(ctx context.Context, q queryer) ([]appvars.LLMModel, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT id, provider, key, model, release, max_token_capacity,
			soft_capacity_limit_percentage, supports_vision, capabilities,
			published_at, retired_at
		FROM apv_llm_models
		ORDER BY provider, key, published_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []appvars.LLMModel
	for rows.Next() {
		var row appvars.LLMModel
		var retiredAt sql.NullTime
		var capsRaw []byte
		if err := rows.Scan(&row.ID, &row.Provider, &row.Key, &row.Model, &row.Release,
			&row.MaxTokenCapacity, &row.SoftCapacityLimitPercentage, &row.SupportsVision,
			&capsRaw, &row.PublishedAt, &retiredAt); err != nil {
			return nil, err
		}
		row.Capabilities = appvars.ParseCapabilities(capsRaw)
		row.RetiredAt = nullTimePtr(retiredAt)
		out = append(out, row)
	}
	return out, rows.Err()
}

func loadPricings(ctx context.Context, q queryer) ([]appvars.LLMModelPricing, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT p.id, p.model_id, p.tier, p.currency,
			p.cpm_ich_scaled, p.cpm_icm_scaled, p.cpm_out_scaled, p.scale_factor,
			CASE WHEN p.utc_active_start IS NULL THEN NULL ELSE to_char(p.utc_active_start, 'HH24:MI:SS') END,
			CASE WHEN p.utc_active_end IS NULL THEN NULL ELSE to_char(p.utc_active_end, 'HH24:MI:SS') END,
			p.prompt_tokens_from, p.prompt_tokens_to,
			p.effective_from, p.effective_to
		FROM apv_llm_model_pricings p
		ORDER BY p.model_id, p.effective_from, p.tier`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []appvars.LLMModelPricing
	for rows.Next() {
		var row appvars.LLMModelPricing
		var start, end sql.NullString
		var promptTo sql.NullInt64
		var effectiveTo sql.NullTime
		if err := rows.Scan(&row.ID, &row.ModelID, &row.Tier, &row.Currency,
			&row.CPMICHScaled, &row.CPMICMScaled, &row.CPMOutScaled,
			&row.ScaleFactor, &start, &end, &row.PromptTokensFrom, &promptTo,
			&row.EffectiveFrom, &effectiveTo); err != nil {
			return nil, err
		}
		if row.UTCActiveStart, err = parseNullableClock(start); err != nil {
			return nil, err
		}
		if row.UTCActiveEnd, err = parseNullableClock(end); err != nil {
			return nil, err
		}
		if promptTo.Valid {
			to := int(promptTo.Int64)
			row.PromptTokensTo = &to
		}
		row.EffectiveTo = nullTimePtr(effectiveTo)
		out = append(out, row)
	}
	return out, rows.Err()
}

func loadConversions(ctx context.Context, q queryer) ([]appvars.USDConversion, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT c.id, c.currency, c.conversion_rate_scaled, c.scale_factor,
			c.effective_from, c.effective_to
		FROM apv_usd_conversions c
		ORDER BY c.currency, c.effective_from`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []appvars.USDConversion
	for rows.Next() {
		var row appvars.USDConversion
		var effectiveTo sql.NullTime
		if err := rows.Scan(&row.ID, &row.Currency, &row.ConversionRateScaled, &row.ScaleFactor,
			&row.EffectiveFrom, &effectiveTo); err != nil {
			return nil, err
		}
		row.EffectiveTo = nullTimePtr(effectiveTo)
		out = append(out, row)
	}
	return out, rows.Err()
}

func loadCredits(ctx context.Context, q queryer) ([]appvars.USDCredit, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT c.id, c.exclusive_to_model_id, c.usd_per_credit_scaled,
			c.scale_factor, c.effective_from, c.effective_to
		FROM apv_usd_credits c
		ORDER BY c.exclusive_to_model_id, c.effective_from`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []appvars.USDCredit
	for rows.Next() {
		var row appvars.USDCredit
		var modelID sql.NullString
		var effectiveTo sql.NullTime
		if err := rows.Scan(&row.ID, &modelID, &row.USDPerCreditScaled,
			&row.ScaleFactor, &row.EffectiveFrom, &effectiveTo); err != nil {
			return nil, err
		}
		row.ExclusiveToModelID = modelID.String
		row.EffectiveTo = nullTimePtr(effectiveTo)
		out = append(out, row)
	}
	return out, rows.Err()
}

type queryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func nullTimePtr(t sql.NullTime) *time.Time {
	if !t.Valid {
		return nil
	}
	v := t.Time.UTC()
	return &v
}

func parseNullableClock(raw sql.NullString) (*time.Time, error) {
	if !raw.Valid {
		return nil, nil
	}
	v, err := time.Parse("15:04:05", raw.String)
	if err != nil {
		return nil, fmt.Errorf("parse UTC window %q: %w", raw.String, err)
	}
	return &v, nil
}
