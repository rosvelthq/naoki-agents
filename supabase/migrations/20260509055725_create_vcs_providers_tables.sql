-- `_rid` columns hold provider-native (remote) ids; local UUIDs use `_id`.

-- Tenant-agnostic: a single installation can serve repos for N
-- organizations, so no organization_id here.
/**
 * vcs_installations
 */
CREATE TABLE vcs_installations (
    id                    UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    provider              TEXT        NOT NULL CHECK (provider IN ('GITHUB', 'GITLAB', 'BITBUCKET')),
    installation_rid      TEXT        NOT NULL,
    account_rid           BIGINT      NOT NULL,
    account_login         TEXT        NOT NULL,
    account_type          TEXT        NOT NULL CHECK (account_type IN ('User', 'Organization')),
    status                TEXT        NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'suspended', 'deleted')),
    installed_by_user_id  UUID        REFERENCES idn_accounts (id) ON DELETE SET NULL,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at            TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (provider, installation_rid)
);

ALTER TABLE vcs_installations ENABLE ROW LEVEL SECURITY;

-- TODO(security): access_token must move to envelope encryption (pgsodium
-- or app-layer KMS).
/**
 * vcs_identities
 */
CREATE TABLE vcs_identities (
    id                UUID   PRIMARY KEY DEFAULT gen_random_uuid(),
    account_id        UUID   NOT NULL REFERENCES idn_accounts (id) ON DELETE CASCADE,
    provider          TEXT   NOT NULL CHECK (provider IN ('GITHUB', 'GITLAB', 'BITBUCKET')),
    account_rid       BIGINT NOT NULL,
    login             TEXT   NOT NULL,
    access_token      TEXT   NOT NULL,
    scopes            TEXT   NOT NULL DEFAULT '',
    token_expires_at  TIMESTAMPTZ,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (account_id, provider)
);

ALTER TABLE vcs_identities ENABLE ROW LEVEL SECURITY;

-- FK target for any per-repo data so it survives re-linking.
/**
 * vcs_repositories
 */
CREATE TABLE vcs_repositories (
    id              UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    installation_id UUID        NOT NULL REFERENCES vcs_installations (id) ON DELETE CASCADE,
    repository_rid  BIGINT      NOT NULL,
    full_name       TEXT        NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (installation_id, repository_rid)
);

CREATE INDEX vcs_repositories_installation_idx
    ON vcs_repositories (installation_id);

ALTER TABLE vcs_repositories ENABLE ROW LEVEL SECURITY;

-- default_branch is per-link, not per-repo: different projects may track
-- different working branches of the same repository.
/**
 * vcs_links
 */
CREATE TABLE vcs_links (
    id                  UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id          UUID        NOT NULL REFERENCES prj_projects (id) ON DELETE CASCADE,
    repository_id       UUID        NOT NULL REFERENCES vcs_repositories (id) ON DELETE CASCADE,
    default_branch      TEXT        NOT NULL DEFAULT 'main',
    created_by_user_id  UUID        NOT NULL REFERENCES idn_accounts (id) ON DELETE RESTRICT,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (project_id, repository_id)
);

CREATE INDEX vcs_links_project_idx
    ON vcs_links (project_id);

CREATE INDEX vcs_links_repository_idx
    ON vcs_links (repository_id);

ALTER TABLE vcs_links ENABLE ROW LEVEL SECURITY;
