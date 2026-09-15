-- LLM connection declarations published into the dotenv matrix by apv_fnload_llms.
-- ADAPTER presence includes the connection in EXTERNALS:LLMS_ENUM (W3807).
-- Secrets (API_KEY) and regional PROJECT/LOCATION stay in process env / Secrets Manager;
-- this seed only plants the non-secret connection shape for local/stage parity.
INSERT INTO apv_entries (env_key, env_value, override) VALUES
    ('EXTERNALS:LLMS:GEMINI:ADAPTER', 'gemini_native', false),
    ('EXTERNALS:LLMS:GEMINI:DEFAULT_MODEL', 'gemini-2.5-flash', false),
    ('EXTERNALS:LLMS:DEEPSEEK:ADAPTER', 'openai_compat', false),
    ('EXTERNALS:LLMS:DEEPSEEK:DEFAULT_MODEL', 'deepseek-v4-flash', false),
    ('EXTERNALS:LLMS:OPENAI:ADAPTER', 'openai_compat', false),
    ('EXTERNALS:LLMS:ANTHROPIC:ADAPTER', 'anthropic_messages', false)
ON CONFLICT (env_key) DO UPDATE
SET env_value = EXCLUDED.env_value,
    override = EXCLUDED.override,
    updated_at = now();
