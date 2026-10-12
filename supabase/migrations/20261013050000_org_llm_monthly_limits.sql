-- Optional organization caps for completed LLM usage in the UTC calendar month.
CREATE TABLE org_llm_monthly_limits (
    organization_id UUID PRIMARY KEY REFERENCES org_organizations (id) ON DELETE CASCADE,
    monthly_token_limit BIGINT NULL CHECK (monthly_token_limit >= 0),
    monthly_credit_limit_scaled BIGINT NULL CHECK (monthly_credit_limit_scaled >= 0),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by UUID NULL
);

ALTER TABLE org_llm_monthly_limits ENABLE ROW LEVEL SECURITY;

INSERT INTO org_permissions (resource, action, description) VALUES
    ('llm_spend_limits', 'read', 'View organization monthly LLM spend limits and usage'),
    ('llm_spend_limits', 'manage', 'Set organization monthly LLM spend limits');

INSERT INTO org_role_permissions (role_id, permission_id)
SELECT role.id, permission.id
FROM org_roles role
CROSS JOIN org_permissions permission
WHERE permission.resource = 'llm_spend_limits'
  AND (role.name = 'admin' OR (role.name = 'member' AND permission.action = 'read'));
