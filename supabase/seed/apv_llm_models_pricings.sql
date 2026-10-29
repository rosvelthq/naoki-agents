/**
 * Standard paid CPM in USD (scale_factor 1_000_000).
 *
 * cpm_ich = cache-hit / cached-input
 * cpm_icm = cache-miss / uncached input
 * cpm_out = output
 *
 * Join key is (provider, model, release) — the unique catalog identity.
 * Two providers may share a model string; one provider may ship the same
 * model under more than one release.
 *
 * prompt_tokens_to is exclusive. Crossing the vendor threshold selects one
 * row for the whole request (cliff): Gemini <=200k vs >200k, OpenAI 5.6
 * <=272k vs >272k.
 */
INSERT INTO apv_llm_model_pricings (
    model_id, tier, cpm_ich_scaled, cpm_icm_scaled, cpm_out_scaled,
    currency, scale_factor, utc_active_start, utc_active_end,
    prompt_tokens_from, prompt_tokens_to, effective_from, effective_to
)
SELECT model.id, pricing.tier, pricing.cpm_ich_scaled,
    pricing.cpm_icm_scaled, pricing.cpm_out_scaled, 'USD', 1000000,
    pricing.utc_active_start, pricing.utc_active_end,
    pricing.prompt_tokens_from, pricing.prompt_tokens_to,
    pricing.effective_from,
    CASE WHEN pricing.model = 'gemini-3.8-flash'
        AND pricing.effective_from < TIMESTAMPTZ '2027-01-01 00:00:00+00'
        THEN TIMESTAMPTZ '2027-01-01 00:00:00+00' END
FROM (VALUES
    -- anthropic
    ('anthropic', 'claude-fable-5', '20260609', 'OFF_PEAK',
        1000000::BIGINT, 10000000::BIGINT, 50000000::BIGINT,
        /* utc_active */ NULL::TIME, NULL::TIME,
        /* prompt_tokens */ 0, NULL::INTEGER,
        to_timestamp('202606090000', 'YYYYMMDDHH24MI')),
    ('anthropic', 'claude-opus-5', '20260609', 'OFF_PEAK',
        500000::BIGINT, 5000000::BIGINT, 25000000::BIGINT,
        /* utc_active */ NULL::TIME, NULL::TIME,
        /* prompt_tokens */ 0, NULL::INTEGER,
        to_timestamp('202606090000', 'YYYYMMDDHH24MI')),
    ('anthropic', 'claude-sonnet-5', '20260609', 'OFF_PEAK',
        200000::BIGINT, 2000000::BIGINT, 10000000::BIGINT,
        /* utc_active */ NULL::TIME, NULL::TIME,
        /* prompt_tokens */ 0, NULL::INTEGER,
        to_timestamp('202606090000', 'YYYYMMDDHH24MI')),
    ('anthropic', 'claude-haiku-4-5', '20251001', 'OFF_PEAK',
        100000::BIGINT, 1000000::BIGINT, 5000000::BIGINT,
        /* utc_active */ NULL::TIME, NULL::TIME,
        /* prompt_tokens */ 0, NULL::INTEGER,
        to_timestamp('202510010000', 'YYYYMMDDHH24MI')),
    ('anthropic', 'claude-sonnet-4-6', '20260101', 'OFF_PEAK',
        300000::BIGINT, 3000000::BIGINT, 15000000::BIGINT,
        /* utc_active */ NULL::TIME, NULL::TIME,
        /* prompt_tokens */ 0, NULL::INTEGER,
        to_timestamp('202601010000', 'YYYYMMDDHH24MI')),

    -- Vertex MaaS global: no recurring peak/off-peak windows.
    ('deepseek', 'deepseek-v4.1-flash-maas', '4.1', 'OFF_PEAK',
        30000::BIGINT, 300000::BIGINT, 1200000::BIGINT,
        NULL::TIME, NULL::TIME, 0, NULL::INTEGER,
        TIMESTAMPTZ '2026-10-23 00:00:00+00'),

    -- deepseek native
    -- Official 2026-10-27: https://api-docs.deepseek.com/quick_start/pricing
    ('deepseek', 'deepseek-flash', '1017', 'OFF_PEAK',
        3000::BIGINT, 150000::BIGINT, 600000::BIGINT,
        /* utc_active */ NULL::TIME, NULL::TIME,
        /* prompt_tokens */ 0, NULL::INTEGER,
        TIMESTAMPTZ '2026-10-17 00:00:00+00'),
    ('deepseek', 'deepseek-flash', '1017', 'PEAK',
        6000::BIGINT, 300000::BIGINT, 1200000::BIGINT,
        /* utc_active */ '01:00:00'::TIME, '04:00:00'::TIME,
        /* prompt_tokens */ 0, NULL::INTEGER,
        TIMESTAMPTZ '2026-10-17 00:00:00+00'),
    ('deepseek', 'deepseek-flash', '1017', 'PEAK',
        6000::BIGINT, 300000::BIGINT, 1200000::BIGINT,
        /* utc_active */ '06:00:00'::TIME, '10:00:00'::TIME,
        /* prompt_tokens */ 0, NULL::INTEGER,
        TIMESTAMPTZ '2026-10-17 00:00:00+00'),
    -- deepseek-v4-flash (retired): pricing kept for usage billed against it.
    -- Official 2026-09-15 (same source).
    ('deepseek', 'deepseek-v4-flash', '0731', 'OFF_PEAK',
        3000::BIGINT, 150000::BIGINT, 600000::BIGINT,
        /* utc_active */ NULL::TIME, NULL::TIME,
        /* prompt_tokens */ 0, NULL::INTEGER,
        to_timestamp('202609100400', 'YYYYMMDDHH24MI')),
    ('deepseek', 'deepseek-v4-flash', '0731', 'PEAK',
        6000::BIGINT, 300000::BIGINT, 1200000::BIGINT,
        /* utc_active */ '01:00:00'::TIME, '04:00:00'::TIME,
        /* prompt_tokens */ 0, NULL::INTEGER,
        to_timestamp('202609100400', 'YYYYMMDDHH24MI')),
    ('deepseek', 'deepseek-v4-flash', '0731', 'PEAK',
        6000::BIGINT, 300000::BIGINT, 1200000::BIGINT,
        /* utc_active */ '06:00:00'::TIME, '10:00:00'::TIME,
        /* prompt_tokens */ 0, NULL::INTEGER,
        to_timestamp('202609100400', 'YYYYMMDDHH24MI')),
    -- deepseek-v4-pro: peak $0.044/$1.32/$3.96 · off-peak half (same source)
    ('deepseek', 'deepseek-v4-pro', '0813', 'OFF_PEAK',
        22000::BIGINT, 660000::BIGINT, 1980000::BIGINT,
        /* utc_active */ NULL::TIME, NULL::TIME,
        /* prompt_tokens */ 0, NULL::INTEGER,
        to_timestamp('202608161600', 'YYYYMMDDHH24MI')),
    ('deepseek', 'deepseek-v4-pro', '0813', 'PEAK',
        44000::BIGINT, 1320000::BIGINT, 3960000::BIGINT,
        /* utc_active */ '01:00:00'::TIME, '04:00:00'::TIME,
        /* prompt_tokens */ 0, NULL::INTEGER,
        to_timestamp('202608161600', 'YYYYMMDDHH24MI')),
    ('deepseek', 'deepseek-v4-pro', '0813', 'PEAK',
        44000::BIGINT, 1320000::BIGINT, 3960000::BIGINT,
        /* utc_active */ '06:00:00'::TIME, '10:00:00'::TIME,
        /* prompt_tokens */ 0, NULL::INTEGER,
        to_timestamp('202608161600', 'YYYYMMDDHH24MI')),

    -- gemini (flat except Pro >200k)
    -- Official 2026-09-15: https://cloud.google.com/gemini-enterprise-agent-platform/generative-ai/pricing
    -- 3.8 Flash = Global intro ≤2026-12-31 ($0.75/$3.75); non-global is +10% (not seeded).
    ('gemini', 'gemini-3.8-flash', '3.8', 'OFF_PEAK',
        75000::BIGINT, 750000::BIGINT, 3750000::BIGINT,
        /* utc_active */ NULL::TIME, NULL::TIME,
        /* prompt_tokens */ 0, NULL::INTEGER,
        to_timestamp('202609020000', 'YYYYMMDDHH24MI')),
    -- Global standard pricing starts at the exclusive end of the intro period.
    ('gemini', 'gemini-3.8-flash', '3.8', 'OFF_PEAK',
        150000::BIGINT, 1500000::BIGINT, 7500000::BIGINT,
        NULL::TIME, NULL::TIME, 0, NULL::INTEGER,
        TIMESTAMPTZ '2027-01-01 00:00:00+00'),
    ('gemini', 'gemini-3.6-flash', '3.6', 'OFF_PEAK',
        150000::BIGINT, 1500000::BIGINT, 7500000::BIGINT,
        /* utc_active */ NULL::TIME, NULL::TIME,
        /* prompt_tokens */ 0, NULL::INTEGER,
        to_timestamp('202608010000', 'YYYYMMDDHH24MI')),
    ('gemini', 'gemini-3.5-flash', '3.5', 'OFF_PEAK',
        150000::BIGINT, 1500000::BIGINT, 9000000::BIGINT,
        /* utc_active */ NULL::TIME, NULL::TIME,
        /* prompt_tokens */ 0, NULL::INTEGER,
        to_timestamp('202607010000', 'YYYYMMDDHH24MI')),
    ('gemini', 'gemini-3.5-flash-lite', '3.5', 'OFF_PEAK',
        30000::BIGINT, 300000::BIGINT, 2500000::BIGINT,
        /* utc_active */ NULL::TIME, NULL::TIME,
        /* prompt_tokens */ 0, NULL::INTEGER,
        to_timestamp('202607010000', 'YYYYMMDDHH24MI')),
    ('gemini', 'gemini-3.1-pro-preview', '3.1', 'OFF_PEAK',
        200000::BIGINT, 2000000::BIGINT, 12000000::BIGINT,
        /* utc_active */ NULL::TIME, NULL::TIME,
        /* prompt_tokens */ 0, 200001,
        to_timestamp('202606010000', 'YYYYMMDDHH24MI')),
    ('gemini', 'gemini-3.1-pro-preview', '3.1', 'OFF_PEAK',
        400000::BIGINT, 4000000::BIGINT, 18000000::BIGINT,
        /* utc_active */ NULL::TIME, NULL::TIME,
        /* prompt_tokens */ 200001, NULL::INTEGER,
        to_timestamp('202606010000', 'YYYYMMDDHH24MI')),
    ('gemini', 'gemini-2.5-pro', '2.5', 'OFF_PEAK',
        125000::BIGINT, 1250000::BIGINT, 10000000::BIGINT,
        /* utc_active */ NULL::TIME, NULL::TIME,
        /* prompt_tokens */ 0, 200001,
        to_timestamp('202505010000', 'YYYYMMDDHH24MI')),
    ('gemini', 'gemini-2.5-pro', '2.5', 'OFF_PEAK',
        250000::BIGINT, 2500000::BIGINT, 15000000::BIGINT,
        /* utc_active */ NULL::TIME, NULL::TIME,
        /* prompt_tokens */ 200001, NULL::INTEGER,
        to_timestamp('202505010000', 'YYYYMMDDHH24MI')),
    -- 2.5 Flash: $0.30 / $2.50 / cache $0.03 (same GCP pricing page)
    ('gemini', 'gemini-2.5-flash', '2.5', 'OFF_PEAK',
        30000::BIGINT, 300000::BIGINT, 2500000::BIGINT,
        /* utc_active */ NULL::TIME, NULL::TIME,
        /* prompt_tokens */ 0, NULL::INTEGER,
        to_timestamp('202505010000', 'YYYYMMDDHH24MI')),
    ('gemini', 'gemini-2.5-flash-lite', '2.5', 'OFF_PEAK',
        10000::BIGINT, 100000::BIGINT, 400000::BIGINT,
        /* utc_active */ NULL::TIME, NULL::TIME,
        /* prompt_tokens */ 0, NULL::INTEGER,
        to_timestamp('202505010000', 'YYYYMMDDHH24MI')),

    -- openai (GPT-5.6 long-context cliff at >272k)
    ('openai', 'gpt-5.6-sol', '5.6', 'OFF_PEAK',
        500000::BIGINT, 5000000::BIGINT, 30000000::BIGINT,
        /* utc_active */ NULL::TIME, NULL::TIME,
        /* prompt_tokens */ 0, 272001,
        to_timestamp('202607010000', 'YYYYMMDDHH24MI')),
    ('openai', 'gpt-5.6-sol', '5.6', 'OFF_PEAK',
        1000000::BIGINT, 10000000::BIGINT, 45000000::BIGINT,
        /* utc_active */ NULL::TIME, NULL::TIME,
        /* prompt_tokens */ 272001, NULL::INTEGER,
        to_timestamp('202607010000', 'YYYYMMDDHH24MI')),
    ('openai', 'gpt-5.6-terra', '5.6', 'OFF_PEAK',
        200000::BIGINT, 2000000::BIGINT, 12000000::BIGINT,
        /* utc_active */ NULL::TIME, NULL::TIME,
        /* prompt_tokens */ 0, 272001,
        to_timestamp('202607010000', 'YYYYMMDDHH24MI')),
    ('openai', 'gpt-5.6-terra', '5.6', 'OFF_PEAK',
        400000::BIGINT, 4000000::BIGINT, 18000000::BIGINT,
        /* utc_active */ NULL::TIME, NULL::TIME,
        /* prompt_tokens */ 272001, NULL::INTEGER,
        to_timestamp('202607010000', 'YYYYMMDDHH24MI')),
    ('openai', 'gpt-5.6-luna', '5.6', 'OFF_PEAK',
        20000::BIGINT, 200000::BIGINT, 1200000::BIGINT,
        /* utc_active */ NULL::TIME, NULL::TIME,
        /* prompt_tokens */ 0, 272001,
        to_timestamp('202607010000', 'YYYYMMDDHH24MI')),
    ('openai', 'gpt-5.6-luna', '5.6', 'OFF_PEAK',
        40000::BIGINT, 400000::BIGINT, 1800000::BIGINT,
        /* utc_active */ NULL::TIME, NULL::TIME,
        /* prompt_tokens */ 272001, NULL::INTEGER,
        to_timestamp('202607010000', 'YYYYMMDDHH24MI')),
    ('openai', 'gpt-4o', '4o', 'OFF_PEAK',
        1250000::BIGINT, 2500000::BIGINT, 10000000::BIGINT,
        /* utc_active */ NULL::TIME, NULL::TIME,
        /* prompt_tokens */ 0, NULL::INTEGER,
        to_timestamp('202408060000', 'YYYYMMDDHH24MI'))
) AS pricing(
    provider, model, release, tier, cpm_ich_scaled, cpm_icm_scaled,
    cpm_out_scaled, utc_active_start, utc_active_end, prompt_tokens_from,
    prompt_tokens_to, effective_from
)
JOIN apv_llm_models model
    ON model.provider = pricing.provider
    AND model.model = pricing.model
    AND model.release = pricing.release
WHERE NOT EXISTS (
    SELECT 1 FROM apv_llm_model_pricings existing
    WHERE existing.model_id = model.id
        AND existing.tier = pricing.tier
        AND existing.effective_from = pricing.effective_from
        AND existing.utc_active_start IS NOT DISTINCT FROM pricing.utc_active_start
        AND existing.utc_active_end IS NOT DISTINCT FROM pricing.utc_active_end
        AND existing.prompt_tokens_from = pricing.prompt_tokens_from
        AND existing.prompt_tokens_to IS NOT DISTINCT FROM pricing.prompt_tokens_to
);
