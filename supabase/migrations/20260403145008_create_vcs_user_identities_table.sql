-- OAuth identity per (account_id, provider). Tokens are for server use only.
CREATE TABLE vcs_user_identities (
    id                UUID   PRIMARY KEY DEFAULT gen_random_uuid(),
    account_id        UUID   NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    provider          TEXT   NOT NULL CHECK (provider IN ('GITHUB', 'GITLAB', 'BITBUCKET')),
    provider_user_id  BIGINT NOT NULL,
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
