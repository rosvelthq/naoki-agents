/**
 * vcs_installations
 */
CREATE TABLE vcs_installations (
    "id"
        UUID PRIMARY KEY
        DEFAULT uuidv7(),
    "provider"
        TEXT NOT NULL
        CHECK ("provider" IN ('GITHUB', 'GITLAB', 'BITBUCKET')),
    "installation_rid"
        TEXT NOT NULL,
    "account_rid"
        BIGINT NOT NULL,
    "account_login"
        TEXT NOT NULL,
    "account_type"
        TEXT NOT NULL
        CHECK ("account_type" IN ('User', 'Organization')),
    "status"
        TEXT NOT NULL
        DEFAULT 'active'
        CHECK ("status" IN ('active', 'suspended', 'deleted')),
    "installed_by_user_id"
        UUID NULL
        REFERENCES idn_accounts (id)
        ON DELETE SET NULL,
    "created_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),
    "updated_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),

    UNIQUE ("provider", "installation_rid")
);

ALTER TABLE vcs_installations ENABLE ROW LEVEL SECURITY;

/**
 * vcs_identities
 */
-- TODO(security): move access_token to envelope encryption (pgsodium or app KMS).
CREATE TABLE vcs_identities (
    "id"
        UUID PRIMARY KEY
        DEFAULT uuidv7(),
    "account_id"
        UUID NOT NULL
        REFERENCES idn_accounts (id)
        ON DELETE CASCADE,
    "provider"
        TEXT NOT NULL
        CHECK ("provider" IN ('GITHUB', 'GITLAB', 'BITBUCKET')),
    "account_rid"
        BIGINT NOT NULL,
    "login"
        TEXT NOT NULL,
    "access_token"
        TEXT NOT NULL,
    "scopes"
        TEXT NOT NULL
        DEFAULT '',
    "token_expires_at"
        TIMESTAMPTZ NULL,
    "created_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),
    "updated_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),

    UNIQUE ("account_id", "provider")
);

ALTER TABLE vcs_identities ENABLE ROW LEVEL SECURITY;

/**
 * vcs_repositories
 */
CREATE TABLE vcs_repositories (
    "id"
        UUID PRIMARY KEY
        DEFAULT uuidv7(),
    "installation_id"
        UUID NOT NULL
        REFERENCES vcs_installations (id)
        ON DELETE CASCADE,
    "repository_rid"
        BIGINT NOT NULL,
    "full_name"
        TEXT NOT NULL,
    "created_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),
    "updated_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),

    UNIQUE ("installation_id", "repository_rid")
);

CREATE INDEX vcs_repositories_installation_idx
ON vcs_repositories ("installation_id");

ALTER TABLE vcs_repositories ENABLE ROW LEVEL SECURITY;

/**
 * vcs_links
 */
CREATE TABLE vcs_links (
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
    "default_branch"
        TEXT NOT NULL
        DEFAULT 'main',
    "created_by_user_id"
        UUID NOT NULL
        REFERENCES idn_accounts (id)
        ON DELETE RESTRICT,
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
    UNIQUE ("organization_id", "project_id", "repository_id")
);

CREATE INDEX vcs_links_project_idx
ON vcs_links ("organization_id", "project_id");

CREATE INDEX vcs_links_repository_idx
ON vcs_links ("repository_id");

CREATE INDEX vcs_links_created_by_idx
ON vcs_links ("created_by_user_id");

ALTER TABLE vcs_links ENABLE ROW LEVEL SECURITY;

/**
 * vcs_templates
 */
CREATE TABLE vcs_templates (
    "id"
        UUID PRIMARY KEY
        DEFAULT uuidv7(),
    "package_id"
        TEXT NOT NULL,
    "version"
        INTEGER NOT NULL,
    "name"
        TEXT NOT NULL,
    "description"
        TEXT NULL,
    "stacks"
        JSONB NOT NULL
        DEFAULT '{}'::jsonb,
    "naokifile"
        TEXT NOT NULL,
    "installation"
        JSONB NOT NULL,
    "published_at"
        TIMESTAMPTZ NULL,
    "deprecated_at"
        TIMESTAMPTZ NULL,
    "created_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),
    "updated_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),

    CONSTRAINT vcs_templates_version_positive
        CHECK ("version" > 0),
    CONSTRAINT vcs_templates_installation_is_array
        CHECK (jsonb_typeof("installation") = 'array'),
    CONSTRAINT vcs_templates_stacks_is_object
        CHECK (jsonb_typeof("stacks") = 'object')
);

CREATE INDEX vcs_templates_package_version_idx
ON vcs_templates ("package_id", "version" DESC);

CREATE INDEX vcs_templates_published_idx
ON vcs_templates ("published_at")
WHERE "published_at" IS NOT NULL AND "deprecated_at" IS NULL;

CREATE INDEX vcs_templates_stacks_gin_idx
ON vcs_templates USING gin ("stacks");

ALTER TABLE vcs_templates ENABLE ROW LEVEL SECURITY;

/**
 * vcs_naokifile_promotions
 */
CREATE TABLE vcs_naokifile_promotions (
    "id"
        UUID PRIMARY KEY
        DEFAULT uuidv7(),
    "organization_id"
        UUID NOT NULL
        REFERENCES org_organizations (id)
        ON DELETE CASCADE,
    "project_id"
        UUID NOT NULL,
    "repository_id"
        UUID NOT NULL
        REFERENCES vcs_repositories (id)
        ON DELETE CASCADE,
    "revision_id"
        UUID NOT NULL,
    "document_hash"
        TEXT NOT NULL,
    "base_branch"
        TEXT NOT NULL,
    "base_commit_sha"
        TEXT NOT NULL,
    "head_branch"
        TEXT NOT NULL,
    "commit_sha"
        TEXT NULL,
    "provider"
        TEXT NOT NULL,
    "pull_request_number"
        BIGINT NULL,
    "pull_request_url"
        TEXT NULL,
    "state"
        TEXT NOT NULL
        CHECK ("state" IN ('REQUESTED', 'PUSHED', 'OPEN', 'FAILED', 'SUPERSEDED')),
    "requested_by_account_id"
        UUID NOT NULL
        REFERENCES idn_accounts (id)
        ON DELETE RESTRICT,
    "error_code"
        TEXT NULL,
    "created_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),
    "updated_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),

    FOREIGN KEY ("organization_id", "project_id")
        REFERENCES prj_projects ("organization_id", "id")
        ON DELETE CASCADE,
    UNIQUE ("organization_id", "project_id", "repository_id", "revision_id")
);

ALTER TABLE vcs_naokifile_promotions ENABLE ROW LEVEL SECURITY;
