CREATE TABLE wsp_vault_secrets (
    organization_id UUID NOT NULL REFERENCES org_organizations (id) ON DELETE CASCADE,
    id UUID NOT NULL DEFAULT uuidv7(),
    project_id UUID NULL,
    owner_kind TEXT NOT NULL CHECK (owner_kind IN (
        'project_variable', 'supabase_connection', 'supabase_oauth_state'
    )),
    owner_id UUID NOT NULL,
    purpose TEXT NOT NULL CHECK (purpose IN (
        'runtime_value', 'reference_template', 'access_token', 'refresh_token',
        'pkce_verifier'
    )),
    ciphertext BYTEA NOT NULL,
    key_id TEXT NOT NULL CHECK (key_id <> ''),
    expires_at TIMESTAMPTZ NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    rotated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (organization_id, id),
    UNIQUE (organization_id, owner_kind, owner_id, purpose),
    FOREIGN KEY (organization_id, project_id)
        REFERENCES prj_projects (organization_id, id) ON DELETE CASCADE
);

ALTER TABLE wsp_vault_secrets ENABLE ROW LEVEL SECURITY;

ALTER TABLE wsp_variables
    ADD COLUMN source_kind TEXT NOT NULL DEFAULT 'literal'
        CHECK (source_kind IN ('literal', 'vault_secret', 'integration_template')),
    ADD COLUMN vault_secret_id UUID NULL;

UPDATE wsp_variables
SET source_kind = CASE WHEN sensitive THEN 'vault_secret' ELSE 'literal' END;

-- Move existing ciphertext into the central Vault without ever decrypting it.
-- owner_id is the stable variable UUID, so the slot only retains a typed ref.
INSERT INTO wsp_vault_secrets (
    organization_id, project_id, owner_kind, owner_id, purpose,
    ciphertext, key_id, created_at, rotated_at
)
SELECT organization_id, project_id, 'project_variable', id, 'runtime_value',
       ciphertext, key_id, created_at, updated_at
FROM wsp_variables
WHERE sensitive = true;

-- Old shape requires reference+ciphertext+key_id for sensitive rows. Drop it
-- before clearing those columns and pointing at wsp_vault_secrets.
ALTER TABLE wsp_variables
    DROP CONSTRAINT wsp_variables_store_shape_check;

UPDATE wsp_variables v
SET vault_secret_id = s.id,
    reference = NULL,
    ciphertext = NULL,
    key_id = NULL
FROM wsp_vault_secrets s
WHERE s.organization_id = v.organization_id
  AND s.owner_kind = 'project_variable'
  AND s.owner_id = v.id
  AND s.purpose = 'runtime_value'
  AND v.sensitive = true;

ALTER TABLE wsp_variables
    ADD CONSTRAINT wsp_variables_project_id_id_unique
        UNIQUE (organization_id, project_id, id),
    ADD CONSTRAINT wsp_variables_vault_secret_fk
        FOREIGN KEY (organization_id, vault_secret_id)
        REFERENCES wsp_vault_secrets (organization_id, id),
    ADD CONSTRAINT wsp_variables_vault_store_shape_check CHECK (
        (
            sensitive = false
            AND value IS NOT NULL
            AND vault_secret_id IS NULL
            AND reference IS NULL
            AND ciphertext IS NULL
            AND key_id IS NULL
        )
        OR
        (
            sensitive = true
            AND value IS NULL
            AND vault_secret_id IS NOT NULL
            AND reference IS NULL
            AND ciphertext IS NULL
            AND key_id IS NULL
        )
    );

CREATE TABLE wsp_integration_resources (
    organization_id UUID NOT NULL,
    id UUID NOT NULL DEFAULT uuidv7(),
    project_id UUID NOT NULL,
    provider TEXT NOT NULL CHECK (provider IN ('supabase')),
    slug TEXT NOT NULL CHECK (slug ~ '^[a-z0-9]+(?:-[a-z0-9]+)*$'),
    enabled BOOLEAN NOT NULL DEFAULT true,
    created_by_account_id UUID NOT NULL REFERENCES idn_accounts (id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (organization_id, id),
    UNIQUE (organization_id, project_id, slug),
    UNIQUE (organization_id, project_id, id),
    FOREIGN KEY (organization_id, project_id)
        REFERENCES prj_projects (organization_id, id) ON DELETE CASCADE
);

ALTER TABLE wsp_integration_resources ENABLE ROW LEVEL SECURITY;

CREATE TABLE wsp_variable_integration_references (
    organization_id UUID NOT NULL,
    id UUID NOT NULL DEFAULT uuidv7(),
    project_id UUID NOT NULL,
    variable_id UUID NOT NULL,
    ordinal INTEGER NOT NULL CHECK (ordinal >= 0),
    integration_resource_id UUID NOT NULL,
    output_key TEXT NOT NULL CHECK (output_key ~ '^[a-z0-9]+(?:-[a-z0-9]+)*$'),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (organization_id, id),
    UNIQUE (organization_id, variable_id, ordinal),
    FOREIGN KEY (organization_id, project_id, variable_id)
        REFERENCES wsp_variables (organization_id, project_id, id) ON DELETE CASCADE,
    FOREIGN KEY (organization_id, project_id, integration_resource_id)
        REFERENCES wsp_integration_resources (organization_id, project_id, id) ON DELETE RESTRICT
);

CREATE INDEX wsp_variable_integration_references_resource_idx
    ON wsp_variable_integration_references (organization_id, project_id, integration_resource_id);

ALTER TABLE wsp_variable_integration_references ENABLE ROW LEVEL SECURITY;

CREATE TABLE wsp_supabase_connections (
    organization_id UUID NOT NULL REFERENCES org_organizations (id) ON DELETE CASCADE,
    id UUID NOT NULL DEFAULT uuidv7(),
    display_name TEXT NOT NULL CHECK (btrim(display_name) <> ''),
    configured_by_account_id UUID NOT NULL REFERENCES idn_accounts (id),
    remote_principal_rid TEXT NULL,
    remote_principal_display TEXT NULL,
    granted_scopes TEXT[] NOT NULL DEFAULT '{}',
    access_token_secret_id UUID NULL,
    refresh_token_secret_id UUID NULL,
    access_expires_at TIMESTAMPTZ NULL,
    revoked_at TIMESTAMPTZ NULL,
    disconnected_at TIMESTAMPTZ NULL,
    last_checked_at TIMESTAMPTZ NULL,
    last_error_code TEXT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (organization_id, id),
    UNIQUE (organization_id, id),
    FOREIGN KEY (organization_id, access_token_secret_id)
        REFERENCES wsp_vault_secrets (organization_id, id),
    FOREIGN KEY (organization_id, refresh_token_secret_id)
        REFERENCES wsp_vault_secrets (organization_id, id),
    CONSTRAINT wsp_supabase_connections_active_token_check CHECK (
        disconnected_at IS NOT NULL OR revoked_at IS NOT NULL OR access_token_secret_id IS NOT NULL
    )
);

CREATE UNIQUE INDEX wsp_supabase_connections_display_name_uidx
    ON wsp_supabase_connections (organization_id, lower(display_name));

ALTER TABLE wsp_supabase_connections ENABLE ROW LEVEL SECURITY;

CREATE TABLE wsp_supabase_oauth_states (
    organization_id UUID NOT NULL REFERENCES org_organizations (id) ON DELETE CASCADE,
    id UUID NOT NULL DEFAULT uuidv7(),
    account_id UUID NOT NULL REFERENCES idn_accounts (id),
    connection_id UUID NULL,
    intent TEXT NOT NULL CHECK (intent IN ('create_connection', 'reconnect')),
    display_name TEXT NULL,
    state_hash BYTEA NOT NULL UNIQUE,
    code_verifier_secret_id UUID NULL,
    return_path TEXT NOT NULL DEFAULT '/settings/integrations',
    expires_at TIMESTAMPTZ NOT NULL,
    consumed_at TIMESTAMPTZ NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (organization_id, id),
    FOREIGN KEY (organization_id, connection_id)
        REFERENCES wsp_supabase_connections (organization_id, id),
    FOREIGN KEY (organization_id, code_verifier_secret_id)
        REFERENCES wsp_vault_secrets (organization_id, id),
    CONSTRAINT wsp_supabase_oauth_states_verifier_lifecycle_check CHECK (
        (consumed_at IS NULL AND code_verifier_secret_id IS NOT NULL)
        OR (consumed_at IS NOT NULL AND code_verifier_secret_id IS NULL)
    )
);

ALTER TABLE wsp_supabase_oauth_states ENABLE ROW LEVEL SECURITY;

CREATE TABLE wsp_supabase_project_links (
    organization_id UUID NOT NULL,
    id UUID NOT NULL DEFAULT uuidv7(),
    project_id UUID NOT NULL,
    integration_resource_id UUID NOT NULL,
    connection_id UUID NOT NULL,
    remote_organization_rid TEXT NOT NULL,
    remote_organization_name TEXT NOT NULL DEFAULT '',
    remote_project_rid TEXT NOT NULL,
    remote_project_name TEXT NOT NULL DEFAULT '',
    created_by_account_id UUID NOT NULL REFERENCES idn_accounts (id),
    last_verified_at TIMESTAMPTZ NULL,
    last_error_code TEXT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (organization_id, id),
    UNIQUE (organization_id, integration_resource_id),
    UNIQUE (organization_id, project_id, remote_project_rid),
    UNIQUE (organization_id, project_id, id),
    FOREIGN KEY (organization_id, project_id, integration_resource_id)
        REFERENCES wsp_integration_resources (organization_id, project_id, id) ON DELETE CASCADE,
    FOREIGN KEY (organization_id, connection_id)
        REFERENCES wsp_supabase_connections (organization_id, id)
);

ALTER TABLE wsp_supabase_project_links ENABLE ROW LEVEL SECURITY;

CREATE TABLE wsp_supabase_ticket_assignments (
    organization_id UUID NOT NULL,
    id UUID NOT NULL DEFAULT uuidv7(),
    project_id UUID NOT NULL,
    integration_resource_id UUID NOT NULL,
    project_link_id UUID NOT NULL,
    ticket_id UUID NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN (
        'pending', 'provisioning', 'ready', 'failed', 'cleanup_pending', 'deleted'
    )),
    environment_rid TEXT NULL,
    branch_rid TEXT NULL,
    branch_name TEXT NULL,
    last_error_code TEXT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    ready_at TIMESTAMPTZ NULL,
    PRIMARY KEY (organization_id, id),
    UNIQUE (organization_id, integration_resource_id, ticket_id),
    FOREIGN KEY (organization_id, project_id, integration_resource_id)
        REFERENCES wsp_integration_resources (organization_id, project_id, id),
    FOREIGN KEY (organization_id, project_id, project_link_id)
        REFERENCES wsp_supabase_project_links (organization_id, project_id, id),
    CONSTRAINT wsp_supabase_ticket_assignments_ready_check CHECK (
        status <> 'ready' OR
        (environment_rid IS NOT NULL AND branch_rid IS NOT NULL AND branch_name IS NOT NULL)
    )
);

CREATE UNIQUE INDEX wsp_supabase_ticket_assignments_branch_uidx
    ON wsp_supabase_ticket_assignments (organization_id, project_link_id, branch_rid)
    WHERE branch_rid IS NOT NULL;

ALTER TABLE wsp_supabase_ticket_assignments ENABLE ROW LEVEL SECURITY;

CREATE TABLE wsp_supabase_operations (
    organization_id UUID NOT NULL REFERENCES org_organizations (id) ON DELETE CASCADE,
    id UUID NOT NULL DEFAULT uuidv7(),
    project_id UUID NULL,
    operation_kind TEXT NOT NULL CHECK (operation_kind IN (
        'create_project', 'create_branch', 'delete_branch', 'reconcile_branch'
    )),
    resource_id UUID NULL,
    project_link_id UUID NULL,
    ticket_assignment_id UUID NULL,
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN (
        'pending', 'running', 'succeeded', 'failed'
    )),
    idempotency_key TEXT NOT NULL,
    remote_rid TEXT NULL,
    last_error_code TEXT NULL,
    attempt_count INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    finished_at TIMESTAMPTZ NULL,
    PRIMARY KEY (organization_id, id),
    UNIQUE (organization_id, idempotency_key),
    FOREIGN KEY (organization_id, project_id)
        REFERENCES prj_projects (organization_id, id),
    FOREIGN KEY (organization_id, project_id, resource_id)
        REFERENCES wsp_integration_resources (organization_id, project_id, id),
    FOREIGN KEY (organization_id, project_id, project_link_id)
        REFERENCES wsp_supabase_project_links (organization_id, project_id, id),
    FOREIGN KEY (organization_id, ticket_assignment_id)
        REFERENCES wsp_supabase_ticket_assignments (organization_id, id)
);

ALTER TABLE wsp_supabase_operations ENABLE ROW LEVEL SECURITY;
