/**
 * wsp_envs
 */
CREATE TABLE wsp_envs (
    "organization_id"
        UUID NOT NULL,
    "id"
        UUID NOT NULL
        DEFAULT uuidv7(),
    "project_id"
        UUID NOT NULL,
    "name"
        TEXT NOT NULL,
    "value"
        TEXT NOT NULL,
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
    UNIQUE ("organization_id", "project_id", "name")
);

ALTER TABLE wsp_envs ENABLE ROW LEVEL SECURITY;

/**
 * wsp_secrets
 */
CREATE TABLE wsp_secrets (
    "organization_id"
        UUID NOT NULL,
    "id"
        UUID NOT NULL
        DEFAULT uuidv7(),
    "project_id"
        UUID NOT NULL,
    "name"
        TEXT NOT NULL,
    "reference"
        TEXT NOT NULL,
    "ciphertext"
        BYTEA NOT NULL,
    "key_id"
        TEXT NOT NULL,
    "created_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),
    "rotated_at"
        TIMESTAMPTZ NULL,

    PRIMARY KEY ("organization_id", "id"),
    FOREIGN KEY ("organization_id", "project_id")
        REFERENCES prj_projects ("organization_id", "id")
        ON DELETE CASCADE,
    UNIQUE ("organization_id", "project_id", "name"),
    UNIQUE ("organization_id", "project_id", "reference")
);

ALTER TABLE wsp_secrets ENABLE ROW LEVEL SECURITY;

/**
 * wsp_image_builds
 */
CREATE TABLE wsp_image_builds (
    "id"
        UUID PRIMARY KEY
        DEFAULT uuidv7(),
    "repository_id"
        UUID NOT NULL
        REFERENCES vcs_repositories (id)
        ON DELETE CASCADE,
    "fingerprint"
        TEXT NOT NULL,
    "digest"
        TEXT NULL,
    "origin"
        TEXT NOT NULL
        CHECK ("origin" IN ('repo_blob', 'database')),
    "status"
        TEXT NOT NULL
        CHECK ("status" IN ('pending', 'building', 'succeeded', 'failed')),
    "error"
        TEXT NULL,
    "smoke_status"
        TEXT NULL
        CHECK (
            "smoke_status" IS NULL
            OR "smoke_status" IN ('pending', 'passed', 'failed', 'skipped')
        ),
    "smoke_failed_in"
        TEXT NULL,
    "smoke_exit_code"
        INT NULL,
    "smoke_log_tail"
        TEXT NULL,
    "smoke_duration_ms"
        INT NULL,
    "smoked_at"
        TIMESTAMPTZ NULL,
    "smoke_skip_reason"
        TEXT NULL
        CHECK (
            "smoke_skip_reason" IS NULL
            OR "smoke_skip_reason" IN (
                'awaiting_configuration',
                'no_workflow_scripts'
            )
        ),
    "created_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),
    "updated_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now()
);

CREATE UNIQUE INDEX wsp_image_builds_repo_fingerprint_uq
ON wsp_image_builds ("repository_id", "fingerprint");

CREATE INDEX wsp_image_builds_repo_latest_idx
ON wsp_image_builds ("repository_id", "created_at" DESC);

ALTER TABLE wsp_image_builds ENABLE ROW LEVEL SECURITY;

/**
 * wsp_naokifiles
 */
CREATE TABLE wsp_naokifiles (
    "repository_id"
        UUID PRIMARY KEY
        REFERENCES vcs_repositories (id)
        ON DELETE CASCADE,
    "content"
        BYTEA NOT NULL,
    "updated_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),
    "superseded_at"
        TIMESTAMPTZ NULL
);

ALTER TABLE wsp_naokifiles ENABLE ROW LEVEL SECURITY;
