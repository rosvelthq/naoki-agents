/**
 * org_roles
 */
CREATE TABLE org_roles (
    id          UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    name        TEXT        NOT NULL UNIQUE,
    description TEXT        NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

ALTER TABLE org_roles ENABLE ROW LEVEL SECURITY;

/**
 * org_permissions
 */
CREATE TABLE org_permissions (
    id          UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    resource    TEXT        NOT NULL,
    action      TEXT        NOT NULL,
    description TEXT        NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (resource, action)
);

ALTER TABLE org_permissions ENABLE ROW LEVEL SECURITY;

/**
 * org_role_permissions
 */
CREATE TABLE org_role_permissions (
    role_id       UUID NOT NULL REFERENCES org_roles (id) ON DELETE CASCADE,
    permission_id UUID NOT NULL REFERENCES org_permissions (id) ON DELETE CASCADE,
    PRIMARY KEY (role_id, permission_id)
);

ALTER TABLE org_role_permissions ENABLE ROW LEVEL SECURITY;

CREATE TABLE org_organizations (
    id                  UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    name                TEXT        NOT NULL,
    namespace           TEXT        NOT NULL UNIQUE,
    creator_account_id  UUID        NOT NULL REFERENCES idn_accounts (id),
    deleted_at          TIMESTAMPTZ,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now()
);

ALTER TABLE org_organizations ENABLE ROW LEVEL SECURITY;

CREATE TABLE org_members (
    id                     UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    account_id             UUID        NOT NULL REFERENCES idn_accounts (id) ON DELETE CASCADE,
    organization_id        UUID        NOT NULL REFERENCES org_organizations (id) ON DELETE CASCADE,
    is_organization_owner  BOOLEAN     NOT NULL DEFAULT false,
    role_id                UUID        REFERENCES org_roles (id),
    status                 TEXT        NOT NULL DEFAULT 'ACTIVE'
        CHECK (status IN ('ACTIVE', 'INVITED', 'DISABLED')),
    created_at             TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (account_id, organization_id)
);

ALTER TABLE org_members ENABLE ROW LEVEL SECURITY;

/**
 * invite_tokens
 */
CREATE TABLE invite_tokens (
    id              UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    token           TEXT        NOT NULL UNIQUE,
    organization_id UUID        NOT NULL REFERENCES org_organizations (id) ON DELETE CASCADE,
    email           TEXT        NOT NULL,
    role_id         UUID        NOT NULL REFERENCES org_roles (id),
    accepted_by     UUID        REFERENCES idn_accounts (id),
    expires_at      TIMESTAMPTZ NOT NULL,
    used            BOOLEAN     NOT NULL DEFAULT false,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

ALTER TABLE invite_tokens ENABLE ROW LEVEL SECURITY;

CREATE TABLE org_sub_statuses (
    organization_id UUID        NOT NULL REFERENCES org_organizations (id) ON DELETE CASCADE,
    status          TEXT        NOT NULL CHECK (
        status IN ('BACKLOG', 'TO_DO', 'IN_PROGRESS', 'IN_REVIEW',
                   'BLOCKED', 'DONE', 'DELIVERED', 'CANCELLED')
    ),
    label           TEXT        NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (organization_id, status, label)
);

CREATE INDEX idx_org_sub_statuses_org_status
    ON org_sub_statuses (organization_id, status);

ALTER TABLE org_sub_statuses ENABLE ROW LEVEL SECURITY;

/**
 * org_agents — assignable principals in the organization catalog.
 */
CREATE TABLE org_agents (
    id               UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id  UUID        NOT NULL REFERENCES org_organizations (id) ON DELETE CASCADE,
    name             TEXT        NOT NULL,
    description      TEXT        NOT NULL DEFAULT '',
    status           TEXT        NOT NULL DEFAULT 'ACTIVE'
        CHECK (status IN ('ACTIVE', 'DISABLED')),
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (organization_id, name)
);

ALTER TABLE org_agents ENABLE ROW LEVEL SECURITY;

CREATE INDEX org_agents_organization_id_idx
    ON org_agents (organization_id);

/**
 * org_skills — reusable procedure catalog entries.
 */
CREATE TABLE org_skills (
    id               UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id  UUID        NOT NULL REFERENCES org_organizations (id) ON DELETE CASCADE,
    name             TEXT        NOT NULL,
    description      TEXT        NOT NULL DEFAULT '',
    content          TEXT        NOT NULL,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (organization_id, name)
);

ALTER TABLE org_skills ENABLE ROW LEVEL SECURITY;

CREATE INDEX org_skills_organization_id_idx
    ON org_skills (organization_id);

/**
 * org_directives — playbook rules scoped to the organization.
 */
CREATE TABLE org_directives (
    id               UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id  UUID        NOT NULL REFERENCES org_organizations (id) ON DELETE CASCADE,
    kind             TEXT        NOT NULL CHECK (
        kind IN ('COMMAND', 'CONVENTION', 'RULE', 'WORKFLOW', 'GUIDE')
    ),
    name             TEXT        NOT NULL,
    description      TEXT        NOT NULL DEFAULT '',
    content          TEXT        NOT NULL,
    rel_agents       JSONB       NOT NULL DEFAULT '[]',
    rel_projects     JSONB       NOT NULL DEFAULT '[]',
    rel_repositories JSONB       NOT NULL DEFAULT '[]',
    rel_globs        JSONB       NOT NULL DEFAULT '[]',
    rel_job_kinds    JSONB       NOT NULL DEFAULT '[]',
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (organization_id, name)
);

ALTER TABLE org_directives ENABLE ROW LEVEL SECURITY;

CREATE INDEX org_directives_organization_id_idx
    ON org_directives (organization_id);

CREATE INDEX org_directives_rel_agents_gin_idx
    ON org_directives USING gin (rel_agents);

CREATE INDEX org_directives_rel_projects_gin_idx
    ON org_directives USING gin (rel_projects);

CREATE INDEX org_directives_rel_repositories_gin_idx
    ON org_directives USING gin (rel_repositories);

/**
 * org_agent_skills — skills linked to an agent profile.
 */
CREATE TABLE org_agent_skills (
    organization_id  UUID        NOT NULL REFERENCES org_organizations (id) ON DELETE CASCADE,
    agent_id         UUID        NOT NULL REFERENCES org_agents (id) ON DELETE CASCADE,
    skill_id         UUID        NOT NULL REFERENCES org_skills (id) ON DELETE CASCADE,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (agent_id, skill_id)
);

ALTER TABLE org_agent_skills ENABLE ROW LEVEL SECURITY;

CREATE INDEX org_agent_skills_organization_id_idx
    ON org_agent_skills (organization_id);
