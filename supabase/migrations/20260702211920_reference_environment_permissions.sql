/**
 * Environment RBAC (project-scoped).
 */
INSERT INTO prj_permissions (resource, action, description) VALUES
    ('environment', 'create', 'Create and reboot environments'),
    ('environment', 'read',   'View and access environments'),
    ('environment', 'delete', 'Destroy environments')
ON CONFLICT (resource, action) DO NOTHING;

INSERT INTO prj_role_permissions (role_id, permission_id)
SELECT admin.id, perm.id
FROM prj_roles AS admin
CROSS JOIN prj_permissions AS perm
WHERE admin.name = 'admin'
  AND perm.resource = 'environment';

INSERT INTO prj_role_permissions (role_id, permission_id)
SELECT member.id, perm.id
FROM prj_roles AS member
INNER JOIN prj_permissions AS perm
    ON perm.resource = 'environment'
    AND perm.action IN ('create', 'read')
WHERE member.name = 'member';

INSERT INTO prj_role_permissions (role_id, permission_id)
SELECT viewer.id, perm.id
FROM prj_roles AS viewer
INNER JOIN prj_permissions AS perm
    ON perm.resource = 'environment' AND perm.action = 'read'
WHERE viewer.name = 'viewer';
