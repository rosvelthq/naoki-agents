/**
 * MCP server RBAC (project-scoped).
 *
 * Dedicated permission (not reused from `project`): MCP write grants the
 * agent arbitrary external capabilities (SSRF surface, prompt injection,
 * egress), so write is admin-only — more restrictive than `project`
 * update. admin = read + write; member/viewer = read.
 */
INSERT INTO prj_permissions (resource, action, description) VALUES
    ('mcp_server', 'read',  'List MCP servers and inspect metadata'),
    ('mcp_server', 'write', 'Register, update, delete MCP servers and run inspect/OAuth')
ON CONFLICT (resource, action) DO NOTHING;

INSERT INTO prj_role_permissions (role_id, permission_id)
SELECT admin.id, perm.id
FROM prj_roles AS admin
CROSS JOIN prj_permissions AS perm
WHERE admin.name = 'admin'
  AND perm.resource = 'mcp_server';

INSERT INTO prj_role_permissions (role_id, permission_id)
SELECT member.id, perm.id
FROM prj_roles AS member
INNER JOIN prj_permissions AS perm
    ON perm.resource = 'mcp_server'
    AND perm.action = 'read'
WHERE member.name = 'member';

INSERT INTO prj_role_permissions (role_id, permission_id)
SELECT viewer.id, perm.id
FROM prj_roles AS viewer
INNER JOIN prj_permissions AS perm
    ON perm.resource = 'mcp_server' AND perm.action = 'read'
WHERE viewer.name = 'viewer';
