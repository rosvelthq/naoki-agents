/**
 * wsp_variables unified store (+ target bindings + ticket overlays)
 *
 * Replaces project-wide wsp_envs / wsp_secrets as the configure model.
 * Old tables remain until Go cutover in this epic (do not DROP here).
 *
 * Configure unit: (organization, project, repository_id) — membership via vcs_links
 * enforced in the API (FK allowlist → vcs_repositories only).
 */

/**
 * wsp_variables
 */
CREATE TABLE wsp_variables (
    "organization_id"
        UUID NOT NULL,
    "id"
        UUID NOT NULL
        DEFAULT uuidv7(),
    "project_id"
        UUID NOT NULL,
    "repository_id"
        UUID NOT NULL
        REFERENCES vcs_repositories (id)
        ON DELETE CASCADE,
    "name"
        TEXT NOT NULL,
    "sensitive"
        BOOLEAN NOT NULL
        DEFAULT false,
    "value"
        TEXT NULL,
    "reference"
        TEXT NULL,
    "ciphertext"
        BYTEA NULL,
    "key_id"
        TEXT NULL,
    "created_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),
    "updated_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),

    PRIMARY KEY ("organization_id", "id"),
    FOREIGN KEY ("organization_id", "project_id")
        REFERENCES prj_projects ("organization_id", "id")
        ON DELETE CASCADE,
    UNIQUE ("organization_id", "project_id", "repository_id", "name"),
    CONSTRAINT wsp_variables_store_shape_check CHECK (
        (
            "sensitive" = false
            AND "value" IS NOT NULL
            AND "reference" IS NULL
            AND "ciphertext" IS NULL
            AND "key_id" IS NULL
        )
        OR (
            "sensitive" = true
            AND "value" IS NULL
            AND "reference" IS NOT NULL
            AND "ciphertext" IS NOT NULL
            AND "key_id" IS NOT NULL
        )
    )
);

CREATE UNIQUE INDEX wsp_variables_reference_uidx
    ON wsp_variables ("organization_id", "project_id", "repository_id", "reference")
    WHERE "reference" IS NOT NULL;

CREATE INDEX wsp_variables_project_repo_idx
    ON wsp_variables ("organization_id", "project_id", "repository_id");

ALTER TABLE wsp_variables ENABLE ROW LEVEL SECURITY;

/**
 * wsp_variable_target_bindings — Q16 multi-bind (same value → N targets)
 */
CREATE TABLE wsp_variable_target_bindings (
    "organization_id"
        UUID NOT NULL,
    "variable_id"
        UUID NOT NULL,
    "value_target"
        TEXT NOT NULL
        CHECK ("value_target" IN ('development', 'preview', 'production')),

    PRIMARY KEY ("organization_id", "variable_id", "value_target"),
    FOREIGN KEY ("organization_id", "variable_id")
        REFERENCES wsp_variables ("organization_id", "id")
        ON DELETE CASCADE
);

ALTER TABLE wsp_variable_target_bindings ENABLE ROW LEVEL SECURITY;

/**
 * wsp_ticket_variable_overlays — Q11
 * ticket_id is an opaque cross-module UUID (validated in API); FK allowlist
 * forbids REFERENCES tkt_tickets from wsp_*.
 */
CREATE TABLE wsp_ticket_variable_overlays (
    "organization_id"
        UUID NOT NULL,
    "id"
        UUID NOT NULL
        DEFAULT uuidv7(),
    "ticket_id"
        UUID NOT NULL,
    "repository_id"
        UUID NOT NULL
        REFERENCES vcs_repositories (id)
        ON DELETE CASCADE,
    "name"
        TEXT NOT NULL,
    "value_target"
        TEXT NOT NULL
        CHECK ("value_target" IN ('development', 'preview', 'production')),
    "sensitive"
        BOOLEAN NOT NULL
        DEFAULT false,
    "value"
        TEXT NULL,
    "reference"
        TEXT NULL,
    "ciphertext"
        BYTEA NULL,
    "key_id"
        TEXT NULL,
    "created_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),
    "updated_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),

    PRIMARY KEY ("organization_id", "id"),
    FOREIGN KEY ("organization_id")
        REFERENCES org_organizations ("id")
        ON DELETE CASCADE,
    UNIQUE ("organization_id", "ticket_id", "repository_id", "name", "value_target"),
    CONSTRAINT wsp_ticket_variable_overlays_store_shape_check CHECK (
        (
            "sensitive" = false
            AND "value" IS NOT NULL
            AND "reference" IS NULL
            AND "ciphertext" IS NULL
            AND "key_id" IS NULL
        )
        OR (
            "sensitive" = true
            AND "value" IS NULL
            AND "reference" IS NOT NULL
            AND "ciphertext" IS NOT NULL
            AND "key_id" IS NOT NULL
        )
    )
);

CREATE INDEX wsp_ticket_variable_overlays_ticket_repo_idx
    ON wsp_ticket_variable_overlays ("organization_id", "ticket_id", "repository_id");

ALTER TABLE wsp_ticket_variable_overlays ENABLE ROW LEVEL SECURITY;

/**
 * DATA MIGRATION: fan-out project-wide envs → per linked repository
 * Bind all three value targets (legacy bag had no targets).
 * Projects with zero vcs_links: rows skipped (orphans stay in wsp_envs until cutover).
 */
WITH inserted AS (
    INSERT INTO wsp_variables (
        "organization_id",
        "project_id",
        "repository_id",
        "name",
        "sensitive",
        "value",
        "created_at",
        "updated_at"
    )
    SELECT
        e."organization_id",
        e."project_id",
        l."repository_id",
        e."name",
        false,
        e."value",
        e."created_at",
        e."updated_at"
    FROM wsp_envs e
    INNER JOIN vcs_links l
        ON l."organization_id" = e."organization_id"
       AND l."project_id" = e."project_id"
    RETURNING "organization_id", "id"
)
INSERT INTO wsp_variable_target_bindings ("organization_id", "variable_id", "value_target")
SELECT i."organization_id", i."id", t."value_target"
FROM inserted i
CROSS JOIN (VALUES ('development'), ('preview'), ('production')) AS t ("value_target");

WITH inserted AS (
    INSERT INTO wsp_variables (
        "organization_id",
        "project_id",
        "repository_id",
        "name",
        "sensitive",
        "reference",
        "ciphertext",
        "key_id",
        "created_at",
        "updated_at"
    )
    SELECT
        s."organization_id",
        s."project_id",
        l."repository_id",
        s."name",
        true,
        s."reference",
        s."ciphertext",
        s."key_id",
        s."created_at",
        COALESCE(s."rotated_at", s."created_at")
    FROM wsp_secrets s
    INNER JOIN vcs_links l
        ON l."organization_id" = s."organization_id"
       AND s."project_id" = l."project_id"
    ON CONFLICT ("organization_id", "project_id", "repository_id", "name") DO UPDATE SET
        "sensitive"  = true,
        "value"      = NULL,
        "reference"  = EXCLUDED."reference",
        "ciphertext" = EXCLUDED."ciphertext",
        "key_id"     = EXCLUDED."key_id",
        "updated_at" = now()
    RETURNING "organization_id", "id"
)
INSERT INTO wsp_variable_target_bindings ("organization_id", "variable_id", "value_target")
SELECT i."organization_id", i."id", t."value_target"
FROM inserted i
CROSS JOIN (VALUES ('development'), ('preview'), ('production')) AS t ("value_target")
ON CONFLICT DO NOTHING;

-- wsp_envs / wsp_secrets: cleaned/dropped in follow-up migration after orphan check.
