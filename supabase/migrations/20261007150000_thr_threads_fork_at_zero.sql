-- A fork at position 0 keeps none of its parent's rows. "Undo to here" on the
-- first message of a session (forks S2) cuts there, and the child must still
-- record which thread it came from, so the parent link cannot require a row.
ALTER TABLE thr_threads
  DROP CONSTRAINT thr_threads_fork_position,
  ADD CONSTRAINT thr_threads_fork_position CHECK (
    "forked_at_position" IS NULL OR "forked_at_position" >= 0
  );
