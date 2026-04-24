-- Ticket sources per organization.
CREATE TABLE ticket_trackers (
    id               UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id  UUID        NOT NULL REFERENCES organizations (id),
    name             TEXT        NOT NULL,
    alias            TEXT        NOT NULL,
    integration      TEXT        NOT NULL CHECK (integration IN ('INTERNAL', 'JIRA', 'LINEAR', 'GITHUB')),
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (organization_id, alias)
);

-- RLS: no policies => deny-all for roles subject to RLS until policies are added.
ALTER TABLE ticket_trackers ENABLE ROW LEVEL SECURITY;
