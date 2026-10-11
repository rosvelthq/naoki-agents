/**
 * vcs_identities: GitHub user tokens (ghu_) expire after eight hours and come
 * with a single-use refresh token. Keeping it (encrypted, like the access
 * token) lets the API renew the access token instead of failing until the
 * person reconnects GitHub.
 */
ALTER TABLE vcs_identities ADD COLUMN "refresh_token_cipher" BYTEA NULL;
ALTER TABLE vcs_identities ADD COLUMN "refresh_token_expires_at" TIMESTAMPTZ NULL;
