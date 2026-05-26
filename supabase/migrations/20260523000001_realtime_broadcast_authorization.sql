  -- ─── Realtime Broadcast authorization ─────────────────────────────────────────
  -- Private-channel Broadcast RLS on realtime.messages.
  --
  -- Only the Go service (service-role key) may publish. Authenticated clients may
  -- subscribe (SELECT) to channels they are authorized to view. No client INSERT.
  --
  -- Channel naming:
  --   org:{organizationId}     → active org_members
  --   project:{projectId}      → prj_members
  --   tracker:{trackerId}      → prj_members via tracker → project  (Kanban / board views)
  --   ticket:{ticketId}        → prj_members via ticket → tracker → project  (detail views)
  --
  -- How Supabase enforces access: on subscribe with private:true, Realtime runs
  -- the SELECT policy against realtime.messages (validation query + rollback).
  -- The Go adapter publishes via the service-role key and bypasses RLS entirely.
  --
  -- References:
  --   https://supabase.com/docs/guides/realtime/authorization
  --   https://supabase.com/docs/guides/realtime/broadcast

  -- ─── Helper: resolve auth.uid() → idn_accounts.id ────────────────────────────
  -- SECURITY DEFINER so the function can read idn_accounts even if that table has
  -- RLS enabled. search_path is pinned to prevent search-path hijacking.

  CREATE OR REPLACE FUNCTION public.current_account_id()
  RETURNS uuid
  LANGUAGE sql
  STABLE
  SECURITY DEFINER
  SET search_path = public
  AS $$
    SELECT id FROM idn_accounts WHERE rid = auth.uid() LIMIT 1;
  $$;

  -- ─── Org channel: org:{uuid} ──────────────────────────────────────────────────
  -- Grant SELECT (subscribe / receive) to active org members only.

  CREATE POLICY "org_member_can_receive_broadcast"
  ON realtime.messages
  FOR SELECT
  TO authenticated
  USING (
    realtime.messages.extension = 'broadcast'
    AND split_part(realtime.topic(), ':', 1) = 'org'
    AND EXISTS (
      SELECT 1
      FROM org_members m
      WHERE m.account_id = public.current_account_id()
        AND m.organization_id = (split_part(realtime.topic(), ':', 2))::uuid
        AND m.status = 'ACTIVE'
    )
  );

  -- ─── Project channel: project:{uuid} ─────────────────────────────────────────

  CREATE POLICY "project_member_can_receive_broadcast"
  ON realtime.messages
  FOR SELECT
  TO authenticated
  USING (
    realtime.messages.extension = 'broadcast'
    AND split_part(realtime.topic(), ':', 1) = 'project'
    AND EXISTS (
      SELECT 1
      FROM prj_members pm
      WHERE pm.account_id = public.current_account_id()
        AND pm.project_id = (split_part(realtime.topic(), ':', 2))::uuid
    )
  );

  -- ─── Tracker channel: tracker:{uuid} ────────────────────────────────────────
  -- Primary channel for board / Kanban views. One subscription per tracker covers
  -- all ticket events in that board without N per-ticket subscriptions.

  CREATE POLICY "tracker_member_can_receive_broadcast"
  ON realtime.messages
  FOR SELECT
  TO authenticated
  USING (
    realtime.messages.extension = 'broadcast'
    AND split_part(realtime.topic(), ':', 1) = 'tracker'
    AND EXISTS (
      SELECT 1
      FROM tkt_trackers tr
      JOIN prj_members pm ON pm.project_id = tr.project_id
      WHERE tr.id = (split_part(realtime.topic(), ':', 2))::uuid
        AND pm.account_id = public.current_account_id()
    )
  );

  -- ─── Ticket channel: ticket:{uuid} ───────────────────────────────────────────
  -- Reserved for individual ticket detail views.
  -- Walks ticket → tracker → project → prj_members.

  CREATE POLICY "ticket_viewer_can_receive_broadcast"
  ON realtime.messages
  FOR SELECT
  TO authenticated
  USING (
    realtime.messages.extension = 'broadcast'
    AND split_part(realtime.topic(), ':', 1) = 'ticket'
    AND EXISTS (
      SELECT 1
      FROM tkt_tickets t
      JOIN tkt_trackers tr ON tr.id = t.ticket_tracker_id
      JOIN prj_members pm ON pm.project_id = tr.project_id
      WHERE t.id = (split_part(realtime.topic(), ':', 2))::uuid
        AND pm.account_id = public.current_account_id()
    )
  );

  -- ─── Block client publish ─────────────────────────────────────────────────────
  -- Deny INSERT for authenticated so no client can spoof domain events.
  -- The Go service publishes via service-role key (bypasses RLS).

  CREATE POLICY "clients_cannot_broadcast"
  ON realtime.messages
  FOR INSERT
  TO authenticated
  WITH CHECK (false);
