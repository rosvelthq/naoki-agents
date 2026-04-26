-- OAuth identity per (account_id, provider). Tokens are for server-side use
-- only and must never leave the service boundary.
--
-- Naming convention: `account_id` (UUID) is the local Naoki account; the
-- provider-native user id uses the `_rid` suffix to make the boundary
-- between local and remote identifiers explicit.
--
-- TODO(security): access_token must move to envelope encryption (pgsodium
-- or app-layer KMS). Tracked separately — encryption is its own focused PR.
CREATE TABLE vcs_user_identities (
    id                UUID   PRIMARY KEY DEFAULT gen_random_uuid(),
    account_id        UUID   NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    provider          TEXT   NOT NULL CHECK (provider IN ('GITHUB', 'GITLAB', 'BITBUCKET')),
    account_rid       BIGINT NOT NULL,
    login             TEXT   NOT NULL,
    access_token      TEXT   NOT NULL,
    scopes            TEXT   NOT NULL DEFAULT '',
    token_expires_at  TIMESTAMPTZ,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (account_id, provider)
);

-- RLS: no policies => deny-all for roles subject to RLS until policies are added.
ALTER TABLE vcs_user_identities ENABLE ROW LEVEL SECURITY;
