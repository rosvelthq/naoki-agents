/**
 * Fix project broadcast authorization to allow org members.
 *
 * The previous policy only allowed prj_members, but newly created projects
 * have no members yet — the creator is an org member, not a prj_member.
 * This caused PROJECT_SETUP_FINISHED broadcasts to be silently dropped.
 */
DROP POLICY IF EXISTS "project_member_can_receive_broadcast" ON realtime.messages;

CREATE POLICY "project_member_can_receive_broadcast"
ON realtime.messages
FOR SELECT
TO authenticated
USING (
  realtime.messages.extension = 'broadcast'
  AND split_part(realtime.topic(), ':', 1) = 'project'
  AND (
    -- explicit project member
    EXISTS (
      SELECT 1
      FROM prj_members pm
      WHERE pm.account_id = public.current_account_id()
        AND pm.project_id = (split_part(realtime.topic(), ':', 2))::uuid
    )
    OR
    -- any active org member who owns the project's org
    EXISTS (
      SELECT 1
      FROM prj_projects pp
      JOIN org_members om ON om.organization_id = pp.organization_id
      WHERE pp.id = (split_part(realtime.topic(), ':', 2))::uuid
        AND om.account_id = public.current_account_id()
        AND om.status = 'ACTIVE'
    )
  )
);
