/**
 * Seed org-level roles
 */
INSERT INTO org_roles (name, description) VALUES
    ('admin',  'Full access to organization settings, members, and projects'),
    ('member', 'Basic organization member');

/**
 * Seed org-level permissions
 */
INSERT INTO org_permissions (resource, action, description) VALUES
    ('organization', 'read',        'Read organization details'),
    ('organization', 'update',      'Change organization name'),
    ('organization', 'delete',      'Delete the organization'),
    ('members',      'read',        'List organization members'),
    ('members',      'invite',      'Invite new members by email'),
    ('members',      'remove',      'Remove members from organization'),
    ('members',      'change_role', 'Change a member''s organization role'),
    ('projects',     'create',      'Create projects in the organization'),
    ('projects',     'delete_any',  'Delete any project in the organization'),
    ('agents',       'read',        'List and read organization agents'),
    ('agents',       'create',      'Create organization agents'),
    ('agents',       'update',      'Update organization agents'),
    ('agents',       'delete',      'Delete organization agents'),
    ('skills',       'read',        'List and read organization skills'),
    ('skills',       'create',      'Create organization skills'),
    ('skills',       'update',      'Update organization skills'),
    ('skills',       'delete',      'Delete organization skills'),
    ('directives',   'read',        'List and read organization directives'),
    ('directives',   'create',      'Create organization directives'),
    ('directives',   'update',      'Update organization directives'),
    ('directives',   'delete',      'Delete organization directives');

/**
 * Assign all org permissions to admin role
 */
INSERT INTO org_role_permissions (role_id, permission_id)
SELECT admin.id, perm.id
FROM org_roles admin
CROSS JOIN org_permissions perm
WHERE admin.name = 'admin';

/**
 * Assign organization:read to member role
 */
INSERT INTO org_role_permissions (role_id, permission_id)
SELECT member.id, perm.id
FROM org_roles member
JOIN org_permissions perm ON (
    (perm.resource = 'organization' AND perm.action = 'read')
    OR (perm.resource IN ('agents', 'skills', 'directives') AND perm.action = 'read')
)
WHERE member.name = 'member';

/**
 * Seed project-level roles
 */
INSERT INTO prj_roles (name, description) VALUES
    ('admin',  'Full access to project settings, members, and tickets'),
    ('member', 'Can create, update, and transition tickets'),
    ('viewer', 'Read-only access to the project');

/**
 * Seed project-level permissions
 */
INSERT INTO prj_permissions (resource, action, description) VALUES
    ('project',  'read',       'Read project details'),
    ('project',  'update',     'Change project name or description'),
    ('project',  'delete',     'Delete the project'),
    ('members',  'manage',     'Add, remove, or change role of project members'),
    ('tickets',  'read',       'Read tickets'),
    ('tickets',  'create',     'Create tickets'),
    ('tickets',  'update',     'Edit ticket fields'),
    ('tickets',  'delete',     'Delete tickets'),
    ('tickets',  'transition', 'Change ticket state');

/**
 * Assign all project permissions to admin role
 */
INSERT INTO prj_role_permissions (role_id, permission_id)
SELECT admin.id, perm.id
FROM prj_roles admin
CROSS JOIN prj_permissions perm
WHERE admin.name = 'admin';

/**
 * Assign ticket write + read permissions to member role
 */
INSERT INTO prj_role_permissions (role_id, permission_id)
SELECT member.id, perm.id
FROM prj_roles member
JOIN prj_permissions perm ON (perm.resource = 'tickets' AND perm.action IN ('create', 'update', 'transition'))
                         OR (perm.resource = 'project' AND perm.action = 'read')
                         OR (perm.resource = 'tickets' AND perm.action = 'read')
WHERE member.name = 'member';

/**
 * Assign read permissions to viewer role
 */
INSERT INTO prj_role_permissions (role_id, permission_id)
SELECT viewer.id, perm.id
FROM prj_roles viewer
JOIN prj_permissions perm ON perm.resource IN ('project', 'tickets') AND perm.action = 'read'
WHERE viewer.name = 'viewer';
