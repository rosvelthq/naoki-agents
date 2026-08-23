-- Session inbound queue: messages delivered mid-turn (next_iteration | after_turn).
-- Tickets module additive table (session chat first attack surface).

CREATE TABLE tkt_session_inbound (
    "id"
        UUID NOT NULL
        DEFAULT gen_random_uuid(),
    "organization_id"
        UUID NOT NULL,
    "ticket_id"
        UUID NOT NULL,
    "account_id"
        UUID NOT NULL
        REFERENCES idn_accounts (id)
        ON DELETE CASCADE,
    "delivery"
        TEXT NOT NULL
        CHECK ("delivery" IN ('next_iteration', 'after_turn')),
    "content"
        TEXT NOT NULL
        DEFAULT '',
    "model"
        TEXT NULL,
    "attachment_ids"
        UUID[] NOT NULL
        DEFAULT '{}',
    "message_id"
        UUID NULL,
    "status"
        TEXT NOT NULL
        DEFAULT 'pending'
        CHECK ("status" IN ('pending', 'consumed', 'cancelled')),
    "created_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),
    "consumed_at"
        TIMESTAMPTZ NULL,

    PRIMARY KEY ("id"),
    FOREIGN KEY ("organization_id", "ticket_id")
        REFERENCES tkt_tickets ("organization_id", "id")
        ON DELETE CASCADE,
    CONSTRAINT tkt_session_inbound_content_or_attachments CHECK (
        length(btrim("content")) > 0
        OR cardinality("attachment_ids") > 0
    )
);

CREATE INDEX tkt_session_inbound_pending_idx
    ON tkt_session_inbound ("organization_id", "ticket_id", "delivery", "created_at")
    WHERE "status" = 'pending';

ALTER TABLE tkt_session_inbound ENABLE ROW LEVEL SECURITY;
