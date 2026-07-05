/**
 * orc_environments + orc_environment_endpoints
 *
 * Long-lived ticket-scoped web environment. Lifecycle on orc_environments; routable
 * container/port tuples on orc_environment_endpoints. Containers located by label
 * naoki.environment_id = id.
 */
CREATE TABLE orc_environments (
    "id"
        UUID PRIMARY KEY
        DEFAULT uuidv7(),
    "organization_id"
        UUID NOT NULL
        REFERENCES org_organizations (id)
        ON DELETE CASCADE,
    "project_id"
        UUID NOT NULL,
    "ticket_id"
        UUID,
    "repository_id"
        UUID NOT NULL
        REFERENCES vcs_repositories (id)
        ON DELETE CASCADE,
    "branch"
        TEXT NOT NULL,
    "image_digest"
        TEXT NOT NULL
        DEFAULT '',
    "status"
        TEXT NOT NULL
        DEFAULT 'PENDING'
        CHECK ("status" IN ('PENDING','BOOTING','RUNNING','REBOOTING','STOPPED','ERROR')),
    "last_error"
        TEXT NOT NULL
        DEFAULT '',
    "expires_at"
        TIMESTAMPTZ,
    "created_by"
        UUID
        REFERENCES idn_accounts (id)
        ON DELETE SET NULL,
    "created_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),
    "updated_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),

    FOREIGN KEY ("organization_id", "project_id")
        REFERENCES prj_projects ("organization_id", "id")
        ON DELETE CASCADE,
    FOREIGN KEY ("organization_id", "ticket_id")
        REFERENCES tkt_tickets ("organization_id", "id")
        ON DELETE CASCADE
);

CREATE TABLE orc_environment_endpoints (
    "id"
        UUID PRIMARY KEY
        DEFAULT uuidv7(),
    "environment_id"
        UUID NOT NULL
        REFERENCES orc_environments (id)
        ON DELETE CASCADE,
    "container_name"
        TEXT NOT NULL,
    "host_port"
        INTEGER NOT NULL
        CHECK ("host_port" > 0 AND "host_port" <= 65535),
    "container_port"
        INTEGER NOT NULL
        CHECK ("container_port" > 0 AND "container_port" <= 65535),
    "container_ref"
        TEXT NOT NULL
        DEFAULT '',
    "created_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),
    "updated_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),

    UNIQUE ("environment_id", "host_port"),
    UNIQUE ("environment_id", "container_name", "container_port")
);

CREATE UNIQUE INDEX orc_environments_one_active_per_ticket_idx
    ON orc_environments ("ticket_id")
    WHERE "ticket_id" IS NOT NULL
      AND "status" NOT IN ('STOPPED','ERROR');

CREATE INDEX orc_environments_organization_idx
    ON orc_environments ("organization_id");

CREATE INDEX orc_environments_ticket_idx
    ON orc_environments ("ticket_id");

CREATE INDEX orc_environments_expires_at_idx
    ON orc_environments ("expires_at")
    WHERE "status" = 'RUNNING';

CREATE INDEX orc_environment_endpoints_environment_idx
    ON orc_environment_endpoints ("environment_id");

ALTER TABLE orc_environments ENABLE ROW LEVEL SECURITY;
ALTER TABLE orc_environment_endpoints ENABLE ROW LEVEL SECURITY;
