-- Persist the typed context captured from the picked preview element.
ALTER TABLE tkt_comment_pins
    ADD COLUMN "context" JSONB NULL;
