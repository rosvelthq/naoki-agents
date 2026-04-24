CREATE TABLE ticket_thread_messages (
    id                UUID   PRIMARY KEY DEFAULT gen_random_uuid(),
    ticket_thread_id  UUID   NOT NULL REFERENCES ticket_threads (id) ON DELETE CASCADE,
    account_id        UUID   REFERENCES accounts (id),
    author            TEXT   NOT NULL CHECK (author IN ('USER', 'AGENT', 'SYSTEM')),
    message           TEXT   NOT NULL,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_ticket_thread_messages_thread ON ticket_thread_messages (ticket_thread_id);

-- RLS: no policies => deny-all for roles subject to RLS until policies are added.
ALTER TABLE ticket_thread_messages ENABLE ROW LEVEL SECURITY;
