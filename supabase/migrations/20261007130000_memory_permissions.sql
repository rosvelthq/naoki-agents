-- Organization memory permissions (F3): members read what Naoki learned about
-- the organization, admins curate it (edit, archive, delete, approve or reject
-- directive proposals).
--
-- org_roles are shared by every organization (one 'admin', one 'member';
-- org_members points at them), so granting the permission to the role grants
-- it to the admins and members of every existing organization as well as of
-- the ones created later. Re-running is a no-op.

/**
 * org_permissions
 */
INSERT INTO org_permissions (resource, action, description) VALUES
('memory', 'read', 'List and read organization memory notes and directive proposals'),
('memory', 'write', 'Edit, archive, restore and delete memory notes; approve or reject directive proposals')
ON CONFLICT (resource, action) DO NOTHING;

/**
 * org_role_permissions
 */
INSERT INTO org_role_permissions (role_id, permission_id)
SELECT
    admin.id,
    perm.id
FROM org_roles AS admin
INNER JOIN org_permissions AS perm
    ON perm.resource = 'memory' AND perm.action IN ('read', 'write')
WHERE admin.name = 'admin'
ON CONFLICT (role_id, permission_id) DO NOTHING;

INSERT INTO org_role_permissions (role_id, permission_id)
SELECT
    member.id,
    perm.id
FROM org_roles AS member
INNER JOIN org_permissions AS perm
    ON perm.resource = 'memory' AND perm.action = 'read'
WHERE member.name = 'member'
ON CONFLICT (role_id, permission_id) DO NOTHING;
