/**
 * LLM usage schema compat
 *
 * 20260814185240 and 20260817212534 were rewritten in-place after some
 * databases already applied the first versions (cost_usd / cost_micros /
 * computed_scale_factor, no credits columns). Fresh resets already have the
 * current CREATE. This migration is a no-op there and upgrades leftover
 * columns where they still exist.
 */

DROP VIEW IF EXISTS orc_llm_usage_message_effective;

-- Mirrors llmusage.MulDivRound / Rescale: round(scaled * to_factor / from_factor).
CREATE OR REPLACE FUNCTION orc_llm_rescale_scaled(
    scaled BIGINT,
    from_factor BIGINT,
    to_factor BIGINT
) RETURNS BIGINT
LANGUAGE sql
IMMUTABLE
AS $$
    SELECT CASE
        WHEN scaled IS NULL OR scaled <= 0 OR to_factor IS NULL OR to_factor <= 0 THEN 0::bigint
        WHEN COALESCE(NULLIF(from_factor, 0), 1000000) = to_factor THEN scaled
        ELSE (
            (scaled / COALESCE(NULLIF(from_factor, 0), 1000000)) * to_factor
            + (
                (scaled % COALESCE(NULLIF(from_factor, 0), 1000000)) * to_factor
                + COALESCE(NULLIF(from_factor, 0), 1000000) / 2
            ) / COALESCE(NULLIF(from_factor, 0), 1000000)
        )
    END;
$$;

CREATE OR REPLACE FUNCTION _naoki_rename_column_if_exists(
    p_table TEXT,
    p_from TEXT,
    p_to TEXT
) RETURNS VOID
LANGUAGE plpgsql
AS $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM information_schema.columns
        WHERE table_schema = 'public'
            AND table_name = p_table
            AND column_name = p_from
    ) AND NOT EXISTS (
        SELECT 1
        FROM information_schema.columns
        WHERE table_schema = 'public'
            AND table_name = p_table
            AND column_name = p_to
    ) THEN
        EXECUTE format('ALTER TABLE %I RENAME COLUMN %I TO %I', p_table, p_from, p_to);
    END IF;
END;
$$;

CREATE OR REPLACE FUNCTION _naoki_add_scaled_money_columns(p_table TEXT) RETURNS VOID
LANGUAGE plpgsql
AS $$
BEGIN
    EXECUTE format(
        'ALTER TABLE %I ADD COLUMN IF NOT EXISTS cost_scaled BIGINT NOT NULL DEFAULT 0',
        p_table
    );
    EXECUTE format(
        'ALTER TABLE %I ADD COLUMN IF NOT EXISTS cost_scale_factor BIGINT NOT NULL DEFAULT 1000000',
        p_table
    );
    EXECUTE format(
        'ALTER TABLE %I ADD COLUMN IF NOT EXISTS credits_scaled BIGINT NOT NULL DEFAULT 0',
        p_table
    );
    EXECUTE format(
        'ALTER TABLE %I ADD COLUMN IF NOT EXISTS credits_scale_factor BIGINT NOT NULL DEFAULT 1000000',
        p_table
    );
END;
$$;

-- Plates / turns / messages: numeric USD → scaled bigint, then drop the leftover.
DO $$
DECLARE
    t TEXT;
BEGIN
    FOREACH t IN ARRAY ARRAY[
        'orc_llm_usage_plates',
        'orc_llm_usage_turns',
        'orc_llm_usage_messages'
    ]
    LOOP
        PERFORM _naoki_rename_column_if_exists(t, 'cost_micros', 'cost_scaled');
        PERFORM _naoki_rename_column_if_exists(t, 'scale_factor', 'cost_scale_factor');
        PERFORM _naoki_add_scaled_money_columns(t);

        IF EXISTS (
            SELECT 1 FROM information_schema.columns
            WHERE table_schema = 'public' AND table_name = t AND column_name = 'cost_usd'
        ) THEN
            EXECUTE format(
                'UPDATE %I SET cost_scaled = ROUND(cost_usd * 1000000)::bigint WHERE cost_scaled = 0',
                t
            );
            EXECUTE format('ALTER TABLE %I DROP COLUMN cost_usd', t);
        END IF;

        IF EXISTS (
            SELECT 1 FROM information_schema.columns
            WHERE table_schema = 'public' AND table_name = t AND column_name = 'cost_micros'
        ) THEN
            EXECUTE format(
                'UPDATE %I SET cost_scaled = cost_micros WHERE cost_scaled = 0',
                t
            );
            EXECUTE format('ALTER TABLE %I DROP COLUMN cost_micros', t);
        END IF;
    END LOOP;
END
$$;

-- Calculations table from the first 20260817 shape.
DO $$
BEGIN
    IF to_regclass('public.orc_llm_usage_message_calculations') IS NOT NULL THEN
        PERFORM _naoki_rename_column_if_exists(
            'orc_llm_usage_message_calculations',
            'computed_scale_factor',
            'computed_cost_scale_factor'
        );
        ALTER TABLE orc_llm_usage_message_calculations
            ADD COLUMN IF NOT EXISTS computed_cost_scale_factor BIGINT NOT NULL DEFAULT 1000000,
            ADD COLUMN IF NOT EXISTS computed_credits_scaled BIGINT NOT NULL DEFAULT 0,
            ADD COLUMN IF NOT EXISTS computed_credits_scale_factor BIGINT NOT NULL DEFAULT 1000000;
    END IF;
END
$$;

DROP FUNCTION _naoki_rename_column_if_exists(TEXT, TEXT, TEXT);
DROP FUNCTION _naoki_add_scaled_money_columns(TEXT);

CREATE VIEW orc_llm_usage_message_effective
WITH (security_invoker = true)
AS
SELECT
    message.id,
    message.turn_id,
    message.organization_id,
    message.iteration,
    message.model,
    message.prompt_tokens,
    message.completion_tokens,
    message.total_tokens,
    message.cache_read_tokens,
    message.cache_creation_tokens,
    message.finish_reason,
    message.error,
    message.pricing_status,
    message.pricing_error,
    calculation.id AS calculation_id,
    calculation.computed_model_pricing_id,
    calculation.computed_conversion_id,
    calculation.computed_usd_credit_id,
    calculation.reason,
    COALESCE(calculation.computed_usd_cost_scaled, message.cost_scaled, 0) AS cost_scaled,
    COALESCE(calculation.computed_cost_scale_factor, message.cost_scale_factor, 1000000) AS cost_scale_factor,
    COALESCE(calculation.computed_credits_scaled, message.credits_scaled, 0) AS credits_scaled,
    COALESCE(calculation.computed_credits_scale_factor, message.credits_scale_factor, 1000000) AS credits_scale_factor,
    COALESCE(calculation.currency, message.currency_code, 'USD') AS currency_code,
    calculation.priced_at,
    message.created_at
FROM orc_llm_usage_messages message
LEFT JOIN LATERAL (
    SELECT current_calculation.*
    FROM orc_llm_usage_message_calculations current_calculation
    WHERE current_calculation.message_id = message.id
    ORDER BY current_calculation.created_at DESC, current_calculation.id DESC
    LIMIT 1
) calculation ON true;

-- Rebuild completed-turn and plate money in canonical units so mixed historical
-- scale factors cannot poison SUM(cost_scaled) + MAX(factor) aggregates.
UPDATE orc_llm_usage_turns turn_row
SET
    cost_scaled = agg.cost_scaled,
    cost_scale_factor = 1000000,
    credits_scaled = agg.credits_scaled,
    credits_scale_factor = 1000000,
    updated_at = now()
FROM (
    SELECT
        message.turn_id,
        COALESCE(SUM(orc_llm_rescale_scaled(message.cost_scaled, message.cost_scale_factor, 1000000::bigint)), 0) AS cost_scaled,
        COALESCE(SUM(orc_llm_rescale_scaled(message.credits_scaled, message.credits_scale_factor, 1000000::bigint)), 0) AS credits_scaled
    FROM orc_llm_usage_message_effective message
    GROUP BY message.turn_id
) agg
WHERE turn_row.id = agg.turn_id
    AND turn_row.completed_at IS NOT NULL;

INSERT INTO orc_llm_usage_plates (
    organization_id, plate_kind, plate_id, currency_code, turn_count,
    prompt_tokens, completion_tokens, total_tokens,
    cache_read_tokens, cache_creation_tokens, cost_scaled, cost_scale_factor,
    credits_scaled, credits_scale_factor,
    unpriced_messages, updated_at
)
SELECT turn_row.organization_id, turn_row.plate_kind, turn_row.plate_id,
    turn_row.currency_code, COUNT(DISTINCT turn_row.id),
    COALESCE(SUM(message.prompt_tokens), 0),
    COALESCE(SUM(message.completion_tokens), 0),
    COALESCE(SUM(message.total_tokens), 0),
    COALESCE(SUM(message.cache_read_tokens), 0),
    COALESCE(SUM(message.cache_creation_tokens), 0),
    COALESCE(SUM(orc_llm_rescale_scaled(message.cost_scaled, message.cost_scale_factor, 1000000::bigint)), 0),
    1000000,
    COALESCE(SUM(orc_llm_rescale_scaled(message.credits_scaled, message.credits_scale_factor, 1000000::bigint)), 0),
    1000000,
    COUNT(*) FILTER (WHERE message.pricing_status = 'unpriced'), now()
FROM orc_llm_usage_turns turn_row
LEFT JOIN orc_llm_usage_message_effective message
    ON message.turn_id = turn_row.id
    AND message.currency_code = turn_row.currency_code
WHERE turn_row.completed_at IS NOT NULL
    AND turn_row.organization_id IS NOT NULL
    AND turn_row.plate_kind <> 'unknown'
    AND turn_row.plate_id IS NOT NULL
GROUP BY turn_row.organization_id, turn_row.plate_kind,
    turn_row.plate_id, turn_row.currency_code
ON CONFLICT (organization_id, plate_kind, plate_id, currency_code) DO UPDATE SET
    turn_count = EXCLUDED.turn_count,
    prompt_tokens = EXCLUDED.prompt_tokens,
    completion_tokens = EXCLUDED.completion_tokens,
    total_tokens = EXCLUDED.total_tokens,
    cache_read_tokens = EXCLUDED.cache_read_tokens,
    cache_creation_tokens = EXCLUDED.cache_creation_tokens,
    cost_scaled = EXCLUDED.cost_scaled,
    cost_scale_factor = EXCLUDED.cost_scale_factor,
    credits_scaled = EXCLUDED.credits_scaled,
    credits_scale_factor = EXCLUDED.credits_scale_factor,
    unpriced_messages = EXCLUDED.unpriced_messages,
    updated_at = now();
