-- Comment pins (tkt_): element-anchored preview comments on a ticket.
-- Org-scoped; positioned on a preview route via a CSS selector plus
-- guest-document coordinates that survive scroll. Replaces the app's
-- localStorage-only comment store. Linear migration: no IF NOT EXISTS.

-- ---------------------------------------------------------------------------
-- tkt_comment_pins
-- ---------------------------------------------------------------------------

CREATE TABLE tkt_comment_pins (
    "organization_id"
        UUID NOT NULL
        REFERENCES org_organizations (id)
        ON DELETE CASCADE,
    "id"
        UUID NOT NULL
        DEFAULT uuidv7(),
    "ticket_id"
        UUID NOT NULL,
    "route"
        TEXT NOT NULL,
    "selector"
        TEXT NOT NULL,
    "label"
        TEXT NOT NULL
        DEFAULT '',
    "anchor_x"
        DOUBLE PRECISION NOT NULL
        DEFAULT 0,
    "anchor_y"
        DOUBLE PRECISION NOT NULL
        DEFAULT 0,
    "page_x"
        DOUBLE PRECISION NOT NULL
        DEFAULT 0,
    "page_y"
        DOUBLE PRECISION NOT NULL
        DEFAULT 0,
    "resolved"
        BOOLEAN NOT NULL
        DEFAULT false,
    "created_by"
        UUID NULL
        REFERENCES idn_accounts (id),
    "created_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),
    "updated_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),

    PRIMARY KEY ("organization_id", "id"),
    -- Attach root: ticket aggregate (documented exception to shared-identity-only FKs).
    FOREIGN KEY ("organization_id", "ticket_id")
        REFERENCES tkt_tickets ("organization_id", "id")
        ON DELETE CASCADE
);

CREATE INDEX idx_tkt_comment_pins_ticket
ON tkt_comment_pins ("organization_id", "ticket_id");

ALTER TABLE tkt_comment_pins ENABLE ROW LEVEL SECURITY;

-- ---------------------------------------------------------------------------
-- tkt_comment_pin_messages
-- ---------------------------------------------------------------------------

CREATE TABLE tkt_comment_pin_messages (
    "organization_id"
        UUID NOT NULL,
    "id"
        UUID NOT NULL
        DEFAULT uuidv7(),
    "pin_id"
        UUID NOT NULL,
    "text"
        TEXT NOT NULL,
    "created_by"
        UUID NULL
        REFERENCES idn_accounts (id),
    "created_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),

    PRIMARY KEY ("organization_id", "id"),
    FOREIGN KEY ("organization_id", "pin_id")
        REFERENCES tkt_comment_pins ("organization_id", "id")
        ON DELETE CASCADE
);

CREATE INDEX idx_tkt_comment_pin_messages_pin
ON tkt_comment_pin_messages ("organization_id", "pin_id");

ALTER TABLE tkt_comment_pin_messages ENABLE ROW LEVEL SECURITY;
