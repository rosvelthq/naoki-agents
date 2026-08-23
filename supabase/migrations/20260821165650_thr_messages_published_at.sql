-- Agent reading order for thr_messages.
-- created_at = when the row was persisted (enqueue / send).
-- published_at = when it enters the agent-visible transcript (NULL while queued inbound).

ALTER TABLE thr_messages
  ADD COLUMN IF NOT EXISTS "published_at" TIMESTAMPTZ NULL;

-- Existing rows and normal creates: published_at mirrors created_at.
UPDATE thr_messages
SET "published_at" = "created_at"
WHERE "published_at" IS NULL;

CREATE INDEX IF NOT EXISTS thr_messages_thread_published_idx
  ON thr_messages ("organization_id", "thread_id", "published_at", "id");
