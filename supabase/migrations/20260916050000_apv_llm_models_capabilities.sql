-- Request-shaping policy for catalog models (reasoning dials, sampling ranges).
-- Empty {} = adapter default behavior. Optional blocks only when useful.
-- Does not triplicate catalog/pricing rows for LOW/MEDIUM/HIGH.

ALTER TABLE apv_llm_models
  ADD COLUMN capabilities JSONB NOT NULL DEFAULT '{}'::jsonb;

COMMENT ON COLUMN apv_llm_models.capabilities IS
  'Open JSON policy: optional reasoning{levels,default} and sampling{temperature|top_p|top_k:{min,max,default,decimals}}. Unknown keys ignored at runtime.';

-- Gemini 3.x: thinking levels; Google ignores temperature/top_p/top_k on 3.x.
UPDATE apv_llm_models
SET capabilities = jsonb_build_object(
  'reasoning', jsonb_build_object(
    'levels', jsonb_build_array('LOW', 'MEDIUM', 'HIGH'),
    'default', 'MEDIUM'
  )
)
WHERE provider = 'gemini'
  AND model IN (
    'gemini-3.8-flash',
    'gemini-3.6-flash',
    'gemini-3.5-flash',
    'gemini-3.5-flash-lite',
    'gemini-3.1-pro-preview'
  );

-- Gemini 2.5: temperature still honored; reasoning optional/omitted for day-1.
UPDATE apv_llm_models
SET capabilities = jsonb_build_object(
  'sampling', jsonb_build_object(
    'temperature', jsonb_build_object(
      'min', 0,
      'max', 2,
      'default', 1,
      'decimals', 1
    )
  )
)
WHERE provider = 'gemini'
  AND model IN (
    'gemini-2.5-pro',
    'gemini-2.5-flash',
    'gemini-2.5-flash-lite'
  );

-- Vendors that still honor temperature (day-1 sampling policy).
UPDATE apv_llm_models
SET capabilities = jsonb_build_object(
  'sampling', jsonb_build_object(
    'temperature', jsonb_build_object(
      'min', 0,
      'max', 1,
      'default', 1,
      'decimals', 1
    )
  )
)
WHERE provider = 'anthropic';

UPDATE apv_llm_models
SET capabilities = jsonb_build_object(
  'sampling', jsonb_build_object(
    'temperature', jsonb_build_object(
      'min', 0,
      'max', 2,
      'default', 1,
      'decimals', 1
    )
  )
)
WHERE provider IN ('deepseek', 'openai');
