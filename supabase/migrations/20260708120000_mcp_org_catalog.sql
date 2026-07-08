/**
 * MCP org catalog
 *
 * Turns wsp_mcp_servers from a project-owned resource into an
 * organization-level catalog with two independent scope wildcards plus an
 * explicit project link table. Scope resolution is a plain OR (any true
 * applies):
 *
 *   - is_org_scoped   → usable in the assistant chat (no project needed).
 *   - is_all_projects → usable in every project (wildcard).
 *   - wsp_mcp_server_projects → explicit server↔project links (additive).
 *
 * The direct project ownership (project_id) is removed: a server no longer
 * belongs to one project. Names are now unique per organization.
 */

-- Drop the project ownership: FK, unique-per-project, and the column.
ALTER TABLE wsp_mcp_servers
    DROP CONSTRAINT IF EXISTS wsp_mcp_servers_organization_id_project_id_fkey;

ALTER TABLE wsp_mcp_servers
    DROP CONSTRAINT IF EXISTS wsp_mcp_servers_organization_id_project_id_name_key;

ALTER TABLE wsp_mcp_servers
    DROP COLUMN IF EXISTS "project_id";

-- Names are unique per organization now that servers are org-scoped.
ALTER TABLE wsp_mcp_servers
    ADD CONSTRAINT wsp_mcp_servers_organization_id_name_key
    UNIQUE ("organization_id", "name");

-- Scope wildcards (both default false: a fresh server is visible nowhere
-- until it is scoped or linked).
ALTER TABLE wsp_mcp_servers
    ADD COLUMN "is_org_scoped"
        BOOLEAN NOT NULL
        DEFAULT false;

ALTER TABLE wsp_mcp_servers
    ADD COLUMN "is_all_projects"
        BOOLEAN NOT NULL
        DEFAULT false;

-- Header secrets are org-scoped now (servers have no project), so they
-- can no longer live in the project vault. Store them as pgcrypto
-- ciphertext on the row — the same interim mechanism as the OAuth tokens
-- in wsp_mcp_server_connections. `headers` keeps the header KEYS only
-- (values masked to '') so the set is listable without decryption;
-- `headers_cipher` holds pgp_sym_encrypt(JSON {key:value}).
ALTER TABLE wsp_mcp_servers
    ADD COLUMN "headers_cipher"
        BYTEA NULL;

/**
 * wsp_mcp_server_projects
 *
 * Explicit N:N links between a project and an MCP server. A link grants
 * the project access to the server regardless of is_all_projects (OR
 * logic). Rows cascade away with either side.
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
 * MCP server RBAC (organization-scoped).
 *
 * The catalog is org-level now, so CRUD/inspect/OAuth check an org
 * permission. Same shape as the project one: write is admin-only (it
 * grants the agent arbitrary external capabilities); member/viewer read.
 * The project-scoped `mcp_server` permission remains for link/unlink.
 */
INSERT INTO org_permissions (resource, action, description) VALUES
    ('mcp_server', 'read',  'List MCP servers and inspect metadata'),
    ('mcp_server', 'write', 'Register, update, delete MCP servers and run inspect/OAuth')
ON CONFLICT (resource, action) DO NOTHING;

INSERT INTO org_role_permissions (role_id, permission_id)
SELECT admin.id, perm.id
FROM org_roles AS admin
CROSS JOIN org_permissions AS perm
WHERE admin.name = 'admin'
  AND perm.resource = 'mcp_server';

INSERT INTO org_role_permissions (role_id, permission_id)
SELECT member.id, perm.id
FROM org_roles AS member
INNER JOIN org_permissions AS perm
    ON perm.resource = 'mcp_server' AND perm.action = 'read'
WHERE member.name = 'member';

INSERT INTO org_role_permissions (role_id, permission_id)
SELECT viewer.id, perm.id
FROM org_roles AS viewer
INNER JOIN org_permissions AS perm
    ON perm.resource = 'mcp_server' AND perm.action = 'read'
WHERE viewer.name = 'viewer';
