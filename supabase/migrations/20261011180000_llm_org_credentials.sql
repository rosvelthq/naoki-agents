/**
 * Organization-owned LLM credentials and their entitlement/metering metadata.
 * Secret bytes are sealed by OrgKeysService before they reach this table.
 */
CREATE TABLE llm_org_credentials (
    "id" UUID PRIMARY KEY DEFAULT uuidv7(),
    "organization_id" UUID NOT NULL REFERENCES org_organizations (id) ON DELETE CASCADE,
    "provider" TEXT NOT NULL CHECK ("provider" IN ('openai', 'anthropic', 'gemini')),
    "label" TEXT NOT NULL,
    "sealed_secret" BYTEA NOT NULL,
    "secret_last4" TEXT NOT NULL,
    "config" JSONB NOT NULL DEFAULT '{}'::jsonb,
    "status" TEXT NOT NULL DEFAULT 'unverified'
        CHECK ("status" IN ('unverified', 'active', 'failing')),
    "verified_at" TIMESTAMPTZ NULL,
    "last_error" TEXT NULL,
    "created_by" UUID NULL REFERENCES idn_accounts (id) ON DELETE SET NULL,
    "created_at" TIMESTAMPTZ NOT NULL DEFAULT now(),
    "updated_at" TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE ("organization_id", "provider"),
    CHECK (jsonb_typeof("config") = 'object')
);

ALTER TABLE llm_org_credentials ENABLE ROW LEVEL SECURITY;

UPDATE bil_plans
SET limits = limits || jsonb_build_object(
    'custom_llm_keys', CASE WHEN code = 'enterprise' THEN 'null'::jsonb ELSE '0'::jsonb END
), updated_at = now()
WHERE NOT (limits ? 'custom_llm_keys');

ALTER TABLE bil_entitlement_overrides
    DROP CONSTRAINT bil_entitlement_overrides_key_check;
ALTER TABLE bil_entitlement_overrides
    ADD CONSTRAINT bil_entitlement_overrides_key_check CHECK ("key" IN (
        'seats', 'projects', 'repositories', 'tickets', 'threads_per_ticket',
        'mcp_servers', 'custom_llm_keys'
    ));

INSERT INTO org_permissions (resource, action, description) VALUES
    ('llm_credentials', 'read', 'List organization LLM credentials'),
    ('llm_credentials', 'manage', 'Create, verify, and delete organization LLM credentials');

INSERT INTO org_role_permissions (role_id, permission_id)
SELECT role.id, permission.id
FROM org_roles role
CROSS JOIN org_permissions permission
WHERE role.name = 'admin'
  AND permission.resource = 'llm_credentials';

ALTER TABLE orc_llm_usage_turns
    ADD COLUMN credential_source TEXT NOT NULL DEFAULT 'platform'
        CHECK (credential_source IN ('platform', 'org'));
ALTER TABLE orc_llm_usage_messages
    ADD COLUMN credential_source TEXT NOT NULL DEFAULT 'platform'
        CHECK (credential_source IN ('platform', 'org'));
