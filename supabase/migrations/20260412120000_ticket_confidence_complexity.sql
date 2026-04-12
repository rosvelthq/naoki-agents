-- Optional ML / planning metadata on tickets.
ALTER TABLE tickets
    ADD COLUMN confidence INTEGER NULL
        CHECK (confidence IS NULL OR (confidence >= 0 AND confidence <= 100));

ALTER TABLE tickets
    ADD COLUMN complexity TEXT NULL
        CHECK (
            complexity IS NULL
            OR complexity IN ('TRIVIAL', 'SMALL', 'MEDIUM', 'LARGE', 'XLARGE')
        );
