/**
 * Ticket active boot prefs for unified variables resolve (Q15 / Q18).
 * Kept in a Tickets-module migration (not workspace) per one-migration-per-module.
 */
ALTER TABLE tkt_tickets
    ADD COLUMN "active_value_target"
        TEXT NOT NULL
        DEFAULT 'development',
    ADD COLUMN "active_run_mode"
        TEXT NOT NULL
        DEFAULT 'run';

ALTER TABLE tkt_tickets
    ADD CONSTRAINT tkt_tickets_active_value_target_check
        CHECK ("active_value_target" IN ('development', 'preview', 'production')),
    ADD CONSTRAINT tkt_tickets_active_run_mode_check
        CHECK ("active_run_mode" IN ('run', 'build_start'));
