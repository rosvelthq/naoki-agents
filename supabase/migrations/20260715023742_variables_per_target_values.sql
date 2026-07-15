/**
 * Per-target values on wsp_variables (Vercel-aligned Q16).
 *
 * Before: one row per (repo, name) + binding tags → same value for all targets.
 * After:  one row per (repo, name, value_target) with its own value.
 *
 * Data-preserving: expands existing binding rows into independent variable rows
 * (same value/ciphertext copied). Drops wsp_variable_target_bindings.
 */

ALTER TABLE wsp_variables
    ADD COLUMN IF NOT EXISTS "value_target" TEXT;

-- Assign first binding (lexicographic) to the existing row
WITH ranked AS (
    SELECT
        b.organization_id,
        b.variable_id,
        b.value_target,
        row_number() OVER (
            PARTITION BY b.organization_id, b.variable_id
            ORDER BY b.value_target
        ) AS rn
    FROM wsp_variable_target_bindings b
)
UPDATE wsp_variables v
SET value_target = r.value_target
FROM ranked r
WHERE r.rn = 1
  AND v.organization_id = r.organization_id
  AND v.id = r.variable_id
  AND v.value_target IS NULL;

-- Clone rows for remaining bindings (independent copies of the same value)
WITH ranked AS (
    SELECT
        b.organization_id,
        b.variable_id,
        b.value_target,
        row_number() OVER (
            PARTITION BY b.organization_id, b.variable_id
            ORDER BY b.value_target
        ) AS rn
    FROM wsp_variable_target_bindings b
)
INSERT INTO wsp_variables (
    organization_id,
    id,
    project_id,
    repository_id,
    name,
    sensitive,
    value,
    reference,
    ciphertext,
    key_id,
    created_at,
    updated_at,
    value_target
)
SELECT
    v.organization_id,
    uuidv7(),
    v.project_id,
    v.repository_id,
    v.name,
    v.sensitive,
    v.value,
    CASE
        WHEN v.sensitive AND v.reference IS NOT NULL
            THEN v.reference || '/' || r.value_target
        ELSE v.reference
    END,
    v.ciphertext,
    v.key_id,
    v.created_at,
    now(),
    r.value_target
FROM wsp_variables v
JOIN ranked r
  ON r.organization_id = v.organization_id
 AND r.variable_id = v.id
 AND r.rn > 1
WHERE v.value_target IS NOT NULL;

-- Orphans without bindings → development (best-effort keep row)
UPDATE wsp_variables
SET value_target = 'development'
WHERE value_target IS NULL;

DROP TABLE IF EXISTS wsp_variable_target_bindings;

ALTER TABLE wsp_variables
    DROP CONSTRAINT IF EXISTS wsp_variables_organization_id_project_id_repository_id_name_key;

DROP INDEX IF EXISTS wsp_variables_reference_uidx;

ALTER TABLE wsp_variables
    ALTER COLUMN value_target SET NOT NULL;

ALTER TABLE wsp_variables
    ADD CONSTRAINT wsp_variables_value_target_check
        CHECK (value_target IN ('development', 'preview', 'production'));

ALTER TABLE wsp_variables
    ADD CONSTRAINT wsp_variables_org_project_repo_name_target_key
        UNIQUE (organization_id, project_id, repository_id, name, value_target);

CREATE UNIQUE INDEX wsp_variables_reference_uidx
    ON wsp_variables (organization_id, project_id, repository_id, reference, value_target)
    WHERE reference IS NOT NULL;
