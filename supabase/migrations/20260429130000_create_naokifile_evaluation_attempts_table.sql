-- Per-attempt log of the agentic NAOKIFILE evaluation loop.
--
-- Sibling to repo_image_builds: that table is keyed by
-- (repository_id, fingerprint) and so cannot hold rows for attempts
-- that short-circuited (duplicate fingerprint) or never built (no row
-- to update). This table records every iteration of the propose loop
-- so the dashboard can answer "how many attempts did this repo take,
-- and what kept failing?" without parsing logs.
--
-- One row per propose call within a job. feedback_kind is NULL on the
-- attempt that ultimately succeeded (if any).
CREATE TABLE naokifile_evaluation_attempts (
    id              UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    repository_id   UUID        NOT NULL REFERENCES vcs_repositories (id) ON DELETE CASCADE,
    job_id          UUID,
    attempt         INT         NOT NULL CHECK (attempt >= 1),
    fingerprint     TEXT,
    feedback_kind   TEXT        CHECK (feedback_kind IN (
                                    'BUILD_FAILED',
                                    'VERIFY_FAILED',
                                    'SMOKE_FAILED',
                                    'DUPLICATE_FINGERPRINT'
                                )),
    feedback_msg    TEXT,
    workflow        TEXT,
    log_tail        TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX naokifile_evaluation_attempts_repo_idx
    ON naokifile_evaluation_attempts (repository_id, created_at DESC);

CREATE INDEX naokifile_evaluation_attempts_job_idx
    ON naokifile_evaluation_attempts (job_id);

ALTER TABLE naokifile_evaluation_attempts ENABLE ROW LEVEL SECURITY;
