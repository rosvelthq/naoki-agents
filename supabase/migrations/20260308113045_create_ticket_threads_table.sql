CREATE TABLE ticket_threads (
    id         UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    ticket_id  UUID        NOT NULL REFERENCES tickets (id) ON DELETE CASCADE,
    type       TEXT        NOT NULL CHECK (type IN ('DISCUSSION', 'WORKLOG', 'REVIEW', 'SYSTEM', 'CHAT')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_ticket_threads_ticket ON ticket_threads (ticket_id);

-- RLS: no policies => deny-all for roles subject to RLS until policies are added.
ALTER TABLE ticket_threads ENABLE ROW LEVEL SECURITY;
