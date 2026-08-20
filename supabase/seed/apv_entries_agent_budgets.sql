-- Agent wall-clock / lease budgets published as dotenv overlay entries.
-- override=true: APV wins over process env after reload (hourly or POST /internal/appvars/reload).
-- Chat stays at code defaults (10m) and is intentionally not seeded here.
INSERT INTO apv_entries (env_key, env_value, override) VALUES
    ('INTERNAL__SESSIONS__MAX_MINUTES_TIMEOUT', '60', true),
    ('INTERNAL__SESSIONS__MAX_MINUTES_LEASE', '65', true),
    ('INTERNAL__AGENTIC__MAX_MINUTES_TIMEOUT', '60', true),
    ('INTERNAL__AGENTIC__MAX_MINUTES_LEASE', '65', true),
    ('PRESENTATION__WORKERS__EXECUTION__MAX_WALLCLOCK', '1h', true)
ON CONFLICT (env_key) DO UPDATE
SET env_value = EXCLUDED.env_value,
    override = EXCLUDED.override,
    updated_at = now();
