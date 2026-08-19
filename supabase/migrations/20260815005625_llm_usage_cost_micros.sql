/**
 * Convert LLM usage money to currency-scoped fixed-point micros.
 *
 * cost_micros = millionths of one major unit of currency_code
 *   (1_000_000 micros = 1.00 major unit; ISO 4217 currency_code required).
 *
 * Historical cost_usd NUMERIC was provider-quoted major units in USD; we convert
 * with * 1e6 and stamp currency_code = 'USD' explicitly (no unnamed money).
 *
 * Forward-only: safe on DBs that already applied 20260814185240_llm_usage_tracking.
 * Also lifts the pre-tenant plates PK (plate_kind, plate_id) if that older
 * 20260814185240 was applied before organization_id landed on plates.
 * No reset required.
 */

-- Pre-tenant plates: add organization_id so the currency-scoped PK can include it.
ALTER TABLE orc_llm_usage_plates
    ADD COLUMN IF NOT EXISTS organization_id UUID REFERENCES org_organizations (id) ON DELETE CASCADE;

DELETE FROM orc_llm_usage_plates WHERE organization_id IS NULL;

ALTER TABLE orc_llm_usage_plates
    ALTER COLUMN organization_id SET NOT NULL;


-- Plates: money + currency, then PK includes currency so currencies never mix.
ALTER TABLE orc_llm_usage_plates
    ADD COLUMN currency_code CHAR(3) NOT NULL DEFAULT 'USD';

ALTER TABLE orc_llm_usage_plates
    ALTER COLUMN cost_usd TYPE BIGINT
    USING ROUND(cost_usd * 1000000)::bigint;

ALTER TABLE orc_llm_usage_plates
    RENAME COLUMN cost_usd TO cost_micros;

ALTER TABLE orc_llm_usage_plates
    DROP CONSTRAINT orc_llm_usage_plates_pkey;

ALTER TABLE orc_llm_usage_plates
    ADD PRIMARY KEY (organization_id, plate_kind, plate_id, currency_code);

-- Turns
ALTER TABLE orc_llm_usage_turns
    ADD COLUMN currency_code CHAR(3) NOT NULL DEFAULT 'USD';

ALTER TABLE orc_llm_usage_turns
    ALTER COLUMN cost_usd TYPE BIGINT
    USING ROUND(cost_usd * 1000000)::bigint;

ALTER TABLE orc_llm_usage_turns
    RENAME COLUMN cost_usd TO cost_micros;

-- Messages
ALTER TABLE orc_llm_usage_messages
    ADD COLUMN currency_code CHAR(3) NOT NULL DEFAULT 'USD';

ALTER TABLE orc_llm_usage_messages
    ALTER COLUMN cost_usd TYPE BIGINT
    USING ROUND(cost_usd * 1000000)::bigint;

ALTER TABLE orc_llm_usage_messages
    RENAME COLUMN cost_usd TO cost_micros;

-- Ops: find hung / never-finalized turns for metering recovery.
CREATE INDEX IF NOT EXISTS orc_llm_usage_turns_open_idx
ON orc_llm_usage_turns (started_at ASC)
WHERE completed_at IS NULL;

-- Composite FK SET NULL must not wipe organization_id when a project is deleted.
ALTER TABLE orc_llm_usage_turns
    DROP CONSTRAINT orc_llm_usage_turns_project_fk;

ALTER TABLE orc_llm_usage_turns
    ADD CONSTRAINT orc_llm_usage_turns_project_fk
    FOREIGN KEY (organization_id, project_id)
    REFERENCES prj_projects (organization_id, id)
    ON DELETE SET NULL (project_id);

-- CHAR(3) pads; store ISO 4217 as TEXT.
ALTER TABLE orc_llm_usage_plates
    ALTER COLUMN currency_code TYPE TEXT;

ALTER TABLE orc_llm_usage_turns
    ALTER COLUMN currency_code TYPE TEXT;

ALTER TABLE orc_llm_usage_messages
    ALTER COLUMN currency_code TYPE TEXT;

ALTER TABLE orc_llm_usage_plates
    ADD CONSTRAINT orc_llm_usage_plates_currency_code_chk
    CHECK (currency_code ~ '^[A-Z]{3}$');

ALTER TABLE orc_llm_usage_turns
    ADD CONSTRAINT orc_llm_usage_turns_currency_code_chk
    CHECK (currency_code ~ '^[A-Z]{3}$');

ALTER TABLE orc_llm_usage_messages
    ADD CONSTRAINT orc_llm_usage_messages_currency_code_chk
    CHECK (currency_code ~ '^[A-Z]{3}$');

-- Billing period reads: completed turns by tenant + currency + completed_at.
CREATE INDEX IF NOT EXISTS orc_llm_usage_turns_org_completed_idx
ON orc_llm_usage_turns (organization_id, currency_code, completed_at DESC)
WHERE completed_at IS NOT NULL AND organization_id IS NOT NULL;
