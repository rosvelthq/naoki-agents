-- Binds a Naoki project to a vcs_repositories row. Repo identity
-- (installation, full_name) lives on vcs_repositories; this table carries
-- the project↔repo edge, the per-link working branch, and audit fields.
--
-- default_branch is per-link rather than per-repo: different projects may
-- track different working branches of the same repository.
--
-- Tenant scoping is *not* stored here: organization_id is resolved via
-- projects.organization_id upstream (single source of truth).
CREATE TABLE vcs_repository_links (
    id                  UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id          UUID        NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    repository_id       UUID        NOT NULL REFERENCES vcs_repositories (id) ON DELETE CASCADE,
    default_branch      TEXT        NOT NULL DEFAULT 'main',
    created_by_user_id  UUID        NOT NULL REFERENCES accounts (id) ON DELETE RESTRICT,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (project_id, repository_id)
);

CREATE INDEX vcs_repository_links_project_idx
    ON vcs_repository_links (project_id);

CREATE INDEX vcs_repository_links_repository_idx
    ON vcs_repository_links (repository_id);

-- RLS: no policies => deny-all for roles subject to RLS until policies are added.
ALTER TABLE vcs_repository_links ENABLE ROW LEVEL SECURITY;
