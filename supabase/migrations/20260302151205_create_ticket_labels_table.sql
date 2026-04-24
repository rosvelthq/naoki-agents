CREATE TABLE ticket_labels (
    ticket_id  UUID        NOT NULL REFERENCES tickets (id) ON DELETE CASCADE,
    label      TEXT        NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (ticket_id, label)
);

-- RLS: no policies => deny-all for roles subject to RLS until policies are added.
ALTER TABLE ticket_labels ENABLE ROW LEVEL SECURITY;
