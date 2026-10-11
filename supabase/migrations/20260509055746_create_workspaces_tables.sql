/**
 * wsp_variables
 *
 * One row per (repository, name, value_target). `sensitive` selects store shape:
 * plain `value`, or encrypted `reference`+`ciphertext`+`key_id`.
 * Configure unit: (organization, project, repository_id) — `vcs_links` membership
 * is enforced in the API (FK allowlist → vcs_repositories only).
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
    FOREIGN KEY ("organization_id", "project_id")
        REFERENCES prj_projects ("organization_id", "id")
        ON DELETE CASCADE,
    UNIQUE ("organization_id", "project_id", "repository_id", "name", "value_target"),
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
    ON wsp_variables ("organization_id", "project_id", "repository_id", "reference", "value_target")
    WHERE "reference" IS NOT NULL;

CREATE INDEX wsp_variables_project_repo_idx
    ON wsp_variables ("organization_id", "project_id", "repository_id");

ALTER TABLE wsp_variables ENABLE ROW LEVEL SECURITY;

/**
 * wsp_ticket_variable_overlays
 *
 * Per-ticket overrides layered on wsp_variables at resolve time.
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
 * wsp_mcp_servers
 *
 * Organization-level catalog of MCP servers: user intent (name + URL +
 * optional static headers). Two independent scope wildcards plus an explicit
 * project link table (wsp_mcp_server_projects) — resolution is a plain OR:
 *   - is_org_scoped   → usable in the assistant chat (no project needed).
 *   - is_all_projects → usable in every project (wildcard).
 *   - project links   → additive per-project grants.
 * Both wildcards default false: a fresh server is visible nowhere until
 * scoped or linked. Names are unique per organization. Auth is composable:
 * static headers here, OAuth (system-owned) in wsp_mcp_server_connections.
 *
 * `headers` keeps the header KEYS only (values masked to '') so the set is
 * listable without decryption; `headers_cipher` holds pgp_sym_encrypt(JSON
 * {key:value}) — the same interim pgcrypto mechanism as the OAuth tokens.
 */
CREATE TABLE wsp_mcp_servers (
    "organization_id"
        UUID NOT NULL,
    "id"
        UUID NOT NULL
        DEFAULT uuidv7(),
    "name"
        TEXT NOT NULL,
    "url"
        TEXT NOT NULL,
    "description"
        TEXT NOT NULL
        DEFAULT '',
    "enabled"
        BOOLEAN NOT NULL
        DEFAULT true,
    "is_org_scoped"
        BOOLEAN NOT NULL
        DEFAULT false,
    "is_all_projects"
        BOOLEAN NOT NULL
        DEFAULT false,
    "headers"
        JSONB NOT NULL
        DEFAULT '{}'::jsonb,
    "headers_cipher"
        BYTEA NULL,
    "created_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),
    "updated_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),

    PRIMARY KEY ("organization_id", "id"),
    UNIQUE ("organization_id", "name")
);

ALTER TABLE wsp_mcp_servers ENABLE ROW LEVEL SECURITY;

/**
 * wsp_mcp_server_connections
 *
 * System-owned state per server (the table above is 100% user intent; this
 * one is 100% ours). Holds the in-flight OAuth handshake plus the discovery
 * cache and encrypted tokens. Tokens use pgcrypto ciphertext, the same interim
 * mechanism as the vault. Rows are droppable without loss of user config
 * (FK ON DELETE CASCADE from the server).
 */
CREATE TABLE wsp_mcp_server_connections (
    "organization_id"
        UUID NOT NULL,
    "server_id"
        UUID NOT NULL,
    "handshake"
        TEXT NOT NULL,             -- 'pending' | 'completed' — in-flight OAuth state (fact, not derived)
    "discovery"
        JSONB NULL,                -- RFC 9728 / AS metadata cache (re-validated on use; droppable)
    "client_id"
        TEXT NULL,                 -- dynamic client registration result (credential, fact)
    "code_verifier"
        TEXT NULL,                 -- PKCE verifier, server-side single-use for the in-flight handshake (short-lived, plain)
    "access_token"
        BYTEA NULL,                -- ciphertext
    "refresh_token"
        BYTEA NULL,                -- ciphertext
    "expires_at"
        TIMESTAMPTZ NULL,
    "created_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),
    "updated_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),

    PRIMARY KEY ("organization_id", "server_id"),
    FOREIGN KEY ("organization_id", "server_id")
        REFERENCES wsp_mcp_servers ("organization_id", "id")
        ON DELETE CASCADE
);

ALTER TABLE wsp_mcp_server_connections ENABLE ROW LEVEL SECURITY;

/**
 * wsp_mcp_server_projects
 *
 * Explicit N:N links between a project and an MCP server. A link grants the
 * project access to the server regardless of is_all_projects (OR logic).
 * Rows cascade away with either side.
 */
CREATE TABLE wsp_mcp_server_projects (
    "organization_id"
        UUID NOT NULL,
    "server_id"
        UUID NOT NULL,
    "project_id"
        UUID NOT NULL,
    "created_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),

    PRIMARY KEY ("organization_id", "server_id", "project_id"),
    FOREIGN KEY ("organization_id", "server_id")
        REFERENCES wsp_mcp_servers ("organization_id", "id")
        ON DELETE CASCADE,
    FOREIGN KEY ("organization_id", "project_id")
        REFERENCES prj_projects ("organization_id", "id")
        ON DELETE CASCADE
);

CREATE INDEX idx_wsp_mcp_server_projects_project
    ON wsp_mcp_server_projects ("organization_id", "project_id");

ALTER TABLE wsp_mcp_server_projects ENABLE ROW LEVEL SECURITY;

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
    "head_revision_id"
        UUID NULL,
    "source_kind"
        TEXT NULL
        CHECK ("source_kind" IN ('DRAFT', 'AI_PROPOSAL', 'TICKET_PROPOSAL', 'REPO_BLOB')),
    "version"
        BIGINT NOT NULL
        DEFAULT 0,
    "updated_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),
    "superseded_at"
        TIMESTAMPTZ NULL,

    PRIMARY KEY ("organization_id", "project_id", "repository_id"),
    FOREIGN KEY ("organization_id", "project_id")
        REFERENCES prj_projects ("organization_id", "id")
        ON DELETE CASCADE
);

ALTER TABLE wsp_naokifiles ENABLE ROW LEVEL SECURITY;

/**
 * wsp_naokifile_revisions
 */
CREATE TABLE wsp_naokifile_revisions (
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
    "source_kind"
        TEXT NOT NULL
        CHECK ("source_kind" IN ('DRAFT', 'AI_PROPOSAL', 'TICKET_PROPOSAL', 'REPO_BLOB')),
    "authored_content"
        BYTEA NOT NULL,
    "normalized_content"
        BYTEA NOT NULL,
    "document_hash"
        TEXT NOT NULL,
    "image_fingerprint"
        TEXT NOT NULL,
    "parent_revision_id"
        UUID NULL,
    "base_branch"
        TEXT NOT NULL,
    "base_commit_sha"
        TEXT NOT NULL,
    "author_kind"
        TEXT NOT NULL
        CHECK ("author_kind" IN ('ACCOUNT', 'AGENT', 'TICKET', 'SYSTEM')),
    "author_id"
        TEXT NULL,
    "idempotency_key"
        UUID NOT NULL,
    "proposal_state"
        TEXT NOT NULL
        CHECK ("proposal_state" IN ('NONE', 'PROPOSED', 'ACCEPTED', 'REJECTED')),
    "decided_by_account_id"
        UUID NULL
        REFERENCES idn_accounts (id)
        ON DELETE SET NULL,
    "created_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),
    "decided_at"
        TIMESTAMPTZ NULL,

    FOREIGN KEY ("organization_id", "project_id")
        REFERENCES prj_projects ("organization_id", "id")
        ON DELETE CASCADE
);

CREATE INDEX wsp_naokifile_revisions_scope_created_idx
ON wsp_naokifile_revisions ("organization_id", "project_id", "repository_id", "created_at" DESC);

CREATE UNIQUE INDEX wsp_naokifile_revisions_scope_idempotency_uidx
ON wsp_naokifile_revisions ("organization_id", "project_id", "repository_id", "idempotency_key");

ALTER TABLE wsp_naokifile_revisions ENABLE ROW LEVEL SECURITY;

/**
 * wsp_naokifile_evaluations
 */
CREATE TABLE wsp_naokifile_evaluations (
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
    "retry_of_evaluation_id"
        UUID NULL,
    "operation"
        TEXT NOT NULL
        CHECK ("operation" IN ('BUILD', 'SMOKE', 'RUN', 'BUILD_SERVE', 'AUTOMATIC')),
    "state"
        TEXT NOT NULL
        CHECK ("state" IN ('QUEUED', 'RUNNING', 'CANCEL_REQUESTED', 'AWAITING_APPROVAL', 'AWAITING_CONFIGURATION', 'READY', 'FAILED', 'UNWORKABLE', 'CANCELLED', 'STALE')),
    "phase"
        TEXT NULL
        CHECK ("phase" IS NULL OR "phase" IN ('RESOLVING', 'VALIDATING', 'BUILDING', 'VERIFYING', 'PUBLISHING', 'PREPARING_RUNTIME', 'SETUP', 'SMOKING', 'RUNNING_WORKFLOW', 'SERVING', 'FINALIZING')),
    "sequence"
        BIGINT NOT NULL
        DEFAULT 0,
    "idempotency_key"
        UUID NOT NULL,
    "document_hash"
        TEXT NOT NULL,
    "image_fingerprint"
        TEXT NOT NULL,
    "base_commit_sha"
        TEXT NOT NULL,
    "config_hash"
        TEXT NOT NULL,
    "job_id"
        UUID NULL,
    "image_build_id"
        UUID NULL,
    "environment_id"
        UUID NULL,
    "error_code"
        TEXT NULL,
    "error_summary"
        TEXT NULL,
    "log_tail"
        TEXT NULL,
    "requested_by_account_id"
        UUID NULL
        REFERENCES idn_accounts (id)
        ON DELETE SET NULL,
    "created_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),
    "started_at"
        TIMESTAMPTZ NULL,
    "finished_at"
        TIMESTAMPTZ NULL,
    "cancelled_at"
        TIMESTAMPTZ NULL,

    FOREIGN KEY ("organization_id", "project_id")
        REFERENCES prj_projects ("organization_id", "id")
        ON DELETE CASCADE
);

CREATE INDEX wsp_naokifile_evaluations_scope_created_idx
ON wsp_naokifile_evaluations ("organization_id", "project_id", "repository_id", "created_at" DESC);

CREATE INDEX wsp_naokifile_evaluations_job_idx
ON wsp_naokifile_evaluations ("job_id");

CREATE UNIQUE INDEX wsp_naokifile_evaluations_scope_idempotency_uidx
ON wsp_naokifile_evaluations ("organization_id", "project_id", "repository_id", "idempotency_key");

CREATE UNIQUE INDEX wsp_naokifile_evaluations_one_active_scope_uidx
ON wsp_naokifile_evaluations ("organization_id", "project_id", "repository_id")
WHERE "state" IN ('QUEUED', 'RUNNING', 'CANCEL_REQUESTED', 'AWAITING_APPROVAL', 'AWAITING_CONFIGURATION');

ALTER TABLE wsp_naokifile_evaluations ENABLE ROW LEVEL SECURITY;
