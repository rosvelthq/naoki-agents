/**
 * prj_roles
 */
CREATE TABLE prj_roles (
    "id"
        UUID PRIMARY KEY
        DEFAULT uuidv7(),
    "name"
        TEXT NOT NULL
        UNIQUE,
    "description"
        TEXT NOT NULL
        DEFAULT '',
    "created_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now()
);

ALTER TABLE prj_roles ENABLE ROW LEVEL SECURITY;

/**
 * prj_permissions
 */
CREATE TABLE prj_permissions (
    "id"
        UUID PRIMARY KEY
        DEFAULT uuidv7(),
    "resource"
        TEXT NOT NULL,
    "action"
        TEXT NOT NULL,
    "description"
        TEXT NOT NULL
        DEFAULT '',
    "created_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),

    UNIQUE ("resource", "action")
);

ALTER TABLE prj_permissions ENABLE ROW LEVEL SECURITY;

/**
 * prj_role_permissions
 */
CREATE TABLE prj_role_permissions (
    "role_id"
        UUID NOT NULL
        REFERENCES prj_roles (id)
        ON DELETE CASCADE,
    "permission_id"
        UUID NOT NULL
        REFERENCES prj_permissions (id)
        ON DELETE CASCADE,

    PRIMARY KEY ("role_id", "permission_id")
);

ALTER TABLE prj_role_permissions ENABLE ROW LEVEL SECURITY;

/**
 * prj_projects
 */
CREATE TABLE prj_projects (
    "organization_id"
        UUID NOT NULL
        REFERENCES org_organizations (id)
        ON DELETE CASCADE,
    "id"
        UUID NOT NULL
        DEFAULT uuidv7(),
    "name"
        TEXT NOT NULL,
    "description"
        TEXT NOT NULL
        DEFAULT '',
    "created_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),
    "updated_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),

    PRIMARY KEY ("organization_id", "id"),
    UNIQUE ("organization_id", "name")
);

ALTER TABLE prj_projects ENABLE ROW LEVEL SECURITY;

/**
 * prj_members
 */
CREATE TABLE prj_members (
    "organization_id"
        UUID NOT NULL,
    "id"
        UUID NOT NULL
        DEFAULT uuidv7(),
    "project_id"
        UUID NOT NULL,
    "account_id"
        UUID NOT NULL
        REFERENCES idn_accounts (id)
        ON DELETE CASCADE,
    "role_id"
        UUID NOT NULL
        REFERENCES prj_roles (id),
    "created_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),
    "updated_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),

    PRIMARY KEY ("organization_id", "id"),
    FOREIGN KEY ("organization_id", "project_id")
        REFERENCES prj_projects ("organization_id", "id")
        ON DELETE CASCADE,
    UNIQUE ("organization_id", "project_id", "account_id")
);

-- FK index: account_id not covered by UNIQUE (organization_id, project_id, account_id).
CREATE INDEX prj_members_account_id_idx
ON prj_members ("account_id");

ALTER TABLE prj_members ENABLE ROW LEVEL SECURITY;
