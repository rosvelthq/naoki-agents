-- Ticket sources per project. Each tracker pins exactly one project;
-- tickets resolve their project via tracker.project_id (one FK hop).
CREATE TABLE ticket_trackers (
    id           UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id   UUID        NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    name         TEXT        NOT NULL,
    alias        TEXT        NOT NULL,
    integration  TEXT        NOT NULL CHECK (integration IN ('INTERNAL', 'JIRA', 'LINEAR', 'GITHUB')),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (project_id, alias)
);

-- RLS: no policies => deny-all for roles subject to RLS until policies are added.
ALTER TABLE ticket_trackers ENABLE ROW LEVEL SECURITY;
