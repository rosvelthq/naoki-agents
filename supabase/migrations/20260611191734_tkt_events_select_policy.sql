/**
 * tkt_events: allow authenticated ticket viewers to SELECT (realtime / client reads).
 * Reuses ticket broadcast membership check.
 */
CREATE POLICY "ticket_viewer_can_select_events"
ON tkt_events
FOR SELECT
TO authenticated
USING (public.rt_can_receive_ticket_broadcast(ticket_id));
