CREATE TABLE projects (
    id               UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    name             TEXT        NOT NULL UNIQUE,
    organization_id  UUID        NOT NULL REFERENCES organizations (id),
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- RLS: no policies => deny-all for roles subject to RLS until policies are added.
ALTER TABLE projects ENABLE ROW LEVEL SECURITY;
