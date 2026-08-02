/**
 * Tearing an environment down takes over a minute: the ECS task must stop, Cloud Map
 * must settle, and the security group can only go once the ENI is released. Without a
 * state for that window the row stayed RUNNING the whole time, so a destroy looked
 * like it had done nothing and the UI kept offering a preview that was on its way out.
 *
 * STOPPING is non-terminal on purpose: it still occupies the one-active-environment
 * -per-ticket slot, so a replacement cannot boot until the teardown finishes.
 */
ALTER TABLE orc_environments
    DROP CONSTRAINT orc_environments_status_check;

ALTER TABLE orc_environments
    ADD CONSTRAINT orc_environments_status_check
    CHECK ("status" IN ('PENDING','BOOTING','RUNNING','REBOOTING','STOPPING','STOPPED','ERROR'));
