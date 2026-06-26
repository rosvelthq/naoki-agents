/**
 * cht_conversations
 */
CREATE TABLE cht_conversations (
    id                      UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id         UUID        NOT NULL REFERENCES org_organizations (id) ON DELETE CASCADE,
    title                   TEXT        NULL,
    created_by              UUID        NOT NULL REFERENCES idn_accounts (id),
    created_at              TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT now(),
    archived_at             TIMESTAMPTZ NULL,
    current_send_id         UUID        NULL,
    current_send_account_id UUID        NULL REFERENCES idn_accounts (id),
    current_send_started_at TIMESTAMPTZ NULL,
    CONSTRAINT cht_conversations_lease_all_or_none CHECK (
        (current_send_id IS NULL AND current_send_account_id IS NULL AND current_send_started_at IS NULL)
        OR
        (current_send_id IS NOT NULL AND current_send_account_id IS NOT NULL AND current_send_started_at IS NOT NULL)
    )
);

CREATE INDEX idx_cht_conversations_organization
    ON cht_conversations (organization_id);

CREATE INDEX idx_cht_conversations_created_by
    ON cht_conversations (created_by);

ALTER TABLE cht_conversations ENABLE ROW LEVEL SECURITY;

/**
 * cht_conversation_members
 *
 * Phase 1 ACL uses created_by on cht_conversations only; this table stores the
 * owner row at create time and is reserved for future participant sharing.
 */
CREATE TABLE cht_conversation_members (
    conversation_id UUID        NOT NULL REFERENCES cht_conversations (id) ON DELETE CASCADE,
    account_id      UUID        NOT NULL REFERENCES idn_accounts (id),
    role            TEXT        NOT NULL CHECK (role IN ('owner', 'participant')),
    joined_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (conversation_id, account_id)
);

CREATE INDEX idx_cht_conversation_members_account
    ON cht_conversation_members (account_id);

ALTER TABLE cht_conversation_members ENABLE ROW LEVEL SECURITY;

/**
 * cht_messages
 */
CREATE TABLE cht_messages (
    id              UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    conversation_id UUID        NOT NULL REFERENCES cht_conversations (id) ON DELETE CASCADE,
    position        BIGINT      NOT NULL,
    role            TEXT        NOT NULL CHECK (role IN ('user', 'assistant', 'tool_result')),
    account_id      UUID        NULL REFERENCES idn_accounts (id),
    content         JSONB       NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    interrupted     BOOLEAN     NOT NULL DEFAULT false,
    UNIQUE (conversation_id, position)
);

CREATE INDEX idx_cht_messages_conversation_position
    ON cht_messages (conversation_id, position);

ALTER TABLE cht_messages ENABLE ROW LEVEL SECURITY;
