-- Rename tkt_tickets.complexity → effort and migrate tier values (E-192-01 Stage 1).

ALTER TABLE tkt_tickets
    DROP CONSTRAINT IF EXISTS tkt_tickets_complexity_check;

ALTER TABLE tkt_tickets
    RENAME COLUMN complexity TO effort;

UPDATE tkt_tickets
SET effort = CASE effort
    WHEN 'SIMPLE' THEN 'LIGHT'
    WHEN 'STANDARD' THEN 'MODERATE'
    WHEN 'COMPLEX' THEN 'HEAVY'
    ELSE effort
END
WHERE effort IS NOT NULL;

ALTER TABLE tkt_tickets
    ADD CONSTRAINT tkt_tickets_effort_check CHECK (
        effort IS NULL OR effort IN ('LIGHT', 'MODERATE', 'HEAVY')
    );
