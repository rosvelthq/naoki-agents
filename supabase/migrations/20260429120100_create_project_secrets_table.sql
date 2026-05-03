-- Per-project secret values referenced by WORKFLOWS.RUNTIME.SECRETS.
--
-- Cleartext is encrypted at rest with pgcrypto's pgp_sym_encrypt; the
-- key is held in Supabase Vault and identified by key_id so rotation
-- is possible without rewriting all rows. The key_id column is
-- adapter-managed text — the domain is unaware of the encryption
-- scheme.
--
-- Reads of cleartext happen ONLY server-side, only via the
-- ProjectSecretVault.Resolve port at job start. The list/metadata
-- projection does NOT include the ciphertext column. RLS is the
-- backstop: cleartext SELECT is denied to every role except the
-- service role used by the resolver (policy added when RLS lands
-- broadly across the schema).
--
-- Spec: .context/plan/IP-184/17-env-and-secrets.md
CREATE TABLE project_secrets (
    id          UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id  UUID        NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    name        TEXT        NOT NULL,
    reference   TEXT        NOT NULL,
    ciphertext  BYTEA       NOT NULL,
    key_id      TEXT        NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    rotated_at  TIMESTAMPTZ,
    UNIQUE (project_id, name),
    UNIQUE (project_id, reference)
);

-- RLS: no policies => deny-all for roles subject to RLS until policies are added.
ALTER TABLE project_secrets ENABLE ROW LEVEL SECURITY;
