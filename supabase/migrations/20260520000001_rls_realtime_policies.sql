-- ─── Realtime RLS policies ────────────────────────────────────────────────────
-- Enables Supabase Realtime for tkt_tickets, tkt_threads, tkt_messages.
-- All intermediate table lookups run as SECURITY DEFINER (postgres superuser)
-- so they bypass RLS on org_members, idn_accounts, prj_projects, tkt_trackers,
-- etc. — none of which have policies yet.
--
-- The backend connects as the postgres superuser and is unaffected.
-- Only the Supabase Realtime engine (anon role + user JWT) is gated here.

-- ─── REPLICA IDENTITY ─────────────────────────────────────────────────────────
-- FULL ensures change events carry the complete old AND new row, not just the PK.
-- Required for UPDATE events to be useful in realtime subscriptions.

ALTER TABLE tkt_tickets  REPLICA IDENTITY FULL;
ALTER TABLE tkt_threads  REPLICA IDENTITY FULL;
ALTER TABLE tkt_messages REPLICA IDENTITY FULL;

-- ─── Realtime publication ─────────────────────────────────────────────────────
-- supabase_realtime is the default Supabase publication.
-- Tables must be explicitly added to receive change events.

ALTER PUBLICATION supabase_realtime ADD TABLE tkt_tickets;
ALTER PUBLICATION supabase_realtime ADD TABLE tkt_threads;
ALTER PUBLICATION supabase_realtime ADD TABLE tkt_messages;

-- ─── Helper: org membership check (SECURITY DEFINER) ─────────────────────────
-- Returns TRUE when the current Supabase auth user (auth.uid()) is an active
-- member of the given organization. SECURITY DEFINER lets the function read
-- org_members and idn_accounts even though those tables have RLS enabled.

CREATE OR REPLACE FUNCTION rt_is_org_member(p_org_id UUID)
RETURNS BOOLEAN
LANGUAGE sql
SECURITY DEFINER
SET search_path = public
STABLE
AS $$
  SELECT EXISTS (
    SELECT 1
    FROM org_members om
    JOIN idn_accounts ia ON ia.id = om.account_id
    WHERE om.organization_id = p_org_id
      AND ia.rid = auth.uid()
      AND om.status = 'ACTIVE'
  )
$$;

-- ─── Helper: ticket access (SECURITY DEFINER) ─────────────────────────────────
-- Walks ticket → tracker → project → org and calls rt_is_org_member.
-- All intermediate tables are read under SECURITY DEFINER, bypassing their RLS.

CREATE OR REPLACE FUNCTION rt_can_select_ticket(p_ticket_id UUID)
RETURNS BOOLEAN
LANGUAGE sql
SECURITY DEFINER
SET search_path = public
STABLE
AS $$
  SELECT rt_is_org_member(pp.organization_id)
  FROM tkt_tickets tk
  JOIN tkt_trackers tt ON tt.id = tk.ticket_tracker_id
  JOIN prj_projects pp ON pp.id = tt.project_id
  WHERE tk.id = p_ticket_id
$$;

-- ─── Helper: thread access (SECURITY DEFINER) ─────────────────────────────────

CREATE OR REPLACE FUNCTION rt_can_select_thread(p_thread_id UUID)
RETURNS BOOLEAN
LANGUAGE sql
SECURITY DEFINER
SET search_path = public
STABLE
AS $$
  SELECT rt_is_org_member(pp.organization_id)
  FROM tkt_threads th
  JOIN tkt_tickets tk ON tk.id = th.ticket_id
  JOIN tkt_trackers tt ON tt.id = tk.ticket_tracker_id
  JOIN prj_projects pp ON pp.id = tt.project_id
  WHERE th.id = p_thread_id
$$;

-- ─── Helper: message access (SECURITY DEFINER) ────────────────────────────────

CREATE OR REPLACE FUNCTION rt_can_select_message(p_message_id UUID)
RETURNS BOOLEAN
LANGUAGE sql
SECURITY DEFINER
SET search_path = public
STABLE
AS $$
  SELECT rt_is_org_member(pp.organization_id)
  FROM tkt_messages msg
  JOIN tkt_threads th ON th.id = msg.ticket_thread_id
  JOIN tkt_tickets tk ON tk.id = th.ticket_id
  JOIN tkt_trackers tt ON tt.id = tk.ticket_tracker_id
  JOIN prj_projects pp ON pp.id = tt.project_id
  WHERE msg.id = p_message_id
$$;

-- ─── RLS SELECT policies ──────────────────────────────────────────────────────
-- INSERT / UPDATE / DELETE remain unaffected — the backend handles writes as
-- the postgres superuser and bypasses RLS entirely.

CREATE POLICY "rt_tickets_select_org_members"
ON tkt_tickets FOR SELECT
USING (rt_can_select_ticket(id));

CREATE POLICY "rt_threads_select_org_members"
ON tkt_threads FOR SELECT
USING (rt_can_select_thread(id));

CREATE POLICY "rt_messages_select_org_members"
ON tkt_messages FOR SELECT
USING (rt_can_select_message(id));
