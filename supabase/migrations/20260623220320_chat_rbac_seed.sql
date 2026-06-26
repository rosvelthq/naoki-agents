/**
 * Seed Assistant Chat permission.
 *
 * This intentionally lives in a new additive migration instead of editing the
 * original RBAC seed: that seed may already be applied in developer and
 * deployed databases, and changing it would make fresh resets diverge from
 * incremental upgrades. The statements below are idempotent for reruns.
 */
INSERT INTO org_permissions (resource, action, description)
VALUES ('chat', 'use', 'Use Assistant Chat')
ON CONFLICT (resource, action) DO NOTHING;

INSERT INTO org_role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM org_roles r
JOIN org_permissions p ON p.resource = 'chat' AND p.action = 'use'
WHERE r.name IN ('admin', 'member')
ON CONFLICT (role_id, permission_id) DO NOTHING;
