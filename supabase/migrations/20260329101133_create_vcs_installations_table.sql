-- Global VCS app installations. Intentionally tenant-agnostic: a single
-- installation can serve repos for N organizations, so we never attach an
-- organization_id here. Tenant scoping happens further down the chain via
-- vcs_repository_links → projects.organization_id.
--
-- Naming convention: columns suffixed `_rid` hold provider-native (remote)
-- identifiers we receive verbatim from the provider's API. Local UUIDs use
-- the bare `_id` suffix.
CREATE TABLE vcs_installations (
    id                    UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    provider              TEXT        NOT NULL CHECK (provider IN ('GITHUB', 'GITLAB', 'BITBUCKET')),
    installation_rid      TEXT        NOT NULL,
    account_rid           BIGINT      NOT NULL,
    account_login         TEXT        NOT NULL,
    account_type          TEXT        NOT NULL CHECK (account_type IN ('User', 'Organization')),
    status                TEXT        NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'suspended', 'deleted')),
    installed_by_user_id  UUID        REFERENCES accounts (id) ON DELETE SET NULL,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at            TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (provider, installation_rid)
);

-- RLS: no policies => deny-all for roles subject to RLS until policies are added.
ALTER TABLE vcs_installations ENABLE ROW LEVEL SECURITY;
