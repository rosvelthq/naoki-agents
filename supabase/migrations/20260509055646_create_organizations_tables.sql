CREATE TABLE org_organizations (
    id                  UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    name                TEXT        NOT NULL,
    namespace           TEXT        NOT NULL UNIQUE,
    creator_account_id  UUID        NOT NULL REFERENCES idn_accounts (id),
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now()
);

ALTER TABLE org_organizations ENABLE ROW LEVEL SECURITY;

CREATE TABLE org_members (
    id                     UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    account_id             UUID        NOT NULL REFERENCES idn_accounts (id) ON DELETE CASCADE,
    organization_id        UUID        NOT NULL REFERENCES org_organizations (id) ON DELETE CASCADE,
    is_organization_owner  BOOLEAN     NOT NULL DEFAULT false,
    status                 TEXT        NOT NULL DEFAULT 'ACTIVE'
        CHECK (status IN ('ACTIVE', 'INVITED', 'DISABLED')),
    created_at             TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (account_id, organization_id)
);

ALTER TABLE org_members ENABLE ROW LEVEL SECURITY;
