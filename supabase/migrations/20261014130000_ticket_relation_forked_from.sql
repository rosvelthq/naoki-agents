ALTER TABLE tkt_relations
    DROP CONSTRAINT tkt_relations_type_check;

ALTER TABLE tkt_relations
    ADD CONSTRAINT tkt_relations_type_check
    CHECK ("type" IN ('CHILD_OF', 'BLOCKED_BY', 'FORKED_FROM'));

ALTER TABLE tkt_relations
    ADD COLUMN turn_id UUID NULL,
    ADD CONSTRAINT tkt_relations_fork_turn_check CHECK (
        ("type" = 'FORKED_FROM' AND turn_id IS NOT NULL)
        OR ("type" <> 'FORKED_FROM' AND turn_id IS NULL)
    );
