-- Catalog of agents; tickets may reference via assigned_agent_id.
CREATE TABLE agents (
    id          UUID        PRIMARY KEY,
    name        TEXT        NOT NULL UNIQUE,
    description TEXT        NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- RLS: no policies => deny-all for roles subject to RLS until policies are added.
ALTER TABLE agents ENABLE ROW LEVEL SECURITY;
