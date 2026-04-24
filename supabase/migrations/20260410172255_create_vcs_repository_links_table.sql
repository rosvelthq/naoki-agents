-- Binds a provider repo (under an installation) to a project.
CREATE TABLE vcs_repository_links (
    id                  UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id     UUID        NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    project_id          UUID        NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    provider            TEXT        NOT NULL CHECK (provider IN ('GITHUB', 'GITLAB', 'BITBUCKET')),
    installation_id     UUID        NOT NULL REFERENCES vcs_installations (id) ON DELETE CASCADE,
    repo_id             BIGINT      NOT NULL,
    repo_full_name      TEXT        NOT NULL,
    default_branch      TEXT        NOT NULL DEFAULT 'main',
    created_by_user_id  UUID        NOT NULL REFERENCES accounts (id) ON DELETE RESTRICT,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (project_id, installation_id, repo_id)
);

CREATE INDEX vcs_repository_links_project_idx
    ON vcs_repository_links (organization_id, project_id);

-- RLS: no policies => deny-all for roles subject to RLS until policies are added.
ALTER TABLE vcs_repository_links ENABLE ROW LEVEL SECURITY;
