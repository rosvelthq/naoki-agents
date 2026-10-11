/**
 * org_roles
 */
INSERT INTO org_roles (name, description) VALUES
('admin', 'Full access to organization settings, members, and projects'),
('member', 'Basic organization member');

/**
 * org_permissions
 */
INSERT INTO org_permissions (resource, action, description) VALUES
('organization', 'read', 'Read organization details'),
('organization', 'update', 'Change organization name'),
('organization', 'delete', 'Delete the organization'),
('members', 'read', 'List organization members'),
('members', 'invite', 'Invite new members by email'),
('members', 'remove', 'Remove members from organization'),
('members', 'change_role', 'Change a member''s organization role'),
('projects', 'create', 'Create projects in the organization'),
('projects', 'delete_any', 'Delete any project in the organization'),
('agents', 'read', 'List and read organization agents'),
('agents', 'create', 'Create organization agents'),
('agents', 'update', 'Update organization agents'),
('agents', 'delete', 'Delete organization agents'),
('skills', 'read', 'List and read organization skills'),
('skills', 'create', 'Create organization skills'),
('skills', 'update', 'Update organization skills'),
('skills', 'delete', 'Delete organization skills'),
('directives', 'read', 'List and read organization directives'),
('directives', 'create', 'Create organization directives'),
('directives', 'update', 'Update organization directives'),
('directives', 'delete', 'Delete organization directives'),
('chat', 'use', 'Use Assistant Chat'),
('session', 'create', 'Start interactive workspace sessions'),
('session', 'use', 'Use interactive workspace sessions'),
('agentic', 'use', 'Mention agents in ticket threads to run agentic turns'),
('mcp_server', 'read', 'List MCP servers and inspect metadata'),
('mcp_server', 'write', 'Register, update, delete MCP servers and run inspect/OAuth');

/**
 * org_role_permissions
 */
INSERT INTO org_role_permissions (role_id, permission_id)
SELECT
    admin.id,
    perm.id
FROM org_roles AS admin
CROSS JOIN org_permissions AS perm
WHERE admin.name = 'admin';

INSERT INTO org_role_permissions (role_id, permission_id)
SELECT
    member.id,
    perm.id
FROM org_roles AS member
INNER JOIN org_permissions AS perm
    ON (
        (perm.resource = 'organization' AND perm.action = 'read')
        OR (
            perm.resource IN ('agents', 'skills', 'directives')
            AND perm.action = 'read'
        )
        OR (perm.resource = 'chat' AND perm.action = 'use')
        OR (perm.resource = 'session' AND perm.action IN ('create', 'use'))
        OR (perm.resource = 'agentic' AND perm.action = 'use')
        OR (perm.resource = 'mcp_server' AND perm.action = 'read')
    )
WHERE member.name = 'member';

/**
 * prj_roles
 */
INSERT INTO prj_roles (name, description) VALUES
('admin', 'Full access to project settings, members, and tickets'),
('member', 'Can create, update, and transition tickets'),
('viewer', 'Read-only access to the project');

/**
 * prj_permissions
 */
INSERT INTO prj_permissions (resource, action, description) VALUES
('project', 'read', 'Read project details'),
('project', 'update', 'Change project name or description'),
('project', 'delete', 'Delete the project'),
('members', 'manage', 'Add, remove, or change role of project members'),
('tickets', 'read', 'Read tickets'),
('tickets', 'create', 'Create tickets'),
('tickets', 'update', 'Edit ticket fields'),
('tickets', 'delete', 'Delete tickets'),
('tickets', 'transition', 'Change ticket state'),
('session', 'create', 'Start interactive workspace sessions'),
('session', 'use', 'Use interactive workspace sessions'),
('environment', 'create', 'Create and reboot environments'),
('environment', 'read', 'View and access environments'),
('environment', 'delete', 'Destroy environments'),
('mcp_server', 'read', 'List MCP servers and inspect metadata'),
('mcp_server', 'write', 'Register, update, delete MCP servers and run inspect/OAuth'),
('naokifile', 'read', 'Read NAOKIFILE heads, revisions, and evaluations'),
('naokifile', 'write', 'Create, update, and discard NAOKIFILE drafts'),
('naokifile', 'evaluate', 'Request and retry NAOKIFILE evaluations'),
('naokifile', 'chat', 'Use NAOKIFILE threads'),
('naokifile', 'promote', 'Promote an accepted NAOKIFILE revision');

/**
 * prj_role_permissions
 */
INSERT INTO prj_role_permissions (role_id, permission_id)
SELECT
    admin.id,
    perm.id
FROM prj_roles AS admin
CROSS JOIN prj_permissions AS perm
WHERE admin.name = 'admin';

INSERT INTO prj_role_permissions (role_id, permission_id)
SELECT
    member.id,
    perm.id
FROM prj_roles AS member
INNER JOIN prj_permissions AS perm
    ON
        (
            perm.resource = 'tickets'
            AND perm.action IN ('create', 'update', 'transition')
        )
        OR (perm.resource = 'project' AND perm.action = 'read')
        OR (perm.resource = 'tickets' AND perm.action = 'read')
        OR (perm.resource = 'session' AND perm.action IN ('create', 'use'))
        OR (perm.resource = 'environment' AND perm.action IN ('create', 'read'))
        OR (perm.resource = 'mcp_server' AND perm.action = 'read')
        OR (
            perm.resource = 'naokifile'
            AND perm.action IN ('read', 'write', 'evaluate', 'chat')
        )
WHERE member.name = 'member';

INSERT INTO prj_role_permissions (role_id, permission_id)
SELECT
    viewer.id,
    perm.id
FROM prj_roles AS viewer
INNER JOIN
    prj_permissions AS perm
    ON perm.resource IN ('project', 'tickets', 'environment', 'mcp_server', 'naokifile')
    AND perm.action = 'read'
WHERE viewer.name = 'viewer';
