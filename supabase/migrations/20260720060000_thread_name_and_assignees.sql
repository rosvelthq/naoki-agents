/**
 * Threads gain a display name and an assigned agent.
 *
 * Rebased onto the thr_ module (unify_threads_as_sot): threads now live in
 * thr_threads and member (person) assignees use thr_thread_members, so this
 * migration only adds the two thread-level columns.
 *
 * - "name": optional label shown on the thread tab (falls back to the type
 *   label when empty).
 * - "assigned_agent_id": the single agent a thread's messages route to,
 *   mirroring a ticket's assigned agent.
 */

ALTER TABLE thr_threads
    ADD COLUMN "name" TEXT,
    ADD COLUMN "assigned_agent_id" UUID;
