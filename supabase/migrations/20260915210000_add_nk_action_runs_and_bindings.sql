-- nk_action_runs + nk_action_bindings (W3808 Naoki Actions / Automations).
-- Linear migration: no IF NOT EXISTS.

CREATE TABLE nk_action_runs (
    "organization_id"
        UUID NOT NULL
        REFERENCES org_organizations (id)
        ON DELETE CASCADE,
    "id"
        UUID NOT NULL
        DEFAULT uuidv7(),
    "project_id"
        UUID NOT NULL,
    "ticket_id"
        UUID NOT NULL,
    "action_kind"
        TEXT NOT NULL,
    "occurrence_key"
        TEXT NOT NULL,
    "status"
        TEXT NOT NULL
        DEFAULT 'pending'
        CHECK ("status" IN ('pending', 'running', 'succeeded', 'failed')),
    "job_id"
        UUID NULL
        REFERENCES orc_jobs (id),
    "current_step"
        TEXT NULL,
    "error_code"
        TEXT NULL,
    "error_message"
        TEXT NULL,
    "created_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),
    "updated_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),

    PRIMARY KEY ("organization_id", "id"),
    UNIQUE ("ticket_id", "action_kind", "occurrence_key"),
    FOREIGN KEY ("organization_id", "project_id")
        REFERENCES prj_projects ("organization_id", "id"),
    FOREIGN KEY ("organization_id", "ticket_id")
        REFERENCES tkt_tickets ("organization_id", "id")
        ON DELETE CASCADE
);

CREATE INDEX idx_nk_action_runs_ticket
ON nk_action_runs ("organization_id", "ticket_id");

CREATE INDEX idx_nk_action_runs_job
ON nk_action_runs ("job_id")
WHERE "job_id" IS NOT NULL;

ALTER TABLE nk_action_runs ENABLE ROW LEVEL SECURITY;

-- Missing binding row ⇒ catalog default (enabled) in application code.
CREATE TABLE nk_action_bindings (
    "organization_id"
        UUID NOT NULL
        REFERENCES org_organizations (id)
        ON DELETE CASCADE,
    "project_id"
        UUID NOT NULL,
    "action_kind"
        TEXT NOT NULL,
    "enabled"
        BOOLEAN NOT NULL
        DEFAULT true,
    "created_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),
    "updated_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),

    PRIMARY KEY ("organization_id", "project_id", "action_kind"),
    FOREIGN KEY ("organization_id", "project_id")
        REFERENCES prj_projects ("organization_id", "id")
        ON DELETE CASCADE
);

CREATE INDEX idx_nk_action_bindings_project
ON nk_action_bindings ("organization_id", "project_id");

ALTER TABLE nk_action_bindings ENABLE ROW LEVEL SECURITY;
