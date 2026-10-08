/**
 * vcs_link_setups
 *
 * A repository being created from a template for a project: the pending link
 * the app shows from the moment the person clicks until the link exists. The
 * repository-initialization job advances `stage`; once the link is created
 * (`link_id`), the link's NAOKIFILE evaluation and image build take over.
 */
CREATE TABLE IF NOT EXISTS vcs_link_setups (
    "organization_id"
        UUID NOT NULL,
    "id"
        UUID NOT NULL
        DEFAULT uuidv7(),
    "project_id"
        UUID NOT NULL,
    "template_id"
        UUID NOT NULL,
    "repository_name"
        TEXT NOT NULL,
    "stage"
        TEXT NOT NULL
        DEFAULT 'queued',
    "error"
        TEXT NULL,
    "job_id"
        UUID NULL,
    "link_id"
        UUID NULL,
    "created_by_user_id"
        UUID NULL
        REFERENCES idn_accounts (id)
        ON DELETE SET NULL,
    "created_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),
    "updated_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),

    PRIMARY KEY ("organization_id", "id"),
    FOREIGN KEY ("organization_id", "project_id")
        REFERENCES prj_projects ("organization_id", "id")
        ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS vcs_link_setups_project_idx
ON vcs_link_setups ("organization_id", "project_id", "created_at" DESC);

ALTER TABLE vcs_link_setups ENABLE ROW LEVEL SECURITY;
