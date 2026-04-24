-- accounts.id is a soft reference to auth.users (no FK constraint).
CREATE TABLE accounts (
    id          UUID        PRIMARY KEY,
    name        TEXT        NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- RLS: no policies => deny-all for roles subject to RLS until policies are added.
ALTER TABLE accounts ENABLE ROW LEVEL SECURITY;
