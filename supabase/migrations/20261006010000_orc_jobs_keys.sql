-- keys are the handles an enqueuer declares for a job ("ticket:<id>",
-- "project:<id>", "repo:<id>"). The queue finds jobs by them (keys && $1)
-- and never reads the payload or joins to the tables the ids belong to.
ALTER TABLE orc_jobs ADD COLUMN keys TEXT[] NOT NULL DEFAULT '{}';

COMMENT ON COLUMN orc_jobs.keys IS
    'Handles the enqueuer declared for the job, e.g. ticket:<id>, project:<id>, repo:<id>. Looked up with the && operator.';

CREATE INDEX orc_jobs_keys_gin_idx ON orc_jobs USING gin (keys);

-- Rows still open take their keys from the payload fields the enqueuers use
-- today, so cancelling and listing keep finding them after the deploy. Closed
-- rows keep the empty default: nothing looks up finished work by key.
UPDATE orc_jobs AS j
SET keys = COALESCE((
    SELECT array_agg(DISTINCT k ORDER BY k)
    FROM (
        SELECT 'ticket:' || (j.payload ->> 'ticket_id') AS k
        WHERE jsonb_typeof(j.payload -> 'ticket_id') = 'string'
        UNION ALL
        SELECT 'ticket:' || t
        FROM jsonb_array_elements_text(
            CASE WHEN jsonb_typeof(j.payload -> 'tickets') = 'array'
                 THEN j.payload -> 'tickets' ELSE '[]'::jsonb END
        ) AS t
        UNION ALL
        SELECT 'project:' || (j.payload ->> 'project_id')
        WHERE jsonb_typeof(j.payload -> 'project_id') = 'string'
        UNION ALL
        SELECT 'repo:' || (j.payload ->> 'repository_id')
        WHERE jsonb_typeof(j.payload -> 'repository_id') = 'string'
    ) AS derived
), '{}')
WHERE j.status IN ('QUEUED', 'RUNNING');

-- Only ListByTicketID used the payload index; it looks up by keys now.
DROP INDEX idx_orc_jobs_payload_tickets;
