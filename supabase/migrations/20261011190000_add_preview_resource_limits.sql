-- Preview limits by reserved resources: concurrent vCPU/memory and monthly vCPU-hours.
-- Usage intervals open while an environment is RUNNING (written by the env repository).
ALTER TABLE orc_environments
    ADD COLUMN IF NOT EXISTS cpu_millis INTEGER NULL,
    ADD COLUMN IF NOT EXISTS memory_mib INTEGER NULL;

CREATE TABLE orc_environment_usage (
    id UUID PRIMARY KEY DEFAULT uuidv7(),
    environment_id UUID NOT NULL REFERENCES orc_environments(id) ON DELETE CASCADE,
    organization_id UUID NOT NULL REFERENCES org_organizations(id) ON DELETE CASCADE,
    started_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    ended_at TIMESTAMPTZ NULL,
    cpu_millis INTEGER NOT NULL CHECK (cpu_millis >= 0),
    memory_mib INTEGER NOT NULL CHECK (memory_mib >= 0),
    CHECK (ended_at IS NULL OR ended_at >= started_at)
);

CREATE INDEX orc_environment_usage_organization_started_idx
    ON orc_environment_usage (organization_id, started_at);
CREATE UNIQUE INDEX orc_environment_usage_one_open_interval_idx
    ON orc_environment_usage (environment_id) WHERE ended_at IS NULL;
ALTER TABLE orc_environment_usage ENABLE ROW LEVEL SECURITY;

CREATE TABLE orc_org_preview_grace (
    organization_id UUID PRIMARY KEY REFERENCES org_organizations(id) ON DELETE CASCADE,
    over_since TIMESTAMPTZ NOT NULL
);
ALTER TABLE orc_org_preview_grace ENABLE ROW LEVEL SECURITY;

ALTER TABLE bil_entitlement_overrides
    DROP CONSTRAINT IF EXISTS bil_entitlement_overrides_key_check;
ALTER TABLE bil_entitlement_overrides
    ADD CONSTRAINT bil_entitlement_overrides_key_check CHECK (key IN (
        'seats', 'projects', 'repositories', 'tickets', 'threads_per_ticket', 'mcp_servers', 'custom_llm_keys',
        'preview_concurrent_vcpu', 'preview_concurrent_memory_mib', 'preview_vcpu_hours_month'
    ));

UPDATE bil_plans
SET limits = limits || CASE code
    WHEN 'free' THEN '{"preview_concurrent_vcpu":2,"preview_concurrent_memory_mib":4096,"preview_vcpu_hours_month":40}'::jsonb
    WHEN 'starter' THEN '{"preview_concurrent_vcpu":4,"preview_concurrent_memory_mib":8192,"preview_vcpu_hours_month":200}'::jsonb
    WHEN 'pro' THEN '{"preview_concurrent_vcpu":8,"preview_concurrent_memory_mib":16384,"preview_vcpu_hours_month":800}'::jsonb
    WHEN 'enterprise' THEN '{"preview_concurrent_vcpu":null,"preview_concurrent_memory_mib":null,"preview_vcpu_hours_month":null}'::jsonb
END
WHERE code IN ('free', 'starter', 'pro', 'enterprise');
