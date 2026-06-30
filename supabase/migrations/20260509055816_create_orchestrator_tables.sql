/**
 * orc_jobs
 */
CREATE TABLE orc_jobs (
    "id"
        UUID PRIMARY KEY
        DEFAULT uuidv7(),
    "organization_id"
        UUID NULL
        REFERENCES org_organizations (id)
        ON DELETE CASCADE,
    "idempotency"
        TEXT NOT NULL,
    "kind"
        TEXT NOT NULL,
    "status"
        TEXT NOT NULL
        DEFAULT 'QUEUED'
        CHECK ("status" IN ('QUEUED', 'RUNNING', 'FINISHED')),
    "priority"
        INTEGER NOT NULL
        DEFAULT 0,
    "payload"
        JSONB NOT NULL
        DEFAULT '{}'::jsonb,
    "result"
        JSONB NULL
        DEFAULT '{}'::jsonb,
    "lock_key"
        TEXT NULL,
    "attempt"
        INTEGER NOT NULL
        DEFAULT 1,
    "max_attempts"
        INTEGER NOT NULL
        DEFAULT 3,
    "claimable_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),
    "expires_at"
        TIMESTAMPTZ NULL,
    "created_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),
    "updated_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),
    "last_activity_at"
        TIMESTAMPTZ NULL
);

CREATE UNIQUE INDEX jobs_one_open_per_idempotency_idx
ON orc_jobs ("idempotency")
WHERE "status" IN ('QUEUED', 'RUNNING');

CREATE INDEX jobs_claim_idx
ON orc_jobs (
    "kind",
    "status",
    "claimable_at",
    "priority" DESC,
    "created_at" ASC,
    "id" ASC
)
WHERE "status" = 'QUEUED';

CREATE INDEX jobs_history_idx
ON orc_jobs ("idempotency", "created_at" DESC, "id" DESC);

CREATE INDEX idx_orc_jobs_payload_tickets
ON orc_jobs USING gin (("payload" -> 'tickets') jsonb_path_ops);

CREATE INDEX idx_orc_jobs_org_claimable
ON orc_jobs ("organization_id", "status", "claimable_at")
WHERE "organization_id" IS NOT NULL;

CREATE INDEX idx_orc_jobs_global_claimable
ON orc_jobs ("status", "claimable_at")
WHERE "organization_id" IS NULL;

ALTER TABLE orc_jobs ENABLE ROW LEVEL SECURITY;

-- Terminal run outcomes live in orc_job_logs; orc_jobs.status is queue state only.
/**
 * orc_job_logs
 */
CREATE TABLE orc_job_logs (
    "id"
        UUID PRIMARY KEY
        DEFAULT uuidv7(),
    "job_id"
        UUID NOT NULL
        REFERENCES orc_jobs (id),
    "organization_id"
        UUID NULL
        REFERENCES org_organizations (id)
        ON DELETE CASCADE,
    "status"
        TEXT NOT NULL
        CHECK ("status" IN (
            'RUNNING',
            'SNOOZED',
            'SUCCEEDED',
            'FAILED',
            'UNWORKABLE',
            'EXPIRED',
            'CANCELLED'
        )),
    "note"
        TEXT NULL,
    "locked_by"
        TEXT NULL,
    "locked_key"
        TEXT NULL,
    "attempt"
        INTEGER NOT NULL,
    "started_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),
    "finished_at"
        TIMESTAMPTZ NULL
);

CREATE INDEX idx_orc_job_logs_job
ON orc_job_logs ("job_id", "started_at" DESC);

CREATE INDEX idx_orc_job_logs_running_lock
ON orc_job_logs ("locked_key")
WHERE "status" = 'RUNNING' AND "locked_key" IS NOT NULL;

CREATE INDEX idx_orc_job_logs_organization
ON orc_job_logs ("organization_id")
WHERE "organization_id" IS NOT NULL;

ALTER TABLE orc_job_logs ENABLE ROW LEVEL SECURITY;

/**
 * computed_jobs
 */
CREATE VIEW computed_jobs AS
WITH latest_log AS (
    SELECT DISTINCT ON ("job_id")
        "job_id",
        "status" AS log_status,
        "attempt" AS log_attempt
    FROM orc_job_logs
    ORDER BY "job_id" ASC, "started_at" DESC
)

SELECT
    j.*,
    CASE
        WHEN
            j."expires_at" IS NOT NULL
            AND j."expires_at" <= now()
            AND j."status" != 'FINISHED'
            THEN 'EXPIRED'
        WHEN
            l.log_status = 'FAILED'
            AND l.log_attempt >= j."max_attempts"
            THEN 'EXHAUSTED'
        WHEN
            j."status" = 'QUEUED'
            AND j."claimable_at" > now()
            THEN 'ASLEEP'
        ELSE j."status"
    END AS computed_status
FROM orc_jobs AS j
LEFT JOIN latest_log AS l ON j."id" = l."job_id";
