CREATE TABLE directives (
    id           UUID   PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id   UUID   NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    kind         TEXT   NOT NULL CHECK (
        kind IN ('COMMAND', 'CONVENTION', 'RULE', 'WORKFLOW', 'GUIDE')
    ),
    name         TEXT   NOT NULL,
    description  TEXT   NOT NULL,
    apply_rules  JSONB  NOT NULL,
    content      TEXT   NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (project_id, kind, name)
);

-- RLS: no policies => deny-all for roles subject to RLS until policies are added.
ALTER TABLE directives ENABLE ROW LEVEL SECURITY;
