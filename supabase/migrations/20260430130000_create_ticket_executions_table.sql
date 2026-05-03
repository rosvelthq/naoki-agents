-- Per-attempt log of the EXECUTION worker. One row per EXECUTION job
-- run. The row is created in status RUNNING at the start of the run so
-- it survives a worker crash; apply (or the reaper) flips it to a
-- terminal status. The table is otherwise append-only.
--
-- Per-repo outputs (branch / SHAs / diff / pr_number) live in the child
-- table ticket_execution_workspaces — one row per project repo the
-- attempt touched.
CREATE TABLE ticket_executions (
    id              UUID         PRIMARY KEY DEFAULT gen_random_uuid(),
    ticket_id       UUID         NOT NULL REFERENCES tickets (id) ON DELETE CASCADE,
    job_id          UUID         NOT NULL,
    status          TEXT         NOT NULL
        CHECK (status IN ('RUNNING', 'SUCCEEDED', 'FAILED', 'ABORTED', 'GAVE_UP')),
    iteration_count INTEGER      NOT NULL DEFAULT 0,
    tokens_used     INTEGER      NOT NULL DEFAULT 0,
    cost_usd        NUMERIC(12,6) NOT NULL DEFAULT 0,
    stopped_reason  TEXT         NULL,
    started_at      TIMESTAMPTZ  NOT NULL DEFAULT now(),
    completed_at    TIMESTAMPTZ  NULL,
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT now()
);

CREATE INDEX idx_ticket_executions_ticket
    ON ticket_executions (ticket_id, created_at DESC);
CREATE INDEX idx_ticket_executions_job
    ON ticket_executions (job_id);

-- RLS: no policies => deny-all for roles subject to RLS until policies are added.
ALTER TABLE ticket_executions ENABLE ROW LEVEL SECURITY;
