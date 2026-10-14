ALTER TABLE orc_environments
    ADD COLUMN app_status TEXT NULL
        CHECK (app_status IN ('starting', 'ready', 'error')),
    ADD COLUMN app_error TEXT NULL;

UPDATE orc_environments
SET app_status = 'ready'
WHERE status = 'RUNNING';

COMMENT ON COLUMN orc_environments.app_status IS
    'Application lifecycle inside a running environment; infrastructure lifecycle remains in status.';

COMMENT ON COLUMN orc_environments.app_error IS
    'Redacted application boot failure detail; NULL when the app has no current error.';

COMMENT ON COLUMN orc_environments.phase IS
    'Current application boot step; NULL when no boot or retry is in flight.';
