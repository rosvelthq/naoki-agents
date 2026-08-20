-- Threads module (thr_): replaces cht_* and moves thread storage out of tkt_*.
-- D-THR-01..05 — org-scoped threads; ticket attach via thr_ticket_threads.
-- Linear migration: no IF NOT EXISTS.

-- ---------------------------------------------------------------------------
-- thr_threads (organization-scoped; no ticket_id column)
-- ---------------------------------------------------------------------------

CREATE TABLE thr_threads (
    "organization_id"
        UUID NOT NULL
        REFERENCES org_organizations (id)
        ON DELETE CASCADE,
    "id"
        UUID NOT NULL
        DEFAULT uuidv7(),
    "type"
        TEXT NOT NULL
        CHECK ("type" IN (
            'DISCUSSION',
            'SYSTEM',
            'CHAT',
            'ASSISTANT'
        )),
    "title"
        TEXT NULL,
    "created_by"
        UUID NULL
        REFERENCES idn_accounts (id),
    "created_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),
    "updated_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),
    "archived_at"
        TIMESTAMPTZ NULL,
    -- Assistant send lease (ex cht current_send_*)
    "current_send_id"
        UUID NULL,
    "current_send_account_id"
        UUID NULL
        REFERENCES idn_accounts (id)
        ON DELETE SET NULL,
    "current_send_started_at"
        TIMESTAMPTZ NULL,
    -- Agentic mention-turn lease (ex tkt_threads agentic_send_*)
    "agentic_send_id"
        UUID NULL,
    "agentic_send_account_id"
        UUID NULL
        REFERENCES idn_accounts (id)
        ON DELETE SET NULL,
    "agentic_send_started_at"
        TIMESTAMPTZ NULL,

    PRIMARY KEY ("organization_id", "id"),
    CONSTRAINT thr_threads_current_send_all_or_none CHECK (
        (
            "current_send_id" IS NULL
            AND "current_send_account_id" IS NULL
            AND "current_send_started_at" IS NULL
        )
        OR (
            "current_send_id" IS NOT NULL
            AND "current_send_account_id" IS NOT NULL
            AND "current_send_started_at" IS NOT NULL
        )
    ),
    CONSTRAINT thr_threads_agentic_lease_all_or_none CHECK (
        (
            "agentic_send_id" IS NULL
            AND "agentic_send_account_id" IS NULL
            AND "agentic_send_started_at" IS NULL
        )
        OR (
            "agentic_send_id" IS NOT NULL
            AND "agentic_send_account_id" IS NOT NULL
            AND "agentic_send_started_at" IS NOT NULL
        )
    )
);

CREATE INDEX idx_thr_threads_organization
ON thr_threads ("organization_id");

CREATE INDEX idx_thr_threads_assistant_created_by
ON thr_threads ("organization_id", "created_by")
WHERE "type" = 'ASSISTANT';

ALTER TABLE thr_threads ENABLE ROW LEVEL SECURITY;

-- ---------------------------------------------------------------------------
-- thr_ticket_threads — optional attach (ticket is not parent of thread)
-- ---------------------------------------------------------------------------

CREATE TABLE thr_ticket_threads (
    "organization_id"
        UUID NOT NULL,
    "ticket_id"
        UUID NOT NULL,
    "thread_id"
        UUID NOT NULL,
    "created_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),

    PRIMARY KEY ("organization_id", "thread_id"),
    FOREIGN KEY ("organization_id", "thread_id")
        REFERENCES thr_threads ("organization_id", "id")
        ON DELETE CASCADE,
    -- Attach root: ticket aggregate (documented exception to shared-identity-only FKs).
    FOREIGN KEY ("organization_id", "ticket_id")
        REFERENCES tkt_tickets ("organization_id", "id")
        ON DELETE CASCADE
);

CREATE INDEX idx_thr_ticket_threads_ticket
ON thr_ticket_threads ("organization_id", "ticket_id");

ALTER TABLE thr_ticket_threads ENABLE ROW LEVEL SECURITY;

-- ---------------------------------------------------------------------------
-- thr_thread_members (ex cht_conversation_members)
-- ---------------------------------------------------------------------------

CREATE TABLE thr_thread_members (
    "organization_id"
        UUID NOT NULL,
    "thread_id"
        UUID NOT NULL,
    "account_id"
        UUID NOT NULL
        REFERENCES idn_accounts (id),
    "role"
        TEXT NOT NULL
        CHECK ("role" IN ('owner', 'participant')),
    "joined_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),

    PRIMARY KEY ("organization_id", "thread_id", "account_id"),
    FOREIGN KEY ("organization_id", "thread_id")
        REFERENCES thr_threads ("organization_id", "id")
        ON DELETE CASCADE
);

CREATE INDEX idx_thr_thread_members_account
ON thr_thread_members ("account_id");

ALTER TABLE thr_thread_members ENABLE ROW LEVEL SECURITY;

-- ---------------------------------------------------------------------------
-- thr_messages
-- ---------------------------------------------------------------------------

CREATE TABLE thr_messages (
    "organization_id"
        UUID NOT NULL,
    "id"
        UUID NOT NULL
        DEFAULT uuidv7(),
    "thread_id"
        UUID NOT NULL,
    "parent_message_id"
        UUID NULL,
    "account_id"
        UUID NULL
        REFERENCES idn_accounts (id),
    "agent_id"
        UUID NULL,
    "author"
        TEXT NOT NULL
        CHECK ("author" IN ('USER', 'AGENT', 'SYSTEM')),
    "message"
        TEXT NOT NULL,
    "kind"
        TEXT NOT NULL
        DEFAULT 'prose'
        CHECK ("kind" IN ('prose', 'assistant', 'tool_result')),
    "llm_content"
        TEXT NULL,
    "tool_call_id"
        TEXT NULL,
    "tool_name"
        TEXT NULL,
    "significance"
        TEXT NOT NULL
        DEFAULT 'TURN'
        CHECK ("significance" IN ('TURN', 'LOOP')),
    "created_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),
    "position"
        BIGINT NULL,
    "interrupted"
        BOOLEAN NOT NULL
        DEFAULT false,
    -- Transitional assistant JSON bridge (remove when assistant path is fully typed).
    "chat_role"
        TEXT NULL
        CHECK ("chat_role" IS NULL OR "chat_role" IN ('user', 'assistant', 'tool_result')),
    "chat_content"
        JSONB NULL,

    PRIMARY KEY ("organization_id", "id"),
    FOREIGN KEY ("organization_id", "thread_id")
        REFERENCES thr_threads ("organization_id", "id")
        ON DELETE CASCADE,
    FOREIGN KEY ("organization_id", "parent_message_id")
        REFERENCES thr_messages ("organization_id", "id")
        ON DELETE CASCADE,
    FOREIGN KEY ("organization_id", "agent_id")
        REFERENCES org_agents ("organization_id", "id")
        ON DELETE SET NULL,
    CONSTRAINT thr_messages_tool_result_fields CHECK (
        (
            "kind" = 'tool_result'
            AND "tool_call_id" IS NOT NULL
            AND btrim("tool_call_id") <> ''
        )
        OR (
            "kind" <> 'tool_result'
            AND "tool_call_id" IS NULL
            AND "tool_name" IS NULL
        )
    ),
    CONSTRAINT thr_messages_chat_fields CHECK (
        (
            "chat_role" IS NULL
            AND "chat_content" IS NULL
        )
        OR (
            "chat_role" IS NOT NULL
            AND "chat_content" IS NOT NULL
            AND "position" IS NOT NULL
        )
    )
);

CREATE UNIQUE INDEX thr_messages_thread_position_uidx
ON thr_messages ("organization_id", "thread_id", "position")
WHERE "position" IS NOT NULL;

CREATE INDEX idx_thr_messages_thread
ON thr_messages ("organization_id", "thread_id");

CREATE INDEX idx_thr_messages_account
ON thr_messages ("account_id")
WHERE "account_id" IS NOT NULL;

CREATE INDEX thr_messages_parent_idx
ON thr_messages ("organization_id", "parent_message_id");

CREATE INDEX thr_messages_agent_idx
ON thr_messages ("organization_id", "agent_id")
WHERE "agent_id" IS NOT NULL;

CREATE OR REPLACE FUNCTION thr_messages_validate_parent()
RETURNS trigger
LANGUAGE plpgsql
AS $$
DECLARE
  parent_thread_id UUID;
  parent_parent_id UUID;
  thread_type TEXT;
BEGIN
  IF NEW.parent_message_id IS NULL THEN
    RETURN NEW;
  END IF;

  SELECT t.type
    INTO thread_type
  FROM thr_threads AS t
  WHERE t.organization_id = NEW.organization_id
    AND t.id = NEW.thread_id;

  IF thread_type IS DISTINCT FROM 'DISCUSSION' THEN
    RAISE EXCEPTION 'replies are only allowed on DISCUSSION threads'
      USING ERRCODE = 'check_violation';
  END IF;

  SELECT parent.thread_id, parent.parent_message_id
    INTO parent_thread_id, parent_parent_id
  FROM thr_messages AS parent
  WHERE parent.organization_id = NEW.organization_id
    AND parent.id = NEW.parent_message_id;

  IF NOT FOUND THEN
    RETURN NEW;
  END IF;

  IF parent_parent_id IS NOT NULL THEN
    RAISE EXCEPTION 'replies cannot have replies'
      USING ERRCODE = 'check_violation';
  END IF;

  IF parent_thread_id IS DISTINCT FROM NEW.thread_id THEN
    RAISE EXCEPTION 'parent message belongs to a different thread'
      USING ERRCODE = 'check_violation';
  END IF;

  RETURN NEW;
END;
$$;

CREATE TRIGGER thr_messages_validate_parent
  BEFORE INSERT OR UPDATE OF parent_message_id, thread_id ON thr_messages
  FOR EACH ROW
  EXECUTE FUNCTION thr_messages_validate_parent();

ALTER TABLE thr_messages ENABLE ROW LEVEL SECURITY;

-- ---------------------------------------------------------------------------
-- thr_message_tool_calls
-- ---------------------------------------------------------------------------

CREATE TABLE thr_message_tool_calls (
    "organization_id"
        UUID NOT NULL,
    "message_id"
        UUID NOT NULL,
    "tool_call_id"
        TEXT NOT NULL,
    "name"
        TEXT NOT NULL,
    "arguments"
        TEXT NOT NULL
        DEFAULT '',
    "human_preview"
        TEXT NOT NULL
        DEFAULT '',
    "position"
        INTEGER NOT NULL
        DEFAULT 0
        CHECK ("position" >= 0),

    PRIMARY KEY ("organization_id", "message_id", "tool_call_id"),
    FOREIGN KEY ("organization_id", "message_id")
        REFERENCES thr_messages ("organization_id", "id")
        ON DELETE CASCADE
);

CREATE INDEX thr_message_tool_calls_message_idx
ON thr_message_tool_calls ("organization_id", "message_id", "position");

ALTER TABLE thr_message_tool_calls ENABLE ROW LEVEL SECURITY;

-- ---------------------------------------------------------------------------
-- thr_message_attachments
-- Image objects linked to a message (bytes in stg_objects / Storage).
-- ---------------------------------------------------------------------------

CREATE TABLE thr_message_attachments (
    "id"
        UUID PRIMARY KEY
        DEFAULT uuidv7(),
    "organization_id"
        UUID NOT NULL
        REFERENCES org_organizations (id)
        ON DELETE CASCADE,
    "message_id"
        UUID NOT NULL,
    "object_id"
        UUID NOT NULL,
    "purpose"
        TEXT NOT NULL
        DEFAULT 'context'
        CHECK ("purpose" IN ('context', 'asset')),
    "position"
        INTEGER NOT NULL
        DEFAULT 0,
    "created_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),
    FOREIGN KEY ("organization_id", "message_id")
        REFERENCES thr_messages ("organization_id", "id")
        ON DELETE CASCADE,
    FOREIGN KEY ("organization_id", "object_id")
        REFERENCES stg_objects ("organization_id", "id")
        ON DELETE RESTRICT
);

CREATE INDEX thr_message_attachments_message_idx
ON thr_message_attachments ("organization_id", "message_id", "position");

-- One storage object may be linked to at most one message (single-use uploads).
CREATE UNIQUE INDEX thr_message_attachments_object_uidx
ON thr_message_attachments ("object_id");

ALTER TABLE thr_message_attachments ENABLE ROW LEVEL SECURITY;

-- ---------------------------------------------------------------------------
-- Migrate ticket-bound threads (tkt_threads) → thr_* + link
-- ---------------------------------------------------------------------------

INSERT INTO thr_threads (
    "organization_id",
    "id",
    "type",
    "title",
    "created_by",
    "created_at",
    "updated_at",
    "archived_at",
    "current_send_id",
    "current_send_account_id",
    "current_send_started_at",
    "agentic_send_id",
    "agentic_send_account_id",
    "agentic_send_started_at"
)
SELECT
    t."organization_id",
    t."id",
    t."type",
    NULL,
    NULL,
    t."created_at",
    t."created_at",
    NULL,
    NULL,
    NULL,
    NULL,
    t."agentic_send_id",
    t."agentic_send_account_id",
    t."agentic_send_started_at"
FROM tkt_threads AS t
WHERE t."type" NOT IN ('WORKLOG', 'REVIEW'); -- D-THR-07/08: drop dead types

INSERT INTO thr_ticket_threads ("organization_id", "ticket_id", "thread_id", "created_at")
SELECT
    t."organization_id",
    t."ticket_id",
    t."id",
    t."created_at"
FROM tkt_threads AS t
WHERE t."ticket_id" IS NOT NULL
  AND t."type" NOT IN ('WORKLOG', 'REVIEW');

INSERT INTO thr_messages (
    "organization_id",
    "id",
    "thread_id",
    "parent_message_id",
    "account_id",
    "agent_id",
    "author",
    "message",
    "kind",
    "llm_content",
    "tool_call_id",
    "tool_name",
    "significance",
    "created_at",
    "position",
    "interrupted",
    "chat_role",
    "chat_content"
)
SELECT
    m."organization_id",
    m."id",
    m."ticket_thread_id",
    m."parent_message_id",
    m."account_id",
    m."agent_id",
    m."author",
    m."message",
    m."kind",
    m."llm_content",
    m."tool_call_id",
    m."tool_name",
    m."significance",
    m."created_at",
    NULL,
    false,
    NULL,
    NULL
FROM tkt_messages AS m
WHERE EXISTS (
    SELECT 1
    FROM thr_threads AS th
    WHERE th."organization_id" = m."organization_id"
      AND th."id" = m."ticket_thread_id"
);

INSERT INTO thr_message_tool_calls (
    "organization_id",
    "message_id",
    "tool_call_id",
    "name",
    "arguments",
    "human_preview",
    "position"
)
SELECT
    tc."organization_id",
    tc."message_id",
    tc."tool_call_id",
    tc."name",
    tc."arguments",
    tc."human_preview",
    tc."position"
FROM tkt_message_tool_calls AS tc
WHERE EXISTS (
    SELECT 1
    FROM thr_messages AS m
    WHERE m."organization_id" = tc."organization_id"
      AND m."id" = tc."message_id"
);

-- ---------------------------------------------------------------------------
-- Migrate assistant chat (cht_*) → thr_* ASSISTANT (no ticket link)
-- ---------------------------------------------------------------------------

INSERT INTO thr_threads (
    "organization_id",
    "id",
    "type",
    "title",
    "created_by",
    "created_at",
    "updated_at",
    "archived_at",
    "current_send_id",
    "current_send_account_id",
    "current_send_started_at"
)
SELECT
    c."organization_id",
    c."id",
    'ASSISTANT',
    c."title",
    c."created_by",
    c."created_at",
    c."updated_at",
    c."archived_at",
    c."current_send_id",
    c."current_send_account_id",
    c."current_send_started_at"
FROM cht_conversations AS c
ON CONFLICT ("organization_id", "id") DO NOTHING;

INSERT INTO thr_thread_members (
    "organization_id",
    "thread_id",
    "account_id",
    "role",
    "joined_at"
)
SELECT
    m."organization_id",
    m."conversation_id",
    m."account_id",
    m."role",
    m."joined_at"
FROM cht_conversation_members AS m
ON CONFLICT ("organization_id", "thread_id", "account_id") DO NOTHING;

INSERT INTO thr_messages (
    "organization_id",
    "id",
    "thread_id",
    "parent_message_id",
    "account_id",
    "author",
    "message",
    "kind",
    "tool_call_id",
    "significance",
    "created_at",
    "position",
    "interrupted",
    "chat_role",
    "chat_content"
)
SELECT
    m."organization_id",
    m."id",
    m."conversation_id",
    NULL,
    m."account_id",
    CASE m."role"
        WHEN 'user' THEN 'USER'
        WHEN 'assistant' THEN 'AGENT'
        ELSE 'SYSTEM'
    END,
    COALESCE(m."content"->>'text', ''),
    CASE m."role"
        WHEN 'assistant' THEN 'assistant'
        WHEN 'tool_result' THEN 'tool_result'
        ELSE 'prose'
    END,
    CASE
        WHEN m."role" = 'tool_result' THEN COALESCE(
            NULLIF(btrim(COALESCE(m."content"->>'call_id', '')), ''),
            m."id"::text
        )
        ELSE NULL
    END,
    'TURN',
    m."created_at",
    m."position",
    m."interrupted",
    m."role",
    m."content"
FROM cht_messages AS m
ON CONFLICT ("organization_id", "id") DO NOTHING;

-- ---------------------------------------------------------------------------
-- Drop legacy ticket thread tables + chat tables
-- ---------------------------------------------------------------------------

DROP TRIGGER tkt_messages_validate_parent ON tkt_messages;
DROP FUNCTION tkt_messages_validate_parent();

DROP TABLE tkt_message_tool_calls;
DROP TABLE tkt_messages;
DROP TABLE tkt_threads;

DROP TABLE cht_messages;
DROP TABLE cht_conversation_members;
DROP TABLE cht_conversations;

-- D-THR-07: sessions keep a single CHAT thread; drop worklog pointer
ALTER TABLE tkt_session_state DROP COLUMN "worklog_thread_id";

-- D-THR-10: backfill SYSTEM + DISCUSSION for every ticket; enforce ≤1 SYSTEM
DO $$
DECLARE
  r RECORD;
  tid UUID;
BEGIN
  FOR r IN
    SELECT t."organization_id", t."id" AS ticket_id
    FROM tkt_tickets AS t
    WHERE NOT EXISTS (
      SELECT 1
      FROM thr_ticket_threads AS l
      INNER JOIN thr_threads AS th
          ON th."organization_id" = l."organization_id"
         AND th."id" = l."thread_id"
      WHERE l."organization_id" = t."organization_id"
        AND l."ticket_id" = t."id"
        AND th."type" = 'SYSTEM'
    )
  LOOP
    INSERT INTO thr_threads ("organization_id", "type")
    VALUES (r."organization_id", 'SYSTEM')
    RETURNING "id" INTO tid;

    INSERT INTO thr_ticket_threads ("organization_id", "ticket_id", "thread_id")
    VALUES (r."organization_id", r.ticket_id, tid);
  END LOOP;

  FOR r IN
    SELECT t."organization_id", t."id" AS ticket_id
    FROM tkt_tickets AS t
    WHERE NOT EXISTS (
      SELECT 1
      FROM thr_ticket_threads AS l
      INNER JOIN thr_threads AS th
          ON th."organization_id" = l."organization_id"
         AND th."id" = l."thread_id"
      WHERE l."organization_id" = t."organization_id"
        AND l."ticket_id" = t."id"
        AND th."type" = 'DISCUSSION'
    )
  LOOP
    INSERT INTO thr_threads ("organization_id", "type")
    VALUES (r."organization_id", 'DISCUSSION')
    RETURNING "id" INTO tid;

    INSERT INTO thr_ticket_threads ("organization_id", "ticket_id", "thread_id")
    VALUES (r."organization_id", r.ticket_id, tid);
  END LOOP;
END $$;

CREATE OR REPLACE FUNCTION thr_ticket_threads_one_system()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
DECLARE
  thr_type TEXT;
BEGIN
  SELECT t."type" INTO thr_type
  FROM thr_threads AS t
  WHERE t."organization_id" = NEW."organization_id"
    AND t."id" = NEW."thread_id";

  IF thr_type = 'SYSTEM' THEN
    IF EXISTS (
      SELECT 1
      FROM thr_ticket_threads AS l
      INNER JOIN thr_threads AS t
          ON t."organization_id" = l."organization_id"
         AND t."id" = l."thread_id"
      WHERE l."organization_id" = NEW."organization_id"
        AND l."ticket_id" = NEW."ticket_id"
        AND t."type" = 'SYSTEM'
        AND l."thread_id" IS DISTINCT FROM NEW."thread_id"
    ) THEN
      RAISE EXCEPTION 'ticket already has a SYSTEM thread'
        USING ERRCODE = 'unique_violation';
    END IF;
  END IF;

  RETURN NEW;
END;
$$;

CREATE TRIGGER thr_ticket_threads_one_system
  BEFORE INSERT OR UPDATE OF ticket_id, thread_id ON thr_ticket_threads
  FOR EACH ROW
  EXECUTE FUNCTION thr_ticket_threads_one_system();
