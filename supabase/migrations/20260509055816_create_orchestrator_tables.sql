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

/**
 * orc_environments + orc_environment_endpoints
 *
 * Long-lived ticket-scoped web environment. Lifecycle on orc_environments; routable
 * container/port tuples on orc_environment_endpoints. Containers located by label
 * naoki.environment_id = id.
 */
CREATE TABLE orc_environments (
    "id"
        UUID PRIMARY KEY
        DEFAULT uuidv7(),
    "organization_id"
        UUID NOT NULL
        REFERENCES org_organizations (id)
        ON DELETE CASCADE,
    "project_id"
        UUID NOT NULL,
    "ticket_id"
        UUID,
    "repository_id"
        UUID NOT NULL
        REFERENCES vcs_repositories (id)
        ON DELETE CASCADE,
    "branch"
        TEXT NOT NULL,
    "image_digest"
        TEXT NOT NULL
        DEFAULT '',
    "status"
        TEXT NOT NULL
        DEFAULT 'PENDING'
        CHECK ("status" IN ('PENDING','BOOTING','RUNNING','REBOOTING','STOPPED','ERROR')),
    "last_error"
        TEXT NOT NULL
        DEFAULT '',
    "expires_at"
        TIMESTAMPTZ,
    "created_by"
        UUID
        REFERENCES idn_accounts (id)
        ON DELETE SET NULL,
    "created_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),
    "updated_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),

    FOREIGN KEY ("organization_id", "project_id")
        REFERENCES prj_projects ("organization_id", "id")
        ON DELETE CASCADE,
    FOREIGN KEY ("organization_id", "ticket_id")
        REFERENCES tkt_tickets ("organization_id", "id")
        ON DELETE CASCADE
);

CREATE TABLE orc_environment_endpoints (
    "id"
        UUID PRIMARY KEY
        DEFAULT uuidv7(),
    "environment_id"
        UUID NOT NULL
        REFERENCES orc_environments (id)
        ON DELETE CASCADE,
    "container_name"
        TEXT NOT NULL,
    "host_port"
        INTEGER NOT NULL
        CHECK ("host_port" > 0 AND "host_port" <= 65535),
    "container_port"
        INTEGER NOT NULL
        CHECK ("container_port" > 0 AND "container_port" <= 65535),
    "container_ref"
        TEXT NOT NULL
        DEFAULT '',
    "created_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),
    "updated_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),

    UNIQUE ("environment_id", "host_port"),
    UNIQUE ("environment_id", "container_name", "container_port")
);

CREATE UNIQUE INDEX orc_environments_one_active_per_ticket_idx
    ON orc_environments ("ticket_id")
    WHERE "ticket_id" IS NOT NULL
      AND "status" NOT IN ('STOPPED','ERROR');

CREATE INDEX orc_environments_organization_idx
    ON orc_environments ("organization_id");

CREATE INDEX orc_environments_ticket_idx
    ON orc_environments ("ticket_id");

CREATE INDEX orc_environments_expires_at_idx
    ON orc_environments ("expires_at")
    WHERE "status" = 'RUNNING';

CREATE INDEX orc_environment_endpoints_environment_idx
    ON orc_environment_endpoints ("environment_id");

ALTER TABLE orc_environments ENABLE ROW LEVEL SECURITY;
ALTER TABLE orc_environment_endpoints ENABLE ROW LEVEL SECURITY;
