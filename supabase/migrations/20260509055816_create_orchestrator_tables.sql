-- orc_jobs: only 3 states (QUEUED, RUNNING, FINISHED).
-- One row per logical job. Same row cycles QUEUED→RUNNING→QUEUED on retry.
-- Terminal once FINISHED.
-- idempotency is the logical identity (formerly job_key).
/**
 * orc_jobs
 */
CREATE TABLE orc_jobs (
    id              UUID      PRIMARY KEY DEFAULT gen_random_uuid(),
    idempotency     TEXT      NOT NULL,
    kind            TEXT      NOT NULL,
    status          TEXT      NOT NULL DEFAULT 'QUEUED' CHECK (status IN (
        'QUEUED', 'RUNNING', 'FINISHED'
    )),
    priority        INTEGER   NOT NULL DEFAULT 0,
    payload         JSONB     NOT NULL DEFAULT '{}'::jsonb,
    result          JSONB     NULL DEFAULT '{}'::jsonb,
    lock_key        TEXT      NULL,
    attempt         INTEGER   NOT NULL DEFAULT 1,
    max_attempts    INTEGER   NOT NULL DEFAULT 3,
    claimable_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at      TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Only one active (QUEUED or RUNNING) row per idempotency.
CREATE UNIQUE INDEX jobs_one_open_per_idempotency_idx
    ON orc_jobs (idempotency)
    WHERE status IN ('QUEUED', 'RUNNING');

-- Claim ordering: priority DESC, then oldest first.
CREATE INDEX jobs_claim_idx
    ON orc_jobs (kind, status, claimable_at, priority DESC, created_at ASC, id ASC)
    WHERE status = 'QUEUED';

-- History lookup by idempotency.
CREATE INDEX jobs_history_idx
    ON orc_jobs (idempotency, created_at DESC, id DESC);

-- Payload ticket filter (unchanged).
CREATE INDEX idx_orc_jobs_payload_tickets
    ON orc_jobs USING GIN ((payload -> 'tickets') jsonb_path_ops);

-- orc_job_logs: append-only operational history. Every claim writes a
-- RUNNING log row. Every resolution updates it with the terminal detail.
/**
 * orc_job_logs
 */
CREATE TABLE orc_job_logs (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    job_id      UUID NOT NULL REFERENCES orc_jobs(id),
    status      TEXT NOT NULL CHECK (status IN (
        'RUNNING', 'SNOOZED', 'SUCCEEDED', 'FAILED', 'UNWORKABLE', 'EXPIRED', 'CANCELLED'
    )),
    note        TEXT,
    locked_by   TEXT,
    locked_key  TEXT,
    attempt     INTEGER NOT NULL,
    started_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    finished_at TIMESTAMPTZ
);
CREATE INDEX idx_orc_job_logs_job ON orc_job_logs (job_id, started_at DESC);
CREATE INDEX idx_orc_job_logs_running_lock ON orc_job_logs (locked_key) WHERE status = 'RUNNING' AND locked_key IS NOT NULL;

-- Computed status view: derived EXPIRED/EXHAUSTED/ASLEEP from the 3-state model.
CREATE VIEW computed_jobs AS
WITH latest_log AS (
    SELECT DISTINCT ON (job_id)
        job_id, status AS log_status, attempt AS log_attempt
    FROM orc_job_logs
    ORDER BY job_id, started_at DESC
)
SELECT
    j.*,
    CASE
        WHEN j.expires_at IS NOT NULL
            AND j.expires_at <= now()
            AND j.status != 'FINISHED'
            THEN 'EXPIRED'
        WHEN l.log_status = 'FAILED'
            AND l.log_attempt >= j.max_attempts
            THEN 'EXHAUSTED'
        WHEN j.status = 'QUEUED'
            AND j.claimable_at > now()
            THEN 'ASLEEP'
        ELSE j.status
    END AS computed_status
FROM orc_jobs j
LEFT JOIN latest_log l ON l.job_id = j.id;

ALTER TABLE orc_jobs ENABLE ROW LEVEL SECURITY;
ALTER TABLE orc_job_logs ENABLE ROW LEVEL SECURITY;
