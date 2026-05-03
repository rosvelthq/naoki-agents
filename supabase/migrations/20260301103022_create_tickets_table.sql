CREATE TABLE tickets (
    id                 UUID    PRIMARY KEY DEFAULT gen_random_uuid(),
    ticket_tracker_id  UUID    NOT NULL REFERENCES ticket_trackers (id) ON DELETE CASCADE,
    status             TEXT    NOT NULL DEFAULT 'BACKLOG' CHECK (
        status IN ('BACKLOG', 'TODO', 'DOING', 'REVIEWING', 'BLOCKED', 'DONE', 'CANCELLED')
    ),
    substatus          TEXT    NOT NULL DEFAULT '',
    name               TEXT    NOT NULL,
    description        TEXT    NOT NULL DEFAULT '',
    priority           INTEGER NOT NULL DEFAULT 1,
    creator_account_id UUID    REFERENCES accounts (id),
    due_date           TIMESTAMPTZ,
    confidence         INTEGER NULL
        CHECK (confidence IS NULL OR (confidence >= 0 AND confidence <= 100)),
    complexity         TEXT    NULL
        CHECK (
            complexity IS NULL
            OR complexity IN ('SIMPLE', 'STANDARD', 'COMPLEX')
        ),
    assigned_agent_id  UUID    NULL REFERENCES agents (id),
    purpose            TEXT    NULL
        CHECK (purpose IN ('IMPLEMENTATION', 'INVESTIGATION')),
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_tickets_tracker ON tickets (ticket_tracker_id);
CREATE INDEX idx_tickets_status ON tickets (ticket_tracker_id, status);
CREATE INDEX idx_tickets_assigned_agent
    ON tickets (assigned_agent_id)
    WHERE assigned_agent_id IS NOT NULL;

-- RLS: no policies => deny-all for roles subject to RLS until policies are added.
ALTER TABLE tickets ENABLE ROW LEVEL SECURITY;
