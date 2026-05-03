-- Per-repo image build outcomes. One row per (repository, fingerprint):
-- the NAOKIFILE evaluation worker upserts here so downstream jobs
-- (execution, code review) can read "the current image for repo X" as a
-- single indexed lookup instead of scanning the queue.
--
-- Origin tracks where the resolved NAOKIFILE came from (committed repo
-- blob vs. database-stored virtual draft) — useful for surfacing
-- "missing in repo" UX without re-resolving.
--
-- Smoke columns capture the project-level smoke phase verdict that
-- runs after the build succeeds (clones the repo, materializes
-- RUNTIME.{ENVS,SECRETS}, executes WORKFLOWS.SCRIPTS.SETUP plus one
-- configured smoke entry). All smoke_* columns are nullable: NULL
-- smoke_status means "eligible to attempt".
--
-- smoke_skip_reason explains *why* a smoke run was skipped, distinct
-- from smoke_status='skipped'. New reason values require a migration
-- so callers/UI explicitly opt in.
CREATE TABLE repo_image_builds (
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

CREATE UNIQUE INDEX repo_image_builds_repo_fingerprint_uq
    ON repo_image_builds (repository_id, fingerprint);

CREATE INDEX repo_image_builds_repo_latest_idx
    ON repo_image_builds (repository_id, created_at DESC);

-- RLS: no policies => deny-all for roles subject to RLS until policies are added.
ALTER TABLE repo_image_builds ENABLE ROW LEVEL SECURITY;
