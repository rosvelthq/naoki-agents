ALTER TABLE tkt_tickets
    ADD COLUMN origin_thread_id UUID NULL,
    ADD COLUMN origin_position BIGINT NULL,
    ADD CONSTRAINT tkt_tickets_origin_check CHECK (
        (origin_thread_id IS NULL AND origin_position IS NULL)
        OR (origin_thread_id IS NOT NULL AND origin_position IS NOT NULL)
    );
