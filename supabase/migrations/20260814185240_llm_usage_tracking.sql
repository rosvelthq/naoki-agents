/**
 * LLM usage metering for agent loops.
 *
 * Vocabulary:
 *   turn     = one agentloop.Run (product turn: user → agent loop → user)
 *   message  = one LLM SendMessage inside that turn (atomic billed unit)
 *   thread   = plate for assistant chat / session chat cost rollup
 *   plate    = denormalized rollup row for O(1) cumulative reads
 *
 * Soft refs only for tickets/jobs/threads (FK edge rule). Shared identity
 * FKs allowed for organization / project / account.
 *
 * Plates are tenant-scoped: PRIMARY KEY (organization_id, plate_kind, plate_id).
 */

CREATE TABLE orc_llm_usage_plates (
    organization_id
        UUID NOT NULL
        REFERENCES org_organizations (id)
        ON DELETE CASCADE,
    plate_kind
        TEXT NOT NULL,
    plate_id
        TEXT NOT NULL,
    turn_count
        BIGINT NOT NULL
        DEFAULT 0
        CHECK (turn_count >= 0),
    prompt_tokens
        BIGINT NOT NULL
        DEFAULT 0
        CHECK (prompt_tokens >= 0),
    completion_tokens
        BIGINT NOT NULL
        DEFAULT 0
        CHECK (completion_tokens >= 0),
    total_tokens
        BIGINT NOT NULL
        DEFAULT 0
        CHECK (total_tokens >= 0),
    cache_read_tokens
        BIGINT NOT NULL
        DEFAULT 0
        CHECK (cache_read_tokens >= 0),
    cache_creation_tokens
        BIGINT NOT NULL
        DEFAULT 0
        CHECK (cache_creation_tokens >= 0),
    cost_scaled
        BIGINT NOT NULL
        DEFAULT 0
        CHECK (cost_scaled >= 0),
    cost_scale_factor
        BIGINT NOT NULL
        DEFAULT 1000000
        CHECK (cost_scale_factor > 0),
    credits_scaled
        BIGINT NOT NULL
        DEFAULT 0
        CHECK (credits_scaled >= 0),
    credits_scale_factor
        BIGINT NOT NULL
        DEFAULT 1000000
        CHECK (credits_scale_factor > 0),
    updated_at
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),
    PRIMARY KEY (organization_id, plate_kind, plate_id)
);

CREATE INDEX orc_llm_usage_plates_org_updated_idx
ON orc_llm_usage_plates (organization_id, updated_at DESC);

ALTER TABLE orc_llm_usage_plates ENABLE ROW LEVEL SECURITY;

CREATE TABLE orc_llm_usage_turns (
    id
        UUID PRIMARY KEY
        DEFAULT uuidv7(),
    organization_id
        UUID NULL
        REFERENCES org_organizations (id)
        ON DELETE SET NULL,
    project_id
        UUID NULL,
    account_id
        UUID NULL
        REFERENCES idn_accounts (id)
        ON DELETE SET NULL,
    -- What kind of agent turn this is (chat, session, ticket_execution, …).
    turn_kind
        TEXT NOT NULL,
    -- Aggregation plate: thread | ticket | job | unknown.
    plate_kind
        TEXT NOT NULL
        DEFAULT 'unknown',
    plate_id
        TEXT NULL,
    -- Soft refs (job id is soft to keep inserts resilient).
    job_id
        UUID NULL,
    model
        TEXT NULL,
    stop_reason
        TEXT NULL,
    iteration_count
        INTEGER NOT NULL
        DEFAULT 0
        CHECK (iteration_count >= 0),
    prompt_tokens
        INTEGER NOT NULL
        DEFAULT 0
        CHECK (prompt_tokens >= 0),
    completion_tokens
        INTEGER NOT NULL
        DEFAULT 0
        CHECK (completion_tokens >= 0),
    total_tokens
        INTEGER NOT NULL
        DEFAULT 0
        CHECK (total_tokens >= 0),
    cache_read_tokens
        INTEGER NOT NULL
        DEFAULT 0
        CHECK (cache_read_tokens >= 0),
    cache_creation_tokens
        INTEGER NOT NULL
        DEFAULT 0
        CHECK (cache_creation_tokens >= 0),
    cost_scaled
        BIGINT NOT NULL
        DEFAULT 0
        CHECK (cost_scaled >= 0),
    cost_scale_factor
        BIGINT NOT NULL
        DEFAULT 1000000
        CHECK (cost_scale_factor > 0),
    credits_scaled
        BIGINT NOT NULL
        DEFAULT 0
        CHECK (credits_scaled >= 0),
    credits_scale_factor
        BIGINT NOT NULL
        DEFAULT 1000000
        CHECK (credits_scale_factor > 0),
    started_at
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),
    completed_at
        TIMESTAMPTZ NULL,
    created_at
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),
    updated_at
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),
    CONSTRAINT orc_llm_usage_turns_project_fk
        FOREIGN KEY (organization_id, project_id)
        REFERENCES prj_projects (organization_id, id)
        ON DELETE SET NULL (project_id),
    CONSTRAINT orc_llm_usage_turns_project_requires_org CHECK (
        project_id IS NULL OR organization_id IS NOT NULL
    )
);

CREATE INDEX orc_llm_usage_turns_plate_idx
ON orc_llm_usage_turns (organization_id, plate_kind, plate_id, started_at DESC)
WHERE plate_id IS NOT NULL AND organization_id IS NOT NULL;

CREATE INDEX orc_llm_usage_turns_org_started_idx
ON orc_llm_usage_turns (organization_id, started_at DESC)
WHERE organization_id IS NOT NULL;

CREATE INDEX orc_llm_usage_turns_project_started_idx
ON orc_llm_usage_turns (organization_id, project_id, started_at DESC)
WHERE project_id IS NOT NULL;

CREATE INDEX orc_llm_usage_turns_job_idx
ON orc_llm_usage_turns (job_id)
WHERE job_id IS NOT NULL;

CREATE INDEX orc_llm_usage_turns_kind_idx
ON orc_llm_usage_turns (turn_kind, started_at DESC);

ALTER TABLE orc_llm_usage_turns ENABLE ROW LEVEL SECURITY;

CREATE TABLE orc_llm_usage_messages (
    id
        UUID PRIMARY KEY
        DEFAULT uuidv7(),
    turn_id
        UUID NOT NULL
        REFERENCES orc_llm_usage_turns (id)
        ON DELETE CASCADE,
    organization_id
        UUID NULL
        REFERENCES org_organizations (id)
        ON DELETE SET NULL,
    -- Loop iteration index within the turn (1-based).
    iteration
        INTEGER NOT NULL
        CHECK (iteration >= 1),
    model
        TEXT NULL,
    prompt_tokens
        INTEGER NOT NULL
        DEFAULT 0
        CHECK (prompt_tokens >= 0),
    completion_tokens
        INTEGER NOT NULL
        DEFAULT 0
        CHECK (completion_tokens >= 0),
    total_tokens
        INTEGER NOT NULL
        DEFAULT 0
        CHECK (total_tokens >= 0),
    cache_read_tokens
        INTEGER NOT NULL
        DEFAULT 0
        CHECK (cache_read_tokens >= 0),
    cache_creation_tokens
        INTEGER NOT NULL
        DEFAULT 0
        CHECK (cache_creation_tokens >= 0),
    cost_scaled
        BIGINT NOT NULL
        DEFAULT 0
        CHECK (cost_scaled >= 0),
    cost_scale_factor
        BIGINT NOT NULL
        DEFAULT 1000000
        CHECK (cost_scale_factor > 0),
    credits_scaled
        BIGINT NOT NULL
        DEFAULT 0
        CHECK (credits_scaled >= 0),
    credits_scale_factor
        BIGINT NOT NULL
        DEFAULT 1000000
        CHECK (credits_scale_factor > 0),
    finish_reason
        TEXT NULL,
    -- Stable marker only (e.g. "failed") — never raw provider/tool error text.
    error
        TEXT NULL,
    created_at
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),
    CONSTRAINT orc_llm_usage_messages_turn_iteration_uid
        UNIQUE (turn_id, iteration)
);

CREATE INDEX orc_llm_usage_messages_turn_idx
ON orc_llm_usage_messages (turn_id, iteration ASC);

CREATE INDEX orc_llm_usage_messages_org_created_idx
ON orc_llm_usage_messages (organization_id, created_at DESC)
WHERE organization_id IS NOT NULL;

ALTER TABLE orc_llm_usage_messages ENABLE ROW LEVEL SECURITY;
