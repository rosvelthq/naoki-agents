/**
 * An organization's copy of the platform model catalog: which models its turns
 * may run on, how each is labelled, and the default per purpose. No rows means
 * the organization never customized it and the whole platform catalog applies.
 */
CREATE TABLE llm_org_models (
    "organization_id" UUID NOT NULL REFERENCES org_organizations (id) ON DELETE CASCADE,
    "model" TEXT NOT NULL,
    "display_name" TEXT NOT NULL DEFAULT '',
    "enabled" BOOLEAN NOT NULL,
    "created_at" TIMESTAMPTZ NOT NULL DEFAULT now(),
    "updated_at" TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY ("organization_id", "model"),
    CHECK (length("display_name") <= 80)
);

ALTER TABLE llm_org_models ENABLE ROW LEVEL SECURITY;

CREATE TABLE llm_org_model_defaults (
    "organization_id" UUID NOT NULL REFERENCES org_organizations (id) ON DELETE CASCADE,
    "purpose" TEXT NOT NULL CHECK ("purpose" IN ('chat', 'session', 'agentic')),
    "model" TEXT NOT NULL,
    "updated_at" TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY ("organization_id", "purpose"),
    FOREIGN KEY ("organization_id", "model")
        REFERENCES llm_org_models ("organization_id", "model") ON DELETE CASCADE
);

ALTER TABLE llm_org_model_defaults ENABLE ROW LEVEL SECURITY;

INSERT INTO org_permissions (resource, action, description) VALUES
    ('llm_models', 'read', 'List the models enabled for the organization'),
    ('llm_models', 'manage', 'Enable, rename, and set default organization models');

-- Every member reads the enabled models (a model picker needs them); admins manage them.
INSERT INTO org_role_permissions (role_id, permission_id)
SELECT role.id, permission.id
FROM org_roles role
CROSS JOIN org_permissions permission
WHERE permission.resource = 'llm_models'
  AND (role.name = 'admin' OR (role.name = 'member' AND permission.action = 'read'));
