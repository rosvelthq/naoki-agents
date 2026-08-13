DROP INDEX IF EXISTS wsp_supabase_connections_display_name_uidx;

ALTER TABLE wsp_supabase_ticket_assignments
    ADD COLUMN provisioning_requested_at timestamptz;

ALTER TABLE wsp_supabase_connections
    ADD COLUMN removed_at timestamptz;
