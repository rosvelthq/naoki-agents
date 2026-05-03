-- Provider-native repo identity, one row per (installation, repository_rid).
-- This table is the FK target for any per-repo data (links, virtual
-- NAOKIFILE drafts, future per-repo settings/metrics) — anything that
-- "belongs to a repo" attaches here, not to a project-link, so it
-- survives re-linking.
--
-- Tenant scoping is *not* stored on this table: organization_id is
-- resolved via projects.organization_id upstream. Provider lives on the
-- referenced installation. Naming convention: `_rid` columns hold
-- provider-native identifiers received verbatim; local UUIDs use the
-- bare `_id` suffix.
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

-- RLS: no policies => deny-all for roles subject to RLS until policies are added.
ALTER TABLE vcs_repositories ENABLE ROW LEVEL SECURITY;
