-- NAOKIFILE workspace lifecycle per linked repository (status visible from link time).

ALTER TABLE wsp_naokifiles
    ADD COLUMN IF NOT EXISTS status TEXT NOT NULL DEFAULT 'UNCONFIGURED'
        CHECK (status IN ('UNCONFIGURED', 'EVALUATING', 'RUNNABLE', 'FAILED', 'DISABLED')),
    ADD COLUMN IF NOT EXISTS last_error TEXT NULL,
    ADD COLUMN IF NOT EXISTS evaluated_at TIMESTAMPTZ NULL;

ALTER TABLE wsp_naokifiles
    ALTER COLUMN content DROP NOT NULL;

-- Existing virtual drafts with content are already runnable.
UPDATE wsp_naokifiles
SET status = 'RUNNABLE',
    evaluated_at = COALESCE(evaluated_at, updated_at)
WHERE content IS NOT NULL
  AND superseded_at IS NULL
  AND status = 'UNCONFIGURED';

-- Repos with a succeeded image build but no workspace row yet.
INSERT INTO wsp_naokifiles (repository_id, content, status, evaluated_at, updated_at)
SELECT DISTINCT b.repository_id, NULL::bytea, 'RUNNABLE', b.updated_at, now()
FROM wsp_image_builds b
INNER JOIN vcs_repositories r ON r.id = b.repository_id
WHERE b.status = 'succeeded'
  AND NOT EXISTS (
      SELECT 1 FROM wsp_naokifiles n WHERE n.repository_id = b.repository_id
  )
ON CONFLICT (repository_id) DO NOTHING;

UPDATE wsp_naokifiles n
SET status = 'RUNNABLE',
    evaluated_at = COALESCE(n.evaluated_at, b.updated_at)
FROM (
    SELECT DISTINCT ON (repository_id) repository_id, updated_at
    FROM wsp_image_builds
    WHERE status = 'succeeded'
    ORDER BY repository_id, created_at DESC
) b
WHERE n.repository_id = b.repository_id
  AND n.status IN ('UNCONFIGURED', 'FAILED');

-- Placeholder rows for linked repos still without a workspace record.
INSERT INTO wsp_naokifiles (repository_id, content, status, updated_at)
SELECT DISTINCT l.repository_id, NULL::bytea, 'UNCONFIGURED', now()
FROM vcs_links l
INNER JOIN vcs_repositories r ON r.id = l.repository_id
WHERE NOT EXISTS (
    SELECT 1 FROM wsp_naokifiles n WHERE n.repository_id = l.repository_id
)
ON CONFLICT (repository_id) DO NOTHING;
