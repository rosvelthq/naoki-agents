-- Vertex MaaS and the missing production Gemini default. Safe to reapply.
-- Prices are USD per 1M tokens at scale 1_000_000; no UTC time windows.
INSERT INTO apv_llm_models (
    provider, key, model, release, max_token_capacity,
    soft_capacity_limit_percentage, supports_vision, capabilities,
    published_at, retired_at
) VALUES
    ('deepseek', 'V4_1_FLASH_MAAS', 'deepseek-v4.1-flash-maas', '4.1',
        1000000, 75, true,
        '{"reasoning":{"levels":["LOW","MEDIUM","HIGH"],"default":"MEDIUM"}}'::jsonb,
        TIMESTAMPTZ '2026-10-23 00:00:00+00', NULL),
    ('gemini', '3_8_FLASH', 'gemini-3.8-flash', '3.8',
        1048576, 85, true,
        '{"reasoning":{"levels":["LOW","MEDIUM","HIGH"],"default":"MEDIUM"}}'::jsonb,
        TIMESTAMPTZ '2026-09-02 00:00:00+00', NULL)
ON CONFLICT DO NOTHING;

-- A local database may already have the intro seed with no end date.
-- Close that interval without changing its identity or historical price.
UPDATE apv_llm_model_pricings pricing
SET effective_to = TIMESTAMPTZ '2027-01-01 00:00:00+00'
FROM apv_llm_models model
WHERE pricing.model_id = model.id AND model.provider = 'gemini'
    AND model.model = 'gemini-3.8-flash' AND model.release = '3.8'
    AND pricing.effective_from = TIMESTAMPTZ '2026-09-02 00:00:00+00'
    AND pricing.effective_to IS NULL;

-- DeepSeek has an on/off switch: every reasoning level enables it by omitting
-- thinking:disabled. Gemini retains its native LOW / MEDIUM / HIGH dial.
INSERT INTO apv_llm_model_pricings (
    model_id, tier, cpm_ich_scaled, cpm_icm_scaled, cpm_out_scaled,
    currency, scale_factor, utc_active_start, utc_active_end,
    prompt_tokens_from, prompt_tokens_to, effective_from, effective_to
)
SELECT model.id, 'OFF_PEAK', pricing.cache_hit, pricing.input, pricing.output,
    'USD', 1000000, NULL, NULL, 0, NULL, pricing.effective_from, pricing.effective_to
FROM (VALUES
    ('deepseek', 'deepseek-v4.1-flash-maas', '4.1',
        30000::BIGINT, 300000::BIGINT, 1200000::BIGINT,
        TIMESTAMPTZ '2026-10-23 00:00:00+00', NULL::TIMESTAMPTZ),
    -- Intro is active through all of 2026-12-31 UTC; effective_to is exclusive.
    ('gemini', 'gemini-3.8-flash', '3.8',
        75000::BIGINT, 750000::BIGINT, 3750000::BIGINT,
        TIMESTAMPTZ '2026-09-02 00:00:00+00', TIMESTAMPTZ '2027-01-01 00:00:00+00'),
    ('gemini', 'gemini-3.8-flash', '3.8',
        150000::BIGINT, 1500000::BIGINT, 7500000::BIGINT,
        TIMESTAMPTZ '2027-01-01 00:00:00+00', NULL::TIMESTAMPTZ)
) AS pricing(provider, model, release, cache_hit, input, output, effective_from, effective_to)
JOIN apv_llm_models model ON model.provider = pricing.provider
    AND model.model = pricing.model AND model.release = pricing.release
WHERE NOT EXISTS (
    SELECT 1 FROM apv_llm_model_pricings existing
    WHERE existing.model_id = model.id AND existing.tier = 'OFF_PEAK'
        AND existing.effective_from = pricing.effective_from
        AND existing.utc_active_start IS NULL AND existing.utc_active_end IS NULL
        AND existing.prompt_tokens_from = 0 AND existing.prompt_tokens_to IS NULL
);

-- Reuse the existing global apv_usd_credits row (exclusive_to_model_id IS NULL).
