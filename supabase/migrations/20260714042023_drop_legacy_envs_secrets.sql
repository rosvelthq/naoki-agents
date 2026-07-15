/**
 * After fan-out into wsp_variables, remove migrated legacy rows.
 * Refuse DROP while orphan rows remain (projects with no vcs_links).
 * Orphans keep wsp_envs/wsp_secrets until operators migrate or delete them.
 */
DELETE FROM wsp_envs e
WHERE EXISTS (
    SELECT 1
    FROM vcs_links l
    WHERE l."organization_id" = e."organization_id"
      AND l."project_id" = e."project_id"
);

DELETE FROM wsp_secrets s
WHERE EXISTS (
    SELECT 1
    FROM vcs_links l
    WHERE l."organization_id" = s."organization_id"
      AND s."project_id" = l."project_id"
);

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM wsp_envs) OR EXISTS (SELECT 1 FROM wsp_secrets) THEN
        RAISE EXCEPTION
            'orphan wsp_envs/wsp_secrets remain (projects without vcs_links); migrate or delete before DROP';
    END IF;
END $$;

DROP TABLE IF EXISTS wsp_secrets;
DROP TABLE IF EXISTS wsp_envs;
