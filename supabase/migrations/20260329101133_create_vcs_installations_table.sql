-- Global VCS app installations; tenant scoping is via vcs_repository_links.
CREATE TABLE vcs_installations (
    id                    UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    provider              TEXT        NOT NULL CHECK (provider IN ('GITHUB', 'GITLAB', 'BITBUCKET')),
    external_id           TEXT        NOT NULL,
    account_id            BIGINT      NOT NULL,
    account_login         TEXT        NOT NULL,
    account_type          TEXT        NOT NULL CHECK (account_type IN ('User', 'Organization')),
    status                TEXT        NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'suspended', 'deleted')),
    installed_by_user_id  UUID        REFERENCES accounts (id) ON DELETE SET NULL,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at            TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (provider, external_id)
);

-- RLS: no policies => deny-all for roles subject to RLS until policies are added.
ALTER TABLE vcs_installations ENABLE ROW LEVEL SECURITY;
