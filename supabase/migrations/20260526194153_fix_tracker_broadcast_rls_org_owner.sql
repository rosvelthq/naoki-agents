-- Align tracker broadcast SELECT with Go PermissionEnforcer.CanInProject:
-- org owners may read project tickets without a prj_members row; prj_members still apply.
-- Uses auth.uid() via idn_accounts.rid (same pattern as rt_is_org_member).

CREATE OR REPLACE FUNCTION public.rt_can_receive_tracker_broadcast(p_tracker_id UUID)
RETURNS BOOLEAN
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = public
AS $$
  SELECT EXISTS (
    SELECT 1
    FROM tkt_trackers tr
    JOIN prj_projects pp ON pp.id = tr.project_id
    JOIN org_members om ON om.organization_id = pp.organization_id
    JOIN idn_accounts ia ON ia.id = om.account_id
    WHERE tr.id = p_tracker_id
      AND ia.rid = auth.uid()
      AND om.status = 'ACTIVE'
      AND om.is_organization_owner = true
  )
  OR EXISTS (
    SELECT 1
    FROM tkt_trackers tr
    JOIN prj_members pm ON pm.project_id = tr.project_id
    JOIN idn_accounts ia ON ia.id = pm.account_id
    WHERE tr.id = p_tracker_id
      AND ia.rid = auth.uid()
  );
$$;

DROP POLICY IF EXISTS "tracker_member_can_receive_broadcast" ON realtime.messages;

CREATE POLICY "tracker_member_can_receive_broadcast"
ON realtime.messages
FOR SELECT
TO authenticated
USING (
  realtime.messages.extension = 'broadcast'
  AND split_part(realtime.topic(), ':', 1) = 'tracker'
  AND public.rt_can_receive_tracker_broadcast(
    (split_part(realtime.topic(), ':', 2))::uuid
  )
);
