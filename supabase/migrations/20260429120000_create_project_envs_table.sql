-- Per-project environment values that populate the per-job overrides
-- scope (the topmost interpolation scope per the NAOKIFILE spec).
--
-- Project-scoped, not per-repository-link: a single set of envs is
-- shared by every repo linked to the project. Repo-level isolation is
-- governed at the NAOKIFILE layer — a repo that should not see a given
-- variable simply does not reference it from WORKFLOWS.RUNTIME.ENVS.
--
-- Plain (non-secret) values only. Secrets live in project_secrets and
-- are encrypted at rest.
CREATE TABLE project_envs (
    id          UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id  UUID        NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    name        TEXT        NOT NULL,
    value       TEXT        NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (project_id, name)
);

-- RLS: no policies => deny-all for roles subject to RLS until policies are added.
ALTER TABLE project_envs ENABLE ROW LEVEL SECURITY;
