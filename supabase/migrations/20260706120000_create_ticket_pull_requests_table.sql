/**
 * tkt_ticket_pull_requests
 *
 * Pull requests opened for a ticket during EXECUTION publish. Persisting the
 * PR coordinates (installation + repo + number) lets later actions — a manual
 * "publish"/merge, or code review — locate and act on the PR without replaying
 * the job payload. Independent of the code-review mode: rows are written in all
 * three modes so a manual merge always has a source of truth.
 */
CREATE TABLE tkt_ticket_pull_requests (
    "organization_id"
        UUID NOT NULL
        REFERENCES org_organizations (id)
        ON DELETE CASCADE,
    "id"
        UUID NOT NULL
        DEFAULT uuidv7(),
    "ticket_id"
        UUID NOT NULL,
    "installation_id"
        TEXT NOT NULL,
    "repo_full_name"
        TEXT NOT NULL,
    "pr_number"
        INTEGER NOT NULL,
    "url"
        TEXT NOT NULL DEFAULT '',
    "state"
        TEXT NOT NULL DEFAULT 'OPEN',
    "created_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),
    "updated_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),

    PRIMARY KEY ("organization_id", "id"),
    FOREIGN KEY ("organization_id", "ticket_id")
        REFERENCES tkt_tickets ("organization_id", "id")
        ON DELETE CASCADE,
    UNIQUE ("organization_id", "ticket_id", "repo_full_name", "pr_number")
);

CREATE INDEX tkt_ticket_pull_requests_organization_id_idx
ON tkt_ticket_pull_requests ("organization_id");

CREATE INDEX tkt_ticket_pull_requests_ticket_id_idx
ON tkt_ticket_pull_requests ("organization_id", "ticket_id");

ALTER TABLE tkt_ticket_pull_requests ENABLE ROW LEVEL SECURITY;
