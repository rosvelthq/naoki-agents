CREATE TABLE prj_projects (
    id               UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    name             TEXT        NOT NULL UNIQUE,
    description      TEXT        NOT NULL DEFAULT '',
    organization_id  UUID        NOT NULL REFERENCES org_organizations (id),
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);

ALTER TABLE prj_projects ENABLE ROW LEVEL SECURITY;

CREATE TABLE prj_members (
    id          UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id  UUID        NOT NULL REFERENCES prj_projects (id) ON DELETE CASCADE,
    account_id  UUID        NOT NULL REFERENCES idn_accounts (id) ON DELETE CASCADE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (project_id, account_id)
);

ALTER TABLE prj_members ENABLE ROW LEVEL SECURITY;
