-- A claim of an orc_jobs row is a lease: lease_id is the id of the claim's
-- RUNNING orc_job_logs row, set when the row is claimed. The writes that
-- close a claim (complete, fail, snooze) only apply while the row still
-- holds their lease, so a worker that lost its claim cannot close the next
-- attempt or its log.
ALTER TABLE orc_jobs ADD COLUMN lease_id UUID NULL;

COMMENT ON COLUMN orc_jobs.lease_id IS
    'Claim currently holding (or last holding) the row: the id of that claim''s RUNNING orc_job_logs row.';

-- Rows already RUNNING take the lease of their newest RUNNING log, so the
-- workers that hold them can still close them after the deploy.
UPDATE orc_jobs AS j
SET lease_id = l.id
FROM (
    SELECT DISTINCT ON (job_id) job_id, id
    FROM orc_job_logs
    WHERE status = 'RUNNING'
    ORDER BY job_id, started_at DESC, id DESC
) AS l
WHERE l.job_id = j.id
  AND j.status = 'RUNNING';

-- lock_key is mutual exclusion: at most one RUNNING row per key. Until now
-- it was only a NOT EXISTS over RUNNING logs, which two concurrent claims
-- pass together. This fails if two rows already run under one key; that is
-- the bug, and it must be looked at rather than hidden.
CREATE UNIQUE INDEX orc_jobs_one_running_per_lock_key_idx
    ON orc_jobs (lock_key)
    WHERE status = 'RUNNING' AND lock_key IS NOT NULL;

-- Capped claims count RUNNING rows per kind and organization.
CREATE INDEX orc_jobs_running_kind_org_idx
    ON orc_jobs (kind, organization_id)
    WHERE status = 'RUNNING';
