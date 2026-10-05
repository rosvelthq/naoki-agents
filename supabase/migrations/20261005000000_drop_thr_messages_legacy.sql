-- Drops the pre-flat history tables that 20261003000000 kept as a rollback.
-- Nothing reads them since L12 (#347): no code, view, policy, publication or
-- trigger references them (inventory in the thread-history-model task).
-- Applied only after the stage smoke test on the L12 binary.
--
-- tool_calls first: it has an FK to thr_messages_legacy. Dropping the tables
-- takes their *_legacy indexes, CHECK/FK constraints and column comments with
-- them. thr_messages_validate_parent() stays: the new thr_messages uses it.
DROP TABLE thr_message_tool_calls_legacy;
DROP TABLE thr_messages_legacy;
