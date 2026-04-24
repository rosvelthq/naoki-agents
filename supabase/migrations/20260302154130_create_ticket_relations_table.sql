CREATE TABLE ticket_relations (
    id              UUID   PRIMARY KEY DEFAULT gen_random_uuid(),
    from_ticket_id  UUID   NOT NULL REFERENCES tickets (id) ON DELETE CASCADE,
    to_ticket_id    UUID   NOT NULL REFERENCES tickets (id) ON DELETE CASCADE,
    type            TEXT   NOT NULL CHECK (type IN ('CHILD_OF', 'BLOCKED_BY')),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (from_ticket_id, to_ticket_id, type)
);

CREATE INDEX idx_ticket_relations_from ON ticket_relations (from_ticket_id);
CREATE INDEX idx_ticket_relations_to ON ticket_relations (to_ticket_id);

-- RLS: no policies => deny-all for roles subject to RLS until policies are added.
ALTER TABLE ticket_relations ENABLE ROW LEVEL SECURITY;
