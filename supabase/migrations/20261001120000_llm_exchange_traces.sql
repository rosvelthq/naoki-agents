/**
 * Ephemeral LLM exchange traces for debugging agent loops.
 *
 * Vocabulary:
 *   exchange  = one LLM SendMessage request and its raw provider response
 *   thread    = soft reference to the conversation being traced
 *   turn      = soft loop-run correlation id, not an LLM usage turn FK
 *
 * Soft refs keep trace recording resilient: this debugging store must not
 * make an agent run fail because an operational record is absent.
 */

CREATE TABLE orc_llm_exchanges (
    id
        UUID PRIMARY KEY
        DEFAULT uuidv7(),
    organization_id
        UUID NULL
        REFERENCES org_organizations (id)
        ON DELETE CASCADE,
    thread_id
        TEXT NULL,
    turn_id
        TEXT NULL,
    iteration
        INTEGER NOT NULL
        CHECK (iteration >= 0),
    requested_model
        TEXT NULL,
    served_model
        TEXT NULL,
    reasoning_level
        TEXT NULL,
    system_prompt
        TEXT NOT NULL
        DEFAULT '',
    tool_names
        TEXT[] NOT NULL
        DEFAULT '{}',
    message_count
        INTEGER NOT NULL
        DEFAULT 0
        CHECK (message_count >= 0),
    request_bytes
        INTEGER NOT NULL
        DEFAULT 0
        CHECK (request_bytes >= 0),
    content
        TEXT NOT NULL
        DEFAULT '',
    reasoning_content
        TEXT NOT NULL
        DEFAULT '',
    finish_reason
        TEXT NULL,
    tool_call_names
        TEXT[] NOT NULL
        DEFAULT '{}',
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
    llm_elapsed_ms
        BIGINT NOT NULL
        DEFAULT 0
        CHECK (llm_elapsed_ms >= 0),
    error
        TEXT NULL,
    started_at
        TIMESTAMPTZ NOT NULL,
    created_at
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),
    expires_at
        TIMESTAMPTZ NOT NULL
);

COMMENT ON COLUMN orc_llm_exchanges.expires_at IS
    'This debugging trace holds the most sensitive material the loop handles, including the assembled system prompt and raw model answer. Retention is enforced by expires_at and the adapter sweep.';

CREATE INDEX orc_llm_exchanges_org_thread_started_idx
ON orc_llm_exchanges (organization_id, thread_id, started_at ASC)
WHERE thread_id IS NOT NULL;

CREATE INDEX orc_llm_exchanges_expires_at_idx
ON orc_llm_exchanges (expires_at);

ALTER TABLE orc_llm_exchanges ENABLE ROW LEVEL SECURITY;
