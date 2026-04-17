-- vcs_installations holds VCS App installations as a global, hidden catalog.
-- Rows are inserted/updated only after the provider confirms the install
-- (signed callback or webhook). They are never scoped to a tenant — the
-- tenant-aware link lives in a separate repo-to-project table (see plan 07).
CREATE TABLE vcs_installations (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    provider             TEXT NOT NULL CHECK (provider IN ('GITHUB', 'GITLAB', 'BITBUCKET')),
    external_id          TEXT NOT NULL,
    account_id           BIGINT NOT NULL,
    account_login        TEXT NOT NULL,
    account_type         TEXT NOT NULL CHECK (account_type IN ('User', 'Organization')),
    status               TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'suspended', 'deleted')),
    installed_by_user_id UUID REFERENCES accounts (id) ON DELETE SET NULL,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (provider, external_id)
);

ALTER TABLE vcs_installations ENABLE ROW LEVEL SECURITY;
