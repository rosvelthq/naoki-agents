-- Binds a provider repo (under an installation) to a Naoki project.
--
-- Tenant scoping is *not* stored on this table: organization_id is resolved
-- via projects.organization_id upstream (single source of truth). Provider
-- is *not* stored either — it lives on the installation, and we resolve it
-- via installation_id when needed.
--
-- Naming convention: columns suffixed `_rid` hold provider-native (remote)
-- identifiers we receive verbatim from the provider's API. Local UUIDs use
-- the bare `_id` suffix.
CREATE TABLE vcs_repository_links (
    id                  UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id          UUID        NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    installation_id     UUID        NOT NULL REFERENCES vcs_installations (id) ON DELETE CASCADE,
    repository_rid      BIGINT      NOT NULL,
    full_name           TEXT        NOT NULL,
    default_branch      TEXT        NOT NULL DEFAULT 'main',
    created_by_user_id  UUID        NOT NULL REFERENCES accounts (id) ON DELETE RESTRICT,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (project_id, installation_id, repository_rid)
);

CREATE INDEX vcs_repository_links_project_idx
    ON vcs_repository_links (project_id);

-- RLS: no policies => deny-all for roles subject to RLS until policies are added.
ALTER TABLE vcs_repository_links ENABLE ROW LEVEL SECURITY;
