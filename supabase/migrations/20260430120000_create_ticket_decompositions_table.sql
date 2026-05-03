-- Append-only decomposition results for a parent ticket.
-- One row per DECOMPOSITION job run; child_ticket_ids lists the IDs of
-- the children created by that run. The parent → child edges themselves
-- live in `ticket_relations` (kind = 'CHILD_OF') so existing
-- relations APIs (ListChildren, NewRelations) work unchanged.
-- source_ref is opaque (e.g. job id) and intentionally not a foreign
-- key to the generic `jobs` table.
CREATE TABLE ticket_decompositions (
    id                 UUID         PRIMARY KEY DEFAULT gen_random_uuid(),
    parent_ticket_id   UUID         NOT NULL REFERENCES tickets (id) ON DELETE CASCADE,
    job_id             UUID         NOT NULL,
    summary            TEXT         NOT NULL DEFAULT '',
    reasoning          TEXT         NOT NULL DEFAULT '',
    child_ticket_ids   UUID[]       NOT NULL,
    source             TEXT         NOT NULL
        CHECK (source IN ('AUTOMATED', 'MANUAL')),
    source_ref         TEXT         NULL,
    created_at         TIMESTAMPTZ  NOT NULL DEFAULT now()
);

CREATE INDEX idx_ticket_decompositions_parent
    ON ticket_decompositions (parent_ticket_id, created_at DESC);
CREATE INDEX idx_ticket_decompositions_job
    ON ticket_decompositions (job_id);

-- RLS: no policies => deny-all for roles subject to RLS until policies are added.
ALTER TABLE ticket_decompositions ENABLE ROW LEVEL SECURITY;
