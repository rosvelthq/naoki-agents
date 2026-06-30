/**
 * current_account_id
 */
CREATE OR REPLACE FUNCTION public.current_account_id()
RETURNS uuid
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = public
AS $$
  SELECT id FROM idn_accounts WHERE rid = auth.uid() LIMIT 1;
$$;

/**
 * rt_can_receive_project_broadcast
 */
CREATE OR REPLACE FUNCTION public.rt_can_receive_project_broadcast(
    p_project_id uuid
)
RETURNS boolean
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

/**
 * rt_can_receive_tracker_broadcast
 */
CREATE OR REPLACE FUNCTION public.rt_can_receive_tracker_broadcast(
    p_tracker_id uuid
)
RETURNS boolean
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

/**
 * rt_can_receive_ticket_broadcast
 */
CREATE OR REPLACE FUNCTION public.rt_can_receive_ticket_broadcast(
    p_ticket_id uuid
)
RETURNS boolean
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = public
AS $$
  SELECT EXISTS (
    SELECT 1
    FROM tkt_tickets t
    JOIN tkt_trackers tr ON tr.id = t.ticket_tracker_id
    JOIN prj_projects pp ON pp.id = tr.project_id
    JOIN org_members om ON om.organization_id = pp.organization_id
    JOIN idn_accounts ia ON ia.id = om.account_id
    WHERE t.id = p_ticket_id
      AND ia.rid = auth.uid()
      AND om.status = 'ACTIVE'
      AND om.is_organization_owner = true
  )
  OR EXISTS (
    SELECT 1
    FROM tkt_tickets t
    JOIN tkt_trackers tr ON tr.id = t.ticket_tracker_id
    JOIN prj_members pm ON pm.project_id = tr.project_id
    JOIN idn_accounts ia ON ia.id = pm.account_id
    WHERE t.id = p_ticket_id
      AND ia.rid = auth.uid()
  );
$$;

/**
 * org_member_can_receive_broadcast
 */
CREATE POLICY org_member_can_receive_broadcast
ON realtime.messages
FOR SELECT
TO authenticated
USING (
    realtime.messages.extension = 'broadcast'
    AND split_part(realtime.topic(), ':', 1) = 'org'
    AND EXISTS (
        SELECT 1
        FROM org_members AS m
        WHERE
            m.account_id = public.current_account_id()
            AND m.organization_id = (split_part(realtime.topic(), ':', 2))::uuid
            AND m.status = 'ACTIVE'
    )
);

/**
 * project_member_can_receive_broadcast
 */
CREATE POLICY project_member_can_receive_broadcast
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

/**
 * tracker_member_can_receive_broadcast
 */
CREATE POLICY tracker_member_can_receive_broadcast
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

/**
 * ticket_viewer_can_receive_broadcast
 */
CREATE POLICY ticket_viewer_can_receive_broadcast
ON realtime.messages
FOR SELECT
TO authenticated
USING (
    realtime.messages.extension = 'broadcast'
    AND split_part(realtime.topic(), ':', 1) = 'ticket'
    AND public.rt_can_receive_ticket_broadcast(
        (split_part(realtime.topic(), ':', 2))::uuid
    )
);

/**
 * ticket_viewer_can_select_events
 */
CREATE POLICY ticket_viewer_can_select_events
ON tkt_events
FOR SELECT
TO authenticated
USING (public.rt_can_receive_ticket_broadcast(ticket_id));

/**
 * clients_cannot_broadcast
 */
CREATE POLICY clients_cannot_broadcast
ON realtime.messages
FOR INSERT
TO authenticated
WITH CHECK (false);
