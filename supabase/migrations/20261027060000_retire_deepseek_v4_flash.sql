-- DeepSeek retired deepseek-v4-flash: the API serves the name with
-- DeepSeek-V4.1-Flash-1017 and bills it at the deepseek-flash price.
-- Prod routes to deepseek-flash, so the legacy row leaves the catalog.
-- Its pricing rows stay for the usage already billed against them.
UPDATE apv_llm_models
SET retired_at = TIMESTAMPTZ '2026-10-27 06:00:00+00'
WHERE provider = 'deepseek' AND model = 'deepseek-v4-flash' AND retired_at IS NULL;
