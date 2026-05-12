/**
 * prj_roles
 */
CREATE TABLE prj_roles (
    id          UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    name        TEXT        NOT NULL UNIQUE,
    description TEXT        NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

ALTER TABLE prj_roles ENABLE ROW LEVEL SECURITY;

/**
 * prj_permissions
 */
CREATE TABLE prj_permissions (
    id          UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    resource    TEXT        NOT NULL,
    action      TEXT        NOT NULL,
    description TEXT        NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (resource, action)
);

ALTER TABLE prj_permissions ENABLE ROW LEVEL SECURITY;

/**
 * prj_role_permissions
 */
CREATE TABLE prj_role_permissions (
    role_id       UUID NOT NULL REFERENCES prj_roles (id) ON DELETE CASCADE,
    permission_id UUID NOT NULL REFERENCES prj_permissions (id) ON DELETE CASCADE,
    PRIMARY KEY (role_id, permission_id)
);

ALTER TABLE prj_role_permissions ENABLE ROW LEVEL SECURITY;

/**
 * prj_projects
 */
CREATE TABLE prj_projects (
    id               UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    name             TEXT        NOT NULL UNIQUE,
    description      TEXT        NOT NULL DEFAULT '',
    organization_id  UUID        NOT NULL REFERENCES org_organizations (id),
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);

ALTER TABLE prj_projects ENABLE ROW LEVEL SECURITY;

/**
 * prj_members
 */
CREATE TABLE prj_members (
    id          UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id  UUID        NOT NULL REFERENCES prj_projects (id) ON DELETE CASCADE,
    account_id  UUID        NOT NULL REFERENCES idn_accounts (id) ON DELETE CASCADE,
    role_id     UUID        NOT NULL REFERENCES prj_roles (id),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (project_id, account_id)
);

ALTER TABLE prj_members ENABLE ROW LEVEL SECURITY;
