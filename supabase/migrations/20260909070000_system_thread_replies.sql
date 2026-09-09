-- L-MSG-02: allow parent_message_id replies on SYSTEM threads (job transcript:
-- parent summary + agent-loop replies). DISCUSSION unchanged. Human POST remains
-- DISCUSSION-only via AllowsHumanMessageCreate.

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

  IF thread_type IS DISTINCT FROM 'DISCUSSION'
     AND thread_type IS DISTINCT FROM 'SYSTEM' THEN
    RAISE EXCEPTION 'replies are only allowed on DISCUSSION or SYSTEM threads'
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
