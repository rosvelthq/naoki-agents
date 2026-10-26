-- DeepSeek Flash on the native DeepSeek API. `deepseek-flash` is the current
-- model name, served by DeepSeek-V4.1-Flash-1017: 1M context, vision, tools.
-- The legacy deepseek-v4-flash is retired in the next migration, once prod
-- routes to deepseek-flash. Safe to reapply.
-- Prices are USD per 1M tokens at scale 1_000_000 (api-docs.deepseek.com,
-- 2026-10-27). Peak is 01:00-04:00 and 06:00-10:00 UTC; off-peak is half.
-- The catalog has no weekday or holiday window, so weekends in those hours
-- bill at peak, the same as the deepseek-v4-flash rows.
INSERT INTO apv_llm_models (
    provider, key, model, release, max_token_capacity,
    soft_capacity_limit_percentage, supports_vision, capabilities,
    published_at, retired_at
) VALUES
    ('deepseek', 'FLASH', 'deepseek-flash', '1017',
        1000000, 85, true,
        '{"sampling":{"temperature":{"min":0,"max":2,"default":1,"decimals":1}}}'::jsonb,
        TIMESTAMPTZ '2026-10-17 00:00:00+00', NULL)
ON CONFLICT DO NOTHING;

INSERT INTO apv_llm_model_pricings (
    model_id, tier, cpm_ich_scaled, cpm_icm_scaled, cpm_out_scaled,
    currency, scale_factor, utc_active_start, utc_active_end,
    prompt_tokens_from, prompt_tokens_to, effective_from, effective_to
)
SELECT model.id, pricing.tier, pricing.cache_hit, pricing.input, pricing.output,
    'USD', 1000000, pricing.utc_start, pricing.utc_end, 0, NULL,
    TIMESTAMPTZ '2026-10-17 00:00:00+00', NULL
FROM (VALUES
    ('OFF_PEAK', 3000::BIGINT, 150000::BIGINT, 600000::BIGINT, NULL::TIME, NULL::TIME),
    ('PEAK', 6000::BIGINT, 300000::BIGINT, 1200000::BIGINT, TIME '01:00', TIME '04:00'),
    ('PEAK', 6000::BIGINT, 300000::BIGINT, 1200000::BIGINT, TIME '06:00', TIME '10:00')
) AS pricing(tier, cache_hit, input, output, utc_start, utc_end)
JOIN apv_llm_models model ON model.provider = 'deepseek'
    AND model.model = 'deepseek-flash' AND model.release = '1017'
WHERE NOT EXISTS (
    SELECT 1 FROM apv_llm_model_pricings existing
    WHERE existing.model_id = model.id AND existing.tier = pricing.tier
        AND existing.effective_from = TIMESTAMPTZ '2026-10-17 00:00:00+00'
        AND existing.utc_active_start IS NOT DISTINCT FROM pricing.utc_start
        AND existing.utc_active_end IS NOT DISTINCT FROM pricing.utc_end
        AND existing.prompt_tokens_from = 0 AND existing.prompt_tokens_to IS NULL
);
