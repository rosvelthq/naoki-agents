/**
 * invite_tokens: invitation links are bearer secrets. Storing only SHA-256 hex
 * (token_hash) limits damage from DB dumps; lookups hash the presented token.
 * Legacy plaintext values are backfilled then cleared from token.
 */
ALTER TABLE invite_tokens ADD COLUMN "token_hash" TEXT NULL;

UPDATE invite_tokens
SET "token_hash" = encode(extensions.digest("token", 'sha256'), 'hex')
WHERE "token" IS NOT NULL;

ALTER TABLE invite_tokens ADD CONSTRAINT invite_tokens_token_hash_key UNIQUE ("token_hash");

ALTER TABLE invite_tokens ALTER COLUMN "token" DROP NOT NULL;
UPDATE invite_tokens SET "token" = NULL;

ALTER TABLE invite_tokens ALTER COLUMN "token_hash" SET NOT NULL;
