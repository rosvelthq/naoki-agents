-- idn_accounts.rid is a soft reference to auth.users (no FK constraint).
CREATE TABLE idn_accounts (
    id            UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    rid           UUID        NOT NULL,
    name          TEXT        NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

ALTER TABLE idn_accounts ENABLE ROW LEVEL SECURITY;
