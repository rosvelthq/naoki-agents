/**
 * vcs_identities: the user's OAuth access token moves to pgp_sym_encrypt
 * ciphertext under INTERNAL__SECRETS__PROJECT__KEY, like the other vault
 * secrets. The key never reaches SQL, so the API encrypts rows still holding
 * plaintext when it boots; a later migration drops `access_token`.
 */
ALTER TABLE vcs_identities ADD COLUMN "access_token_cipher" BYTEA NULL;
ALTER TABLE vcs_identities ALTER COLUMN "access_token" DROP NOT NULL;
