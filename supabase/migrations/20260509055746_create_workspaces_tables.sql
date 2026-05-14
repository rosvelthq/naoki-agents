-- Project-scoped, not per-repository-link: a single set of envs is
-- shared by every repo linked to the project.
/**
 * wsp_envs
 */
CREATE TABLE wsp_envs (
    id          UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id  UUID        NOT NULL REFERENCES prj_projects (id) ON DELETE CASCADE,
    name        TEXT        NOT NULL,
    value       TEXT        NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (project_id, name)
);

ALTER TABLE wsp_envs ENABLE ROW LEVEL SECURITY;

-- Cleartext encrypted at rest with pgcrypto's pgp_sym_encrypt; key is
-- held in Supabase Vault and identified by key_id so rotation is
-- possible without rewriting all rows.
/**
 * wsp_secrets
 */
CREATE TABLE wsp_secrets (
    id          UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id  UUID        NOT NULL REFERENCES prj_projects (id) ON DELETE CASCADE,
    name        TEXT        NOT NULL,
    reference   TEXT        NOT NULL,
    ciphertext  BYTEA       NOT NULL,
    key_id      TEXT        NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    rotated_at  TIMESTAMPTZ,
    UNIQUE (project_id, name),
    UNIQUE (project_id, reference)
);

ALTER TABLE wsp_secrets ENABLE ROW LEVEL SECURITY;

/**
 * wsp_directives
 */
CREATE TABLE wsp_directives (
    id           UUID   PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id   UUID   NOT NULL REFERENCES prj_projects (id) ON DELETE CASCADE,
    kind         TEXT   NOT NULL CHECK (
        kind IN ('COMMAND', 'CONVENTION', 'RULE', 'WORKFLOW', 'GUIDE')
    ),
    name         TEXT   NOT NULL,
    description  TEXT   NOT NULL,
    apply_rules  JSONB  NOT NULL,
    content      TEXT   NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (project_id, kind, name)
);

ALTER TABLE wsp_directives ENABLE ROW LEVEL SECURITY;

/**
 * wsp_image_builds
 */
CREATE TABLE wsp_image_builds (
    id                UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    repository_id     UUID        NOT NULL REFERENCES vcs_repositories (id) ON DELETE CASCADE,
    fingerprint       TEXT        NOT NULL,
    digest            TEXT,
    origin            TEXT        NOT NULL CHECK (origin IN ('repo_blob', 'database')),
    status            TEXT        NOT NULL CHECK (status IN ('pending', 'building', 'succeeded', 'failed')),
    error             TEXT,
    smoke_status      TEXT
        CHECK (smoke_status IS NULL
               OR smoke_status IN ('pending', 'passed', 'failed', 'skipped')),
    smoke_failed_in   TEXT,
    smoke_exit_code   INT,
    smoke_log_tail    TEXT,
    smoke_duration_ms INT,
    smoked_at         TIMESTAMPTZ,
    smoke_skip_reason TEXT
        CHECK (smoke_skip_reason IS NULL
               OR smoke_skip_reason IN ('awaiting_configuration', 'no_workflow_scripts')),
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX wsp_image_builds_repo_fingerprint_uq
    ON wsp_image_builds (repository_id, fingerprint);

CREATE INDEX wsp_image_builds_repo_latest_idx
    ON wsp_image_builds (repository_id, created_at DESC);

ALTER TABLE wsp_image_builds ENABLE ROW LEVEL SECURITY;

/**
 * wsp_naokifiles
 */
CREATE TABLE wsp_naokifiles (
    repository_id UUID PRIMARY KEY REFERENCES vcs_repositories (id) ON DELETE CASCADE,
    content       BYTEA NOT NULL,
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    superseded_at TIMESTAMPTZ
);

ALTER TABLE wsp_naokifiles ENABLE ROW LEVEL SECURITY;

