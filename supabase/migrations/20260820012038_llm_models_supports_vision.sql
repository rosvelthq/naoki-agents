-- Vision capability flag for LLM models (appvars catalog).
ALTER TABLE apv_llm_models
    ADD COLUMN supports_vision BOOLEAN NOT NULL DEFAULT false;

-- Conservative seed: only patterns known to accept image input.
UPDATE apv_llm_models
SET supports_vision = true
WHERE (
    provider = 'openai'
    AND (
        model LIKE 'gpt-4o%'
        OR model LIKE 'gpt-4-turbo%'
        OR model LIKE 'o1%'
        OR model LIKE 'o3%'
        OR model LIKE 'chatgpt-4o%'
    )
) OR (
    provider = 'anthropic'
    AND model LIKE 'claude-%'
) OR (
    provider = 'gemini'
    AND model LIKE 'gemini-%'
);
