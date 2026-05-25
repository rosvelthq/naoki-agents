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
