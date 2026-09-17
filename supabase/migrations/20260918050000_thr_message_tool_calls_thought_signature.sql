-- Persist Gemini thought signatures on assistant tool_calls so history
-- reload / HITL resume can replay functionCall parts without 400s.

ALTER TABLE thr_message_tool_calls
  ADD COLUMN thought_signature TEXT NOT NULL DEFAULT '';

COMMENT ON COLUMN thr_message_tool_calls.thought_signature IS
  'Opaque provider state (Gemini thoughtSignature) for functionCall round-trip. Empty when absent.';
