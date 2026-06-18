-- orc_jobs: worker liveness for container reaper (multi-replica safe).
ALTER TABLE orc_jobs
    ADD COLUMN last_activity_at TIMESTAMPTZ;

UPDATE orc_jobs
SET last_activity_at = updated_at
WHERE status = 'RUNNING'
  AND last_activity_at IS NULL;
