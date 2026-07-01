/**
 * tkt_ticket_members
 *
 * People (organization/project members) assigned to a ticket. Unlike
 * tkt_ticket_agents (one agent per ticket, drives automated execution),
 * a ticket may have N member assignees and they never trigger jobs.
 */
CREATE TABLE tkt_ticket_members (
    "organization_id"
        UUID NOT NULL
        REFERENCES org_organizations (id)
        ON DELETE CASCADE,
    "id"
        UUID NOT NULL
        DEFAULT uuidv7(),
    "ticket_id"
        UUID NOT NULL,
    "account_id"
        UUID NOT NULL
        REFERENCES idn_accounts (id)
        ON DELETE CASCADE,
    "created_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),

    PRIMARY KEY ("organization_id", "id"),
    FOREIGN KEY ("organization_id", "ticket_id")
        REFERENCES tkt_tickets ("organization_id", "id")
        ON DELETE CASCADE,
    UNIQUE ("organization_id", "ticket_id", "account_id")
);

CREATE INDEX tkt_ticket_members_organization_id_idx
ON tkt_ticket_members ("organization_id");

CREATE INDEX tkt_ticket_members_ticket_id_idx
ON tkt_ticket_members ("organization_id", "ticket_id");

CREATE INDEX tkt_ticket_members_account_id_idx
ON tkt_ticket_members ("account_id");

ALTER TABLE tkt_ticket_members ENABLE ROW LEVEL SECURITY;
