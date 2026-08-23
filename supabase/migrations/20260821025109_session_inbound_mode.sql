-- inbound_mode removed; prefer one-shot pressure on pending rows only.
ALTER TABLE tkt_session_state DROP COLUMN IF EXISTS inbound_mode;
