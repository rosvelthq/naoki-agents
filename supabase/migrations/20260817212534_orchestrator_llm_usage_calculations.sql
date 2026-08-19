/**
 * orc_llm_usage_messages pricing state
 *
 * Raw provider usage remains immutable. These fields describe whether a
 * matching catalog revision has produced a financial calculation.
 */
ALTER TABLE orc_llm_usage_messages
    ADD COLUMN IF NOT EXISTS pricing_status TEXT NOT NULL DEFAULT 'unpriced',
    ADD COLUMN IF NOT EXISTS pricing_error TEXT;

/**
 * Existing message pricing state
 *
 * Rows captured before the catalog existed require reconciliation and must not
 * look like unexplained unpriced usage.
 */
UPDATE orc_llm_usage_messages
SET pricing_error = 'catalog_miss'
WHERE pricing_status = 'unpriced'
    AND pricing_error IS NULL;

/**
 * orc_llm_usage_plates unpriced projection
 */
ALTER TABLE orc_llm_usage_plates
    ADD COLUMN IF NOT EXISTS unpriced_messages BIGINT NOT NULL DEFAULT 0;

/**
 * orc_llm_usage_message_calculations
 *
 * Append-only financial calculations for immutable raw usage messages.
 * priced_at is the business instant; created_at orders appended corrections.
 */
CREATE TABLE orc_llm_usage_message_calculations (
    id UUID PRIMARY KEY DEFAULT uuidv7(),
    message_id UUID NOT NULL REFERENCES orc_llm_usage_messages (id) ON DELETE RESTRICT,
    ich_tokens INTEGER NOT NULL,
    icm_tokens INTEGER NOT NULL,
    out_tokens INTEGER NOT NULL,
    currency TEXT NOT NULL,
    model_slug TEXT NOT NULL,
    computed_usd_cost_scaled BIGINT NOT NULL,
    computed_cost_scale_factor BIGINT NOT NULL,
    computed_credits_scaled BIGINT NOT NULL,
    computed_credits_scale_factor BIGINT NOT NULL,
    computed_model_pricing_id UUID NOT NULL,
    computed_conversion_id UUID NOT NULL,
    computed_usd_credit_id UUID NOT NULL,
    priced_at TIMESTAMPTZ NOT NULL,
    reason TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX orc_llm_usage_message_calculations_current_idx
    ON orc_llm_usage_message_calculations
    (message_id, created_at DESC, id DESC);
ALTER TABLE orc_llm_usage_message_calculations ENABLE ROW LEVEL SECURITY;

/**
 * orc_llm_usage_message_effective
 *
 * Reporting view that joins immutable usage with its latest appended
 * calculation. The lateral lookup uses the current-calculation index directly
 * and avoids a second database view.
 */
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

/**
 * orc_llm_usage_plates backfill
 *
 * Rebuild lifetime plate projections from completed turns and effective usage.
 */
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
    COALESCE(SUM(message.cost_scaled), 0),
    COALESCE(MAX(message.cost_scale_factor), 1000000),
    COALESCE(SUM(message.credits_scaled), 0),
    COALESCE(MAX(message.credits_scale_factor), 1000000),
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
