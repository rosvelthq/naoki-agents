-- Pins created from a preview service are scoped to that service. Existing
-- rows remain NULL and are visible from every endpoint for compatibility.

ALTER TABLE tkt_comment_pins
    ADD COLUMN "endpoint" TEXT NULL;
