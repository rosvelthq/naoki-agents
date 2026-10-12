CREATE TABLE org_runtime_settings (
    "organization_id" UUID PRIMARY KEY REFERENCES org_organizations (id) ON DELETE CASCADE,
    "preview_ttl_minutes" INTEGER NULL CHECK ("preview_ttl_minutes" BETWEEN 15 AND 1440),
    "created_at" TIMESTAMPTZ NOT NULL DEFAULT now(),
    "updated_at" TIMESTAMPTZ NOT NULL DEFAULT now()
);

ALTER TABLE org_runtime_settings ENABLE ROW LEVEL SECURITY;

INSERT INTO org_permissions (resource, action, description) VALUES
    ('organization_settings', 'read', 'Read organization runtime settings'),
    ('organization_settings', 'manage', 'Manage organization runtime settings');

INSERT INTO org_role_permissions (role_id, permission_id)
SELECT role.id, permission.id
FROM org_roles role
CROSS JOIN org_permissions permission
WHERE permission.resource = 'organization_settings'
  AND (role.name = 'admin' OR (role.name = 'member' AND permission.action = 'read'));
