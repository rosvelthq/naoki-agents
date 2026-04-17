-- vcs_user_identities holds per-Naoki-account OAuth identities against a VCS
-- provider (plan 07). The access token is stored so the server can re-query
-- the provider per request to authorise repo→project links; no endpoint ever
-- returns the token. One identity per (account_id, provider).
CREATE TABLE vcs_user_identities (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    account_id          UUID NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    provider            TEXT NOT NULL CHECK (provider IN ('GITHUB', 'GITLAB', 'BITBUCKET')),
    provider_user_id    BIGINT NOT NULL,
    login               TEXT NOT NULL,
    access_token        TEXT NOT NULL,
    scopes              TEXT NOT NULL DEFAULT '', -- comma-separated, no array type needed for such a small set
    token_expires_at    TIMESTAMPTZ,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (account_id, provider)
);

ALTER TABLE vcs_user_identities ENABLE ROW LEVEL SECURITY;

-- vcs_repository_links binds one repo (under a global installation) to one
-- Naoki project in one tenant. Created only after the calling user's OAuth
-- token confirms they can see the repo under that installation; the endpoint
-- re-validates per request (plan 07, step 5).
CREATE TABLE vcs_repository_links (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id     UUID NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    project_id          UUID NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    provider            TEXT NOT NULL CHECK (provider IN ('GITHUB', 'GITLAB', 'BITBUCKET')),
    installation_id     UUID NOT NULL REFERENCES vcs_installations (id) ON DELETE CASCADE,
    repo_id             BIGINT NOT NULL,
    repo_full_name      TEXT NOT NULL,
    created_by_user_id  UUID NOT NULL REFERENCES accounts (id) ON DELETE RESTRICT,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (project_id, installation_id, repo_id)
);

CREATE INDEX vcs_repository_links_project_idx
    ON vcs_repository_links (organization_id, project_id);

ALTER TABLE vcs_repository_links ENABLE ROW LEVEL SECURITY;
