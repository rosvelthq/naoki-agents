-- vcs_naokifile_promotions.review_ticket_id — links a NAOKIFILE promotion to
-- the IN_REVIEW ticket that wraps its pull request.
-- Linear migration: no IF NOT EXISTS.
--
-- Nullable: promotions created before this column, and promotions whose ticket
-- could not be filed, simply carry no link.
--
-- Plain UUID with no FK, matching project_id / revision_id in this table:
-- ticket ids cross a bounded context and are not enforced at the database.
--
-- The column is what makes Publish idempotent — promote returns early once the
-- pull request is open, so without a durable link a failed ticket creation
-- could never be retried, and a repeated Publish could not tell that a ticket
-- already exists.

ALTER TABLE vcs_naokifile_promotions
    ADD COLUMN "review_ticket_id" UUID NULL;
