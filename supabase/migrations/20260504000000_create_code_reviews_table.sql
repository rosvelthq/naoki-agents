-- Append-only audit of CODE_REVIEW jobs. One row per review run. The
-- verdict (APPROVE / REJECT) and the per-finding breakdown are immutable
-- once written; the apply use case never updates this table.
CREATE TABLE code_reviews (
    id           UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    ticket_id    UUID        NOT NULL REFERENCES tickets(id) ON DELETE CASCADE,
    attempt_id   UUID        NOT NULL REFERENCES ticket_executions(id) ON DELETE CASCADE,
    job_id       TEXT        NOT NULL,
    verdict      TEXT        NOT NULL CHECK (verdict IN ('APPROVE', 'REJECT')),
    score        INT         NOT NULL,
    summary      TEXT        NOT NULL DEFAULT '',
    findings     JSONB       NOT NULL DEFAULT '[]',
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX code_reviews_ticket_id_idx  ON code_reviews(ticket_id);
CREATE INDEX code_reviews_attempt_id_idx ON code_reviews(attempt_id);

ALTER TABLE code_reviews ENABLE ROW LEVEL SECURITY;
