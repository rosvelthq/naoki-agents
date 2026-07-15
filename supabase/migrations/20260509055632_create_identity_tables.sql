-- RemoteId (rid / *_rid): identifier in an external system — not a local UUID FK.
--   idn_accounts.rid                          auth.users.id
--   vcs_*.installation_rid, account_rid, repository_rid   provider API ids
-- Local PK is id (UUID). Join organizational data on id; match upstream systems on rid / *_rid.

/**
 * idn_accounts
 */
CREATE TABLE idn_accounts (
    "id"
        UUID PRIMARY KEY
        DEFAULT uuidv7(),
    "rid" -- RemoteId → auth.users.id
        UUID NOT NULL,
    "name"
        TEXT NOT NULL,
    "created_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),
    "updated_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),
    "avatar_object_id" -- deferred FK → create_storage_tables
        UUID
);

ALTER TABLE idn_accounts ENABLE ROW LEVEL SECURITY;
