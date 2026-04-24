-- Account–organization membership (N:N).
CREATE TABLE account_organizations (
    account_id       UUID        NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    organization_id  UUID        NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (account_id, organization_id)
);

-- RLS: no policies => deny-all for roles subject to RLS until policies are added.
ALTER TABLE account_organizations ENABLE ROW LEVEL SECURITY;
