/**
 * Fix project broadcast authorization to allow org members.
 *
 * The previous policy only allowed prj_members, but newly created projects
 * have no members yet — the creator is an org member, not a prj_member.
 *
 * Inline EXISTS clauses fail because prj_projects/org_members have their own
 * RLS that blocks the authenticated role. Use SECURITY DEFINER like the
 * ticket/tracker policies do.
 */
DROP POLICY IF EXISTS "project_member_can_receive_broadcast" ON realtime.messages;

CREATE OR REPLACE FUNCTION public.rt_can_receive_project_broadcast(p_project_id UUID)
RETURNS BOOLEAN
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = public
AS $$
  SELECT EXISTS (
    SELECT 1 FROM prj_members pm
    WHERE pm.project_id = p_project_id
      AND pm.account_id = public.current_account_id()
  )
  OR EXISTS (
    SELECT 1 FROM prj_projects pp
    JOIN org_members om ON om.organization_id = pp.organization_id
    WHERE pp.id = p_project_id
      AND om.account_id = public.current_account_id()
      AND om.status = 'ACTIVE'
  );
$$;

CREATE POLICY "project_member_can_receive_broadcast"
ON realtime.messages
FOR SELECT
TO authenticated
USING (
  realtime.messages.extension = 'broadcast'
  AND split_part(realtime.topic(), ':', 1) = 'project'
  AND public.rt_can_receive_project_broadcast(
    (split_part(realtime.topic(), ':', 2))::uuid
  )
);
