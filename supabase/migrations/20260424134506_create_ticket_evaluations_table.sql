-- Append-only evaluation results for a ticket; source_ref is an opaque pointer (e.g. job id).
CREATE TABLE ticket_evaluations (
    id            UUID   PRIMARY KEY DEFAULT gen_random_uuid(),
    ticket_id     UUID   NOT NULL REFERENCES tickets (id) ON DELETE CASCADE,
    verdict       TEXT   NOT NULL
        CHECK (verdict IN ('AMBIGUOUS', 'COMPLEX', 'MEDIUM_OR_LOWER')),
    complexity    TEXT   NULL
        CHECK (complexity IS NULL OR complexity IN ('SIMPLE', 'STANDARD', 'COMPLEX')),
    confidence    INTEGER NOT NULL
        CHECK (confidence >= 0 AND confidence <= 100),
    summary       TEXT   NOT NULL DEFAULT '',
    reasoning     TEXT   NOT NULL DEFAULT '',
    source        TEXT   NOT NULL DEFAULT 'evaluation'
        CHECK (source IN ('evaluation', 'human')),
    source_ref    TEXT   NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_ticket_evaluations_ticket
    ON ticket_evaluations (ticket_id, created_at DESC);

-- RLS: no policies => deny-all for roles subject to RLS until policies are added.
ALTER TABLE ticket_evaluations ENABLE ROW LEVEL SECURITY;
