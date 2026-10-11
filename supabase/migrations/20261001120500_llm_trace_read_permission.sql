/**
 * Permission for reading LLM exchange traces.
 *
 * A trace carries the assembled system prompt and the raw model answer, which is
 * the most sensitive material the agent loop handles. Reading one is an operator
 * action, not a product feature, so it gets its own permission rather than
 * riding on chat:use — a member who can hold a conversation must not thereby be
 * able to read the prompt the agent ran under.
 *
 * Granted to admin only, and explicitly: the reference migration gave admin
 * every permission with a CROSS JOIN at that point in time, which does not
 * reach a permission created afterwards.
 */

INSERT INTO org_permissions (resource, action, description) VALUES
('llm_trace', 'read', 'Read the LLM exchange traces of a thread')
ON CONFLICT (resource, action) DO NOTHING;

INSERT INTO org_role_permissions (role_id, permission_id)
SELECT
    admin.id,
    perm.id
FROM org_roles AS admin
INNER JOIN org_permissions AS perm
    ON perm.resource = 'llm_trace' AND perm.action = 'read'
WHERE admin.name = 'admin'
ON CONFLICT DO NOTHING;
