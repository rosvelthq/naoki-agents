/**
 * Published chat models grouped by provider.
 *
 * Sources (2026-08-19):
 *   anthropic  https://platform.claude.com/docs/en/about-claude/models
 *   deepseek   https://api-docs.deepseek.com/quick_start/pricing
 *   gemini     https://ai.google.dev/gemini-api/docs/pricing
 *   openai     https://developers.openai.com/api/docs/pricing
 *
 * max_token_capacity is the vendor context window.
 * soft_capacity_limit_percentage is Naoki policy (usually 85%), not a vendor field.
 * supports_vision is per-row (authoritative); hosted deepseek-v4-* is text-only.
 *
 * capabilities JSONB (default {}):
 *   reasoning { levels, default } — dial; adapters map to vendor wire
 *   sampling.temperature { min, max, default, decimals 0|1|2 } — when honored
 * Omit unsupported knobs. Do not triplicate rows for LOW/MEDIUM/HIGH.
 */
INSERT INTO apv_llm_models (
    provider, key, model, release, max_token_capacity,
    soft_capacity_limit_percentage, supports_vision, capabilities,
    published_at, retired_at
) VALUES
    -- anthropic (current API lineup); temperature still honored
    ('anthropic', 'FABLE_5', 'claude-fable-5', '20260609',
        1000000, 85, true,
        '{"sampling":{"temperature":{"min":0,"max":1,"default":1,"decimals":1}}}'::jsonb,
        to_timestamp('202606090000', 'YYYYMMDDHH24MI'), NULL),
    ('anthropic', 'OPUS_5', 'claude-opus-5', '20260609',
        1000000, 85, true,
        '{"sampling":{"temperature":{"min":0,"max":1,"default":1,"decimals":1}}}'::jsonb,
        to_timestamp('202606090000', 'YYYYMMDDHH24MI'), NULL),
    ('anthropic', 'SONNET_5', 'claude-sonnet-5', '20260609',
        1000000, 85, true,
        '{"sampling":{"temperature":{"min":0,"max":1,"default":1,"decimals":1}}}'::jsonb,
        to_timestamp('202606090000', 'YYYYMMDDHH24MI'), NULL),
    ('anthropic', 'HAIKU_4_5', 'claude-haiku-4-5', '20251001',
        200000, 85, true,
        '{"sampling":{"temperature":{"min":0,"max":1,"default":1,"decimals":1}}}'::jsonb,
        to_timestamp('202510010000', 'YYYYMMDDHH24MI'), NULL),
    ('anthropic', 'SONNET_4_6', 'claude-sonnet-4-6', '20260101',
        1000000, 85, true,
        '{"sampling":{"temperature":{"min":0,"max":1,"default":1,"decimals":1}}}'::jsonb,
        to_timestamp('202601010000', 'YYYYMMDDHH24MI'), NULL),

    -- deepseek native API. deepseek-flash is DeepSeek-V4.1-Flash-1017 (vision);
    -- deepseek-v4-flash is retired (migration 20261027060000), kept for billed usage.
    ('deepseek', 'FLASH', 'deepseek-flash', '1017',
        1000000, 85, true,
        '{"sampling":{"temperature":{"min":0,"max":2,"default":1,"decimals":1}}}'::jsonb,
        TIMESTAMPTZ '2026-10-17 00:00:00+00', NULL),
    ('deepseek', 'V4_FLASH', 'deepseek-v4-flash', '0731',
        1000000, 85, false,
        '{"sampling":{"temperature":{"min":0,"max":2,"default":1,"decimals":1}}}'::jsonb,
        to_timestamp('202607310000', 'YYYYMMDDHH24MI'), TIMESTAMPTZ '2026-10-27 06:00:00+00'),
    ('deepseek', 'V4_PRO', 'deepseek-v4-pro', '0813',
        1000000, 85, false,
        '{"sampling":{"temperature":{"min":0,"max":2,"default":1,"decimals":1}}}'::jsonb,
        to_timestamp('202608130000', 'YYYYMMDDHH24MI'), NULL),

    -- Vertex MaaS: LOW/MEDIUM/HIGH all enable reasoning (omit thinking override).
    ('deepseek', 'V4_1_FLASH_MAAS', 'deepseek-v4.1-flash-maas', '4.1',
        1000000, 75, true,
        '{"reasoning":{"levels":["LOW","MEDIUM","HIGH"],"default":"MEDIUM"}}'::jsonb,
        TIMESTAMPTZ '2026-10-23 00:00:00+00', NULL),

    -- gemini 3.x: reasoning dial; sampling omitted (temp/top_* ignored by Google)
    ('gemini', '3_8_FLASH', 'gemini-3.8-flash', '3.8',
        1048576, 85, true,
        '{"reasoning":{"levels":["LOW","MEDIUM","HIGH"],"default":"MEDIUM"}}'::jsonb,
        to_timestamp('202609020000', 'YYYYMMDDHH24MI'), NULL),
    ('gemini', '3_6_FLASH', 'gemini-3.6-flash', '3.6',
        1000000, 85, true,
        '{"reasoning":{"levels":["LOW","MEDIUM","HIGH"],"default":"MEDIUM"}}'::jsonb,
        to_timestamp('202608010000', 'YYYYMMDDHH24MI'), NULL),
    ('gemini', '3_5_FLASH', 'gemini-3.5-flash', '3.5',
        1000000, 85, true,
        '{"reasoning":{"levels":["LOW","MEDIUM","HIGH"],"default":"MEDIUM"}}'::jsonb,
        to_timestamp('202607010000', 'YYYYMMDDHH24MI'), NULL),
    ('gemini', '3_5_FLASH_LITE', 'gemini-3.5-flash-lite', '3.5',
        1000000, 85, true,
        '{"reasoning":{"levels":["LOW","MEDIUM","HIGH"],"default":"MEDIUM"}}'::jsonb,
        to_timestamp('202607010000', 'YYYYMMDDHH24MI'), NULL),
    ('gemini', '3_1_PRO', 'gemini-3.1-pro-preview', '3.1',
        1000000, 85, true,
        '{"reasoning":{"levels":["LOW","MEDIUM","HIGH"],"default":"MEDIUM"}}'::jsonb,
        to_timestamp('202606010000', 'YYYYMMDDHH24MI'), NULL),
    -- gemini 2.5: temperature still honored
    ('gemini', '2_5_PRO', 'gemini-2.5-pro', '2.5',
        1000000, 85, true,
        '{"sampling":{"temperature":{"min":0,"max":2,"default":1,"decimals":1}}}'::jsonb,
        to_timestamp('202505010000', 'YYYYMMDDHH24MI'), NULL),
    ('gemini', '2_5_FLASH', 'gemini-2.5-flash', '2.5',
        1000000, 85, true,
        '{"sampling":{"temperature":{"min":0,"max":2,"default":1,"decimals":1}}}'::jsonb,
        to_timestamp('202505010000', 'YYYYMMDDHH24MI'), NULL),
    ('gemini', '2_5_FLASH_LITE', 'gemini-2.5-flash-lite', '2.5',
        1000000, 85, true,
        '{"sampling":{"temperature":{"min":0,"max":2,"default":1,"decimals":1}}}'::jsonb,
        to_timestamp('202505010000', 'YYYYMMDDHH24MI'), NULL),

    -- openai (GPT-5.6 family + still-listed gpt-4o)
    ('openai', 'GPT_5_6_SOL', 'gpt-5.6-sol', '5.6',
        1050000, 85, true,
        '{"sampling":{"temperature":{"min":0,"max":2,"default":1,"decimals":1}}}'::jsonb,
        to_timestamp('202607010000', 'YYYYMMDDHH24MI'), NULL),
    ('openai', 'GPT_5_6_TERRA', 'gpt-5.6-terra', '5.6',
        1050000, 85, true,
        '{"sampling":{"temperature":{"min":0,"max":2,"default":1,"decimals":1}}}'::jsonb,
        to_timestamp('202607010000', 'YYYYMMDDHH24MI'), NULL),
    ('openai', 'GPT_5_6_LUNA', 'gpt-5.6-luna', '5.6',
        1050000, 85, true,
        '{"sampling":{"temperature":{"min":0,"max":2,"default":1,"decimals":1}}}'::jsonb,
        to_timestamp('202607010000', 'YYYYMMDDHH24MI'), NULL),
    ('openai', 'GPT_4O', 'gpt-4o', '4o',
        128000, 85, true,
        '{"sampling":{"temperature":{"min":0,"max":2,"default":1,"decimals":1}}}'::jsonb,
        to_timestamp('202408060000', 'YYYYMMDDHH24MI'), NULL)
ON CONFLICT DO NOTHING;
