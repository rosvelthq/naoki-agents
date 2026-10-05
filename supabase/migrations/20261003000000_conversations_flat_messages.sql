-- ---------------------------------------------------------------------------
-- Conversations: thr_messages becomes one flat history.
--
-- One row per message (user · assistant · tool_result · event): an LLM response
-- is ONE assistant row with its reasoning and tool calls inside the payload.
-- One order (position, assigned under the thread's row lock), one payload
-- {v, view, llm}. Nothing stored that can be derived. Contract: .context/.tasks/thread-history-model/CONTRACT.md.
--
-- Big bang, but reversible for 7 days: the old tables are renamed to *_legacy,
-- not dropped. A later migration drops them.
--
-- Invariants this backfill keeps, because something outside the row depends on
-- them:
--   * every old thr_messages.id survives as a row with the same id
--     (thr_message_attachments, tkt_comment_pin_messages, parent replies and
--     client caches all point at it);
--   * the read order of each thread is unchanged: chat threads by position,
--     ticket threads by published_at NULLS LAST, id — exactly the two ORDER BYs
--     the old repositories use;
--   * rows that were not yet published (published_at NULL) stay queued
--     (position NULL).
-- Linear migration: no IF NOT EXISTS.
-- ---------------------------------------------------------------------------

-- ---------------------------------------------------------------------------
-- 1. Move the old tables aside. Index and constraint names are schema-global
--    in Postgres, so they are renamed too or the new table could not reuse them.
-- ---------------------------------------------------------------------------

ALTER TABLE thr_message_tool_calls RENAME TO thr_message_tool_calls_legacy;
ALTER TABLE thr_messages RENAME TO thr_messages_legacy;

DO $$
DECLARE
  r record;
BEGIN
  FOR r IN
    SELECT i.relname AS name
    FROM pg_index x
    JOIN pg_class i ON i.oid = x.indexrelid
    JOIN pg_class t ON t.oid = x.indrelid
    WHERE t.relname IN ('thr_messages_legacy', 'thr_message_tool_calls_legacy')
      AND i.relname NOT LIKE '%\_legacy'
  LOOP
    EXECUTE format('ALTER INDEX %I RENAME TO %I', r.name, r.name || '_legacy');
  END LOOP;
END
$$;

-- thr_message_attachments follows the rename; it is re-pointed in step 5.
DO $$
DECLARE
  r record;
BEGIN
  FOR r IN
    SELECT c.conname
    FROM pg_constraint c
    WHERE c.conrelid = 'thr_message_attachments'::regclass
      AND c.contype = 'f'
      AND c.confrelid = 'thr_messages_legacy'::regclass
  LOOP
    EXECUTE format('ALTER TABLE thr_message_attachments DROP CONSTRAINT %I', r.conname);
  END LOOP;
END
$$;

-- The legacy table keeps no trigger: nothing writes to it any more.
DROP TRIGGER thr_messages_validate_parent ON thr_messages_legacy;

-- ---------------------------------------------------------------------------
-- 2. The new table.
-- ---------------------------------------------------------------------------

CREATE TABLE thr_messages (
    "organization_id"
        UUID NOT NULL,
    "id"
        UUID NOT NULL
        DEFAULT uuidv7(),
    "thread_id"
        UUID NOT NULL,
    -- The order of the history: assigned under the thread's row lock, so it is
    -- total and collision-free. NULL = queued: not part of the history yet.
    "position"
        BIGINT NULL,
    -- When the row entered the history. Never used for ordering: rows written
    -- in one transaction share now().
    "published_at"
        TIMESTAMPTZ NULL,
    "type"
        TEXT NOT NULL
        CHECK ("type" IN ('user', 'assistant', 'tool_result', 'event')),
    -- Existing FKs are inherited; no new cross-prefix FK is added.
    "account_id"
        UUID NULL
        REFERENCES idn_accounts (id),
    "agent_id"
        UUID NULL,
    -- One-level replies on DISCUSSION/SYSTEM threads (thr_messages_validate_parent).
    "parent_message_id"
        UUID NULL,
    "turn_id"
        UUID NULL,
    -- Tool results only: the call (inside the nearest preceding assistant row)
    -- this row answers. Not unique per thread: providers reuse call ids.
    "tool_call_id"
        TEXT NULL,
    "payload"
        JSONB NOT NULL,
    "redacted_at"
        TIMESTAMPTZ NULL,
    "created_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),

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
    CONSTRAINT thr_messages_tool_call_id CHECK (
        ("type" = 'tool_result') = ("tool_call_id" IS NOT NULL AND btrim("tool_call_id") <> '')
    ),
    CONSTRAINT thr_messages_published CHECK (
        ("position" IS NULL) = ("published_at" IS NULL)
    ),
    CONSTRAINT thr_messages_payload_shape CHECK (
        jsonb_typeof("payload") = 'object'
        AND ("payload" -> 'v') IS NOT NULL
        AND jsonb_typeof("payload" -> 'view') = 'object'
    ),
    -- Redaction is exactly "the provider part is gone".
    CONSTRAINT thr_messages_redaction CHECK (
        "redacted_at" IS NULL OR NOT ("payload" ? 'llm')
    )
);

CREATE UNIQUE INDEX thr_messages_thread_position_uidx
ON thr_messages ("organization_id", "thread_id", "position")
WHERE "position" IS NOT NULL;

-- Queued rows of a thread, oldest first.
CREATE INDEX thr_messages_queued_idx
ON thr_messages ("organization_id", "thread_id", "created_at")
WHERE "position" IS NULL;

CREATE INDEX thr_messages_parent_idx
ON thr_messages ("organization_id", "parent_message_id")
WHERE "parent_message_id" IS NOT NULL;

CREATE INDEX thr_messages_account_idx
ON thr_messages ("account_id")
WHERE "account_id" IS NOT NULL;

CREATE INDEX thr_messages_agent_idx
ON thr_messages ("organization_id", "agent_id")
WHERE "agent_id" IS NOT NULL;

CREATE INDEX thr_messages_tool_call_idx
ON thr_messages ("organization_id", "thread_id", "tool_call_id")
WHERE "tool_call_id" IS NOT NULL;

-- Thread state (current mode, current agent) is derived from the last state
-- event; this keeps that lookup an index probe instead of a history scan.
CREATE INDEX thr_messages_state_events_idx
ON thr_messages ("organization_id", "thread_id", (("payload" -> 'view') ->> 'kind'), "position" DESC)
WHERE "type" = 'event' AND (("payload" -> 'view') ->> 'kind') IN ('mode_changed', 'agent_switched', 'interrupt_requested');

-- The open turn (the newest published user row) is looked up on every agent
-- write through ThreadState; keep it an index probe.
CREATE INDEX thr_messages_user_rows_idx
ON thr_messages ("organization_id", "thread_id", "position" DESC)
WHERE "type" = 'user' AND "position" IS NOT NULL;

CREATE INDEX thr_messages_turn_idx
ON thr_messages ("organization_id", "thread_id", "turn_id")
WHERE "turn_id" IS NOT NULL;

ALTER TABLE thr_messages ENABLE ROW LEVEL SECURITY;

-- Forks: a thread whose history is its parent's rows up to forked_at_position,
-- then its own rows, which continue the numbering at forked_at_position + 1 so
-- a client sees one continuous sequence. Nothing is copied.
ALTER TABLE thr_threads
  ADD COLUMN "forked_from_thread_id" UUID NULL,
  ADD COLUMN "forked_at_position" BIGINT NULL,
  ADD CONSTRAINT thr_threads_fork_all_or_none CHECK (
    ("forked_from_thread_id" IS NULL) = ("forked_at_position" IS NULL)
  ),
  ADD CONSTRAINT thr_threads_fork_position CHECK (
    "forked_at_position" IS NULL OR "forked_at_position" > 0
  ),
  ADD FOREIGN KEY ("organization_id", "forked_from_thread_id")
    REFERENCES thr_threads ("organization_id", "id")
    ON DELETE RESTRICT;

-- ---------------------------------------------------------------------------
-- 3. Backfill, staged. Every old row and every old tool call becomes one or
--    more staged rows with a sort key; positions are numbered at the end.
-- ---------------------------------------------------------------------------

-- A tool result whose output is a JSON object with a string "card" key (e.g.
-- {"card":"plan_backlog",...}) is a rich card for humans: it goes to the view,
-- so it survives redaction and reaches /v2, which never exposes raw output.
CREATE FUNCTION pg_temp.card_of(output TEXT) RETURNS JSONB
LANGUAGE plpgsql IMMUTABLE AS $$
DECLARE
  j JSONB;
BEGIN
  IF output IS NULL OR left(btrim(output), 1) <> '{' THEN
    RETURN NULL;
  END IF;
  j := output::jsonb;
  IF jsonb_typeof(j -> 'card') = 'string' THEN
    RETURN j;
  END IF;
  RETURN NULL;
EXCEPTION WHEN others THEN
  RETURN NULL;
END
$$;

-- An ask (naoki_ask_user) shows its question and options to a person, so they
-- go to the call's view, where /v2 finds the pending ask. Same rule as
-- conversations.ParseAskInteraction: anything that would not decode there is
-- NULL here; kind is choice or confirm; allow_custom defaults to true.
CREATE FUNCTION pg_temp.interaction_of(tool TEXT, args JSONB) RETURNS JSONB
LANGUAGE plpgsql IMMUTABLE AS $$
DECLARE
  q TEXT;
  opts JSONB := '[]'::jsonb;
  o JSONB;
BEGIN
  IF tool IS DISTINCT FROM 'naoki_ask_user' OR jsonb_typeof(args) IS DISTINCT FROM 'object' THEN
    RETURN NULL;
  END IF;
  IF coalesce(jsonb_typeof(args -> 'question'), 'null') NOT IN ('string', 'null')
     OR coalesce(jsonb_typeof(args -> 'kind'), 'null') NOT IN ('string', 'null')
     OR coalesce(jsonb_typeof(args -> 'allow_custom'), 'null') NOT IN ('boolean', 'null')
     OR coalesce(jsonb_typeof(args -> 'options'), 'null') NOT IN ('array', 'null') THEN
    RETURN NULL;
  END IF;
  q := regexp_replace(coalesce(args ->> 'question', ''), '^\s+|\s+$', '', 'g');
  IF q = '' THEN
    RETURN NULL;
  END IF;
  IF jsonb_typeof(args -> 'options') = 'array' THEN
    FOR o IN SELECT value FROM jsonb_array_elements(args -> 'options') LOOP
      IF jsonb_typeof(o) <> 'string' THEN
        RETURN NULL;
      END IF;
      IF regexp_replace(o #>> '{}', '^\s+|\s+$', '', 'g') <> '' THEN
        opts := opts || to_jsonb(regexp_replace(o #>> '{}', '^\s+|\s+$', '', 'g'));
      END IF;
    END LOOP;
  END IF;
  RETURN jsonb_build_object(
    'kind', CASE WHEN args ->> 'kind' = 'choice' THEN 'choice' ELSE 'confirm' END,
    'question', q,
    'options', opts,
    'allowCustom', coalesce((args ->> 'allow_custom')::boolean, true));
END
$$;

-- Arguments were stored as TEXT; most are JSON, some are not. A value that does
-- not parse is kept as a JSON string, never dropped.
CREATE FUNCTION pg_temp.try_jsonb(t TEXT) RETURNS JSONB
LANGUAGE plpgsql IMMUTABLE AS $$
BEGIN
  IF t IS NULL OR btrim(t) = '' THEN
    RETURN '{}'::jsonb;
  END IF;
  RETURN t::jsonb;
EXCEPTION WHEN others THEN
  RETURN to_jsonb(t);
END
$$;

CREATE TEMP TABLE stage (
    organization_id   UUID NOT NULL,
    id                UUID NOT NULL,
    thread_id         UUID NOT NULL,
    -- sort key: k_pos (chat), k_pub + k_id (ticket), then k_sub inside a row
    queued            BOOLEAN NOT NULL,
    k_pos             BIGINT,
    k_pub             TIMESTAMPTZ,
    k_id              UUID NOT NULL,
    k_sub             INTEGER NOT NULL,
    published_at      TIMESTAMPTZ,
    type              TEXT NOT NULL,
    account_id        UUID,
    agent_id          UUID,
    parent_message_id UUID,
    -- the parent of the row this one came from: an interruption belongs to the
    -- same reply as the response it ended
    turn_hint         UUID,
    tool_call_id      TEXT,
    payload           JSONB NOT NULL,
    created_at        TIMESTAMPTZ NOT NULL
);

-- k_sub layout inside one old row: 0 the row itself · 1000000 the interruption
-- that ended it.

-- 3a. Chat rows (chat_role set; content in chat_content JSON). A chat assistant
--     row already held its whole response — reasoning and calls in the JSON —
--     so it maps to one assistant row. Chat rows have no published_at (since
--     2026-08-21) but are all in the history: published_at = created_at.
INSERT INTO stage
SELECT m.organization_id, m.id, m.thread_id,
       false, m.position, NULL, m.id, 0,
       m.created_at,
       CASE m.chat_role
         WHEN 'user' THEN 'user'
         WHEN 'assistant' THEN 'assistant'
         ELSE 'tool_result'
       END,
       m.account_id, m.agent_id, m.parent_message_id, m.parent_message_id,
       CASE WHEN m.chat_role = 'tool_result'
            THEN coalesce(nullif(m.chat_content ->> 'call_id', ''), m.tool_call_id) END,
       CASE m.chat_role
         WHEN 'user' THEN jsonb_build_object('v', 1,
           'view', jsonb_build_object('text', coalesce(m.chat_content ->> 'text', '')))
         WHEN 'assistant' THEN jsonb_strip_nulls(jsonb_build_object('v', 1,
           'view', jsonb_build_object('text', coalesce(m.chat_content ->> 'text', ''),
                                      'calls', coalesce(cc.view_calls, '[]'::jsonb)),
           'llm', CASE WHEN cc.llm_calls IS NOT NULL
                         OR coalesce(m.chat_content ->> 'reasoning_content', '') <> ''
                       THEN jsonb_strip_nulls(jsonb_build_object(
                              'reasoning', nullif(m.chat_content ->> 'reasoning_content', ''),
                              'calls', cc.llm_calls))
                  END))
         ELSE jsonb_build_object('v', 1,
           'view', jsonb_strip_nulls(jsonb_build_object(
             'preview', left(coalesce(m.chat_content ->> 'output', ''), 500),
             'error', nullif(m.chat_content ->> 'error', ''),
             'card', pg_temp.card_of(m.chat_content ->> 'output'))),
           'llm', jsonb_build_object('output', coalesce(m.chat_content ->> 'output', '')))
       END,
       m.created_at
FROM thr_messages_legacy m
LEFT JOIN LATERAL (
  SELECT jsonb_agg(jsonb_build_object(
           'id', tc.value ->> 'call_id',
           'name', coalesce(tc.value ->> 'tool_name', ''),
           'preview', '')
           || jsonb_strip_nulls(jsonb_build_object('interaction',
                pg_temp.interaction_of(tc.value ->> 'tool_name', tc.value -> 'arguments'))) ORDER BY tc.ord) AS view_calls,
         jsonb_agg(jsonb_strip_nulls(jsonb_build_object(
           'id', tc.value ->> 'call_id',
           'arguments', coalesce(tc.value -> 'arguments', '{}'::jsonb),
           'thoughtSignature', nullif(tc.value ->> 'thought_signature', ''))) ORDER BY tc.ord) AS llm_calls
  FROM jsonb_array_elements(
    CASE WHEN jsonb_typeof(m.chat_content -> 'tool_calls') = 'array'
         THEN m.chat_content -> 'tool_calls' ELSE '[]'::jsonb END
  ) WITH ORDINALITY AS tc(value, ord)
) cc ON m.chat_role = 'assistant'
WHERE m.chat_role IS NOT NULL;

-- 3b. Ticket rows (sessions, agentic, discussion, system): typed columns. An
--     agent row folds in its calls from the child table, in their stored order
--     (position, then id: the order the old repository read them).
INSERT INTO stage
SELECT m.organization_id, m.id, m.thread_id,
       m.published_at IS NULL, NULL, m.published_at, m.id, 0,
       m.published_at,
       CASE
         WHEN m.kind = 'tool_result' THEN 'tool_result'
         WHEN m.author = 'SYSTEM' THEN 'event'
         WHEN m.author = 'AGENT' THEN 'assistant'
         ELSE 'user'
       END,
       m.account_id, m.agent_id, m.parent_message_id, m.parent_message_id,
       CASE WHEN m.kind = 'tool_result' THEN m.tool_call_id END,
       CASE
         WHEN m.kind = 'tool_result' THEN jsonb_build_object('v', 1,
           'view', jsonb_strip_nulls(jsonb_build_object(
             'preview', m.message,
             'card', pg_temp.card_of(coalesce(m.llm_content, m.message)))),
           'llm', jsonb_build_object('output', coalesce(m.llm_content, m.message)))
         WHEN m.author = 'SYSTEM' THEN jsonb_build_object('v', 1,
           'view', jsonb_build_object('kind', 'notice', 'text', m.message))
         WHEN m.author = 'AGENT' THEN jsonb_strip_nulls(jsonb_build_object('v', 1,
           'view', jsonb_build_object('text', m.message,
                                      'calls', coalesce(tc.view_calls, '[]'::jsonb)),
           'llm', CASE WHEN tc.llm_calls IS NOT NULL
                       THEN jsonb_build_object('calls', tc.llm_calls) END))
         ELSE jsonb_build_object('v', 1,
           'view', jsonb_build_object('text', m.message))
       END,
       m.created_at
FROM thr_messages_legacy m
LEFT JOIN LATERAL (
  SELECT jsonb_agg(jsonb_build_object(
           'id', c.tool_call_id, 'name', c.name, 'preview', c.human_preview)
           || jsonb_strip_nulls(jsonb_build_object('interaction',
                pg_temp.interaction_of(c.name, pg_temp.try_jsonb(c.arguments))))
           ORDER BY c.position, c.tool_call_id) AS view_calls,
         jsonb_agg(jsonb_strip_nulls(jsonb_build_object(
           'id', c.tool_call_id,
           'arguments', pg_temp.try_jsonb(c.arguments),
           'thoughtSignature', nullif(c.thought_signature, '')))
           ORDER BY c.position, c.tool_call_id) AS llm_calls
  FROM thr_message_tool_calls_legacy c
  WHERE c.organization_id = m.organization_id AND c.message_id = m.id
) tc ON m.author = 'AGENT'
WHERE m.chat_role IS NULL;

-- 3c. Interruptions: the flag becomes the event that ended the turn.
INSERT INTO stage
SELECT m.organization_id, uuidv7(), m.thread_id,
       m.chat_role IS NULL AND m.published_at IS NULL,
       m.position, m.published_at, m.id, 1000000,
       CASE WHEN m.chat_role IS NOT NULL THEN m.created_at ELSE m.published_at END,
       'event', NULL, NULL, NULL, m.parent_message_id, NULL,
       jsonb_build_object('v', 1,
         'view', jsonb_build_object('kind', 'turn_ended', 'status', 'interrupted', 'stopReason', 'legacy')),
       m.created_at
FROM thr_messages_legacy m
WHERE m.interrupted;

-- ---------------------------------------------------------------------------
-- 4. Number positions in the old read order and derive turns.
--    A turn is everything after a user row up to the next one; its id is that
--    user row's id — except for replies, whose turn is their parent. Rows
--    before the first user row and outside any reply have no turn.
-- ---------------------------------------------------------------------------

INSERT INTO thr_messages (
    organization_id, id, thread_id, position, published_at, type, account_id,
    agent_id, parent_message_id, turn_id, tool_call_id, payload, created_at)
SELECT s.organization_id, s.id, s.thread_id,
       CASE WHEN s.queued THEN NULL ELSE s.pos END,
       CASE WHEN s.queued THEN NULL ELSE s.published_at END,
       s.type, s.account_id, s.agent_id, s.parent_message_id,
       -- user rows open a turn and notices belong to none; turn_ended belongs to
       -- the turn it closes. In DISCUSSION/SYSTEM threads work hangs under a
       -- parent message (stage, 2026-10-02: all 1,778 LOOP rows have one): the
       -- parent is the turn. Elsewhere the turn is opened by the last user row.
       CASE WHEN s.type = 'user'
                 OR (s.type = 'event' AND s.payload -> 'view' ->> 'kind' <> 'turn_ended')
            THEN NULL ELSE coalesce(s.turn_hint, s.turn_start) END,
       s.tool_call_id, s.payload, s.created_at
FROM (
  SELECT st.*,
         first_value(CASE WHEN st.type = 'user' THEN st.id END) OVER (
           PARTITION BY st.organization_id, st.thread_id, st.turn_grp
           ORDER BY st.pos) AS turn_start
  FROM (
    SELECT o.*,
           count(*) FILTER (WHERE o.type = 'user') OVER (
             PARTITION BY o.organization_id, o.thread_id ORDER BY o.pos) AS turn_grp
    FROM (
      SELECT x.*,
             row_number() OVER (
               PARTITION BY x.organization_id, x.thread_id
               ORDER BY x.queued, x.k_pos NULLS LAST, x.k_pub NULLS LAST, x.k_id, x.k_sub) AS pos
      FROM stage x
    ) o
  ) st
) s;

DROP TABLE stage;

-- Created only now: the trigger is BEFORE INSERT and looks the parent up, so
-- during a single-statement backfill a reply could be inserted before its
-- parent and fail. The legacy rows already passed the same trigger on the old
-- table. The function body resolves thr_messages by name at run time, so it
-- reads the new table.
CREATE TRIGGER thr_messages_validate_parent
  BEFORE INSERT OR UPDATE OF parent_message_id, thread_id ON thr_messages
  FOR EACH ROW
  EXECUTE FUNCTION thr_messages_validate_parent();

-- ---------------------------------------------------------------------------
-- 5. Re-point attachments and prove nothing was lost.
-- ---------------------------------------------------------------------------

ALTER TABLE thr_message_attachments
  ADD FOREIGN KEY ("organization_id", "message_id")
  REFERENCES thr_messages ("organization_id", "id")
  ON DELETE CASCADE;

DO $$
DECLARE
  old_rows   BIGINT;
  kept_rows  BIGINT;
  old_calls  BIGINT;
  chat_calls BIGINT;
  new_calls  BIGINT;
  old_int    BIGINT;
  new_int    BIGINT;
  orphan_att BIGINT;
  bad_calls  BIGINT;
BEGIN
  SELECT count(*) INTO old_rows FROM thr_messages_legacy;
  SELECT count(*) INTO kept_rows
  FROM thr_messages n JOIN thr_messages_legacy o
    ON o.organization_id = n.organization_id AND o.id = n.id;
  IF kept_rows <> old_rows THEN
    RAISE EXCEPTION 'backfill lost rows: % old, % kept with their id', old_rows, kept_rows;
  END IF;

  SELECT count(*) INTO old_calls FROM thr_message_tool_calls_legacy;
  SELECT coalesce(sum(jsonb_array_length(chat_content -> 'tool_calls')), 0) INTO chat_calls
  FROM thr_messages_legacy
  WHERE chat_role = 'assistant' AND jsonb_typeof(chat_content -> 'tool_calls') = 'array';
  SELECT coalesce(sum(jsonb_array_length(payload -> 'view' -> 'calls')), 0) INTO new_calls
  FROM thr_messages WHERE type = 'assistant';
  IF new_calls <> old_calls + chat_calls THEN
    RAISE EXCEPTION 'backfill tool calls: % child rows + % chat json = %, got %',
      old_calls, chat_calls, old_calls + chat_calls, new_calls;
  END IF;

  -- Every folded response lists the same calls on both sides, in order.
  SELECT count(*) INTO bad_calls
  FROM thr_messages n
  WHERE n.type = 'assistant'
    AND (SELECT coalesce(jsonb_agg(v.value ->> 'id' ORDER BY v.ord), '[]') FROM jsonb_array_elements(n.payload -> 'view' -> 'calls') WITH ORDINALITY v(value, ord))
        IS DISTINCT FROM
        (SELECT coalesce(jsonb_agg(l.value ->> 'id' ORDER BY l.ord), '[]') FROM jsonb_array_elements(coalesce(n.payload -> 'llm' -> 'calls', '[]')) WITH ORDINALITY l(value, ord));
  IF bad_calls <> 0 THEN
    RAISE EXCEPTION 'backfill: % responses list different calls in view and llm', bad_calls;
  END IF;

  -- Attachments now live only in thr_message_attachments. The chat path also
  -- copied them into chat_content; one that exists only there would be lost.
  SELECT count(*) INTO orphan_att
  FROM thr_messages_legacy m
  WHERE m.chat_role = 'user'
    AND jsonb_typeof(m.chat_content -> 'attachments') = 'array'
    AND jsonb_array_length(m.chat_content -> 'attachments') > 0
    AND NOT EXISTS (
      SELECT 1 FROM thr_message_attachments a
      WHERE a.organization_id = m.organization_id AND a.message_id = m.id);
  IF orphan_att <> 0 THEN
    RAISE EXCEPTION 'backfill would drop % chat attachments that exist only in chat_content', orphan_att;
  END IF;

  SELECT count(*) INTO old_int FROM thr_messages_legacy WHERE interrupted;
  SELECT count(*) INTO new_int FROM thr_messages
  WHERE type = 'event' AND payload -> 'view' ->> 'kind' = 'turn_ended';
  IF new_int <> old_int THEN
    RAISE EXCEPTION 'backfill interruptions: % flagged, % events', old_int, new_int;
  END IF;
END
$$;
