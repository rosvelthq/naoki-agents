/**
 * sec_org_keys: one data key per organization, stored wrapped under a master
 * key that never leaves its keeper (AWS KMS, or a configured key on local and
 * self-hosted installs). Secrets of an organization are encrypted in the API
 * with its data key, so the key never reaches SQL and one organization's key
 * opens nothing of another's.
 *
 * Deleting an organization keeps its key: there is a grace period, and
 * destroying the key (which makes its secrets unreadable for good) is a
 * separate, explicit step recorded in destroy_after.
 */
CREATE TABLE sec_org_keys (
    "organization_id"
        UUID PRIMARY KEY
        REFERENCES org_organizations (id)
        ON DELETE RESTRICT,
    "wrapped_key"
        BYTEA NOT NULL,
    "wrapper"
        TEXT NOT NULL
        CHECK ("wrapper" IN ('aws-kms', 'local')),
    "key_ref"
        TEXT NOT NULL,
    "version"
        INT NOT NULL
        DEFAULT 1,
    "created_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),
    "destroy_after"
        TIMESTAMPTZ NULL
);

ALTER TABLE sec_org_keys ENABLE ROW LEVEL SECURITY;
