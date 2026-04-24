-- Generic job queue. Per-kind data lives in payload; ticket refs use payload + GIN index.
CREATE TABLE jobs (
    id                UUID   PRIMARY KEY DEFAULT gen_random_uuid(),
    kind              TEXT   NOT NULL DEFAULT 'EVALUATION' CHECK (kind IN (
        'EVALUATION', 'EXECUTION', 'DECOMPOSITION', 'CODE_REVIEW'
    )),
    status            TEXT   NOT NULL DEFAULT 'QUEUED' CHECK (status IN (
        'QUEUED', 'RUNNING', 'SUCCEEDED', 'FAILED', 'CANCELLED'
    )),
    priority          INTEGER NOT NULL DEFAULT 0,
    payload           JSONB  NOT NULL DEFAULT '{}'::jsonb,
    idempotency_key   TEXT   NULL,
    attempt           INTEGER NOT NULL DEFAULT 0
        CHECK (attempt >= 0),
    max_attempts      INTEGER NOT NULL DEFAULT 3
        CHECK (max_attempts >= 1),
    locked_by         TEXT   NULL,
    locked_at         TIMESTAMPTZ,
    lock_key          TEXT   NULL,
    note              TEXT   NULL,
    started_at        TIMESTAMPTZ,
    completed_at      TIMESTAMPTZ,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX idx_jobs_idempotency_active
    ON jobs (idempotency_key)
    WHERE idempotency_key IS NOT NULL
      AND status IN ('QUEUED', 'RUNNING');

CREATE INDEX idx_jobs_dequeue
    ON jobs (priority DESC, created_at ASC)
    WHERE status = 'QUEUED';

CREATE INDEX idx_jobs_payload_tickets
    ON jobs USING GIN ((payload -> 'tickets') jsonb_path_ops);

CREATE UNIQUE INDEX idx_jobs_running_lock_key
    ON jobs (lock_key)
    WHERE status = 'RUNNING' AND lock_key IS NOT NULL;

-- RLS: no policies => deny-all for roles subject to RLS until policies are added.
ALTER TABLE jobs ENABLE ROW LEVEL SECURITY;
