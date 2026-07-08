/**
 * wsp_mcp_servers
 *
 * User intent for a project-scoped MCP server: name + URL + optional
 * static headers (secret:// refs only, auto-vaulted on upsert). 100%
 * user-owned config. No `status` column — status is computed at read
 * time from config + connection. Auth is composable: static headers
 * here, OAuth (system-owned) lives in wsp_mcp_server_connections.
 */
CREATE TABLE wsp_mcp_servers (
    "organization_id"
        UUID NOT NULL,
    "id"
        UUID NOT NULL
        DEFAULT uuidv7(),
    "project_id"
        UUID NOT NULL,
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
    "headers"
        JSONB NOT NULL
        DEFAULT '{}'::jsonb,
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

ALTER TABLE wsp_mcp_servers ENABLE ROW LEVEL SECURITY;

/**
 * wsp_mcp_server_connections
 *
 * System-owned state per server (the table above is 100% user intent;
 * this one is 100% ours). Holds the in-flight OAuth handshake plus the
 * discovery cache and encrypted tokens. Tokens use pgcrypto ciphertext,
 * the same interim mechanism as the vault. Rows are droppable without
 * loss of user config (FK ON DELETE CASCADE from the server).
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
