CREATE TABLE organizations (
    id                        UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    name                      TEXT        NOT NULL,
    administrator_account_id  UUID        NOT NULL REFERENCES accounts (id),
    created_at                TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at                TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- RLS: no policies => deny-all for roles subject to RLS until policies are added.
ALTER TABLE organizations ENABLE ROW LEVEL SECURITY;
