-- Per-repo outputs of an EXECUTION attempt. One row per project repo
-- the attempt touched. ticket_executions keeps loop-level fields
-- (status, counters, cost, timing); branch / SHAs / diff / pr_number
-- live here, where they can be N per attempt.
CREATE TABLE ticket_execution_workspaces (
    id                    UUID         PRIMARY KEY DEFAULT gen_random_uuid(),
    ticket_execution_id   UUID         NOT NULL REFERENCES ticket_executions (id) ON DELETE CASCADE,
    repository_id         UUID         NOT NULL REFERENCES vcs_repositories (id),
    branch_name           TEXT         NOT NULL,
    base_sha              TEXT         NOT NULL,
    head_sha              TEXT         NOT NULL,
    pr_number             INTEGER      NULL,
    diff                  TEXT         NOT NULL DEFAULT '',
    created_at            TIMESTAMPTZ  NOT NULL DEFAULT now(),
    UNIQUE (ticket_execution_id, repository_id)
);

CREATE INDEX idx_ticket_execution_workspaces_execution
    ON ticket_execution_workspaces (ticket_execution_id);

-- RLS: no policies => deny-all for roles subject to RLS until policies are added.
ALTER TABLE ticket_execution_workspaces ENABLE ROW LEVEL SECURITY;
