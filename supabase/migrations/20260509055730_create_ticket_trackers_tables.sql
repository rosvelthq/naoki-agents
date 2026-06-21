-- Tickets resolve their project via tracker.project_id (one FK hop) —
-- a tracker pins exactly one project.
/**
 * tkt_trackers
 */
CREATE TABLE tkt_trackers (
    id           UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id   UUID        NOT NULL REFERENCES prj_projects (id) ON DELETE CASCADE,
    name         TEXT        NOT NULL,
    alias        TEXT        NOT NULL,
    integration  TEXT        NOT NULL CHECK (integration IN ('INTERNAL', 'JIRA', 'LINEAR', 'GITHUB')),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (project_id, alias)
);

ALTER TABLE tkt_trackers ENABLE ROW LEVEL SECURITY;

/**
 * tkt_tickets
 */
CREATE TABLE tkt_tickets (
    id                 UUID    PRIMARY KEY DEFAULT gen_random_uuid(),
    ticket_tracker_id  UUID    NOT NULL REFERENCES tkt_trackers (id) ON DELETE CASCADE,
    status             TEXT    NOT NULL DEFAULT 'BACKLOG' CHECK (
        status IN ('BACKLOG', 'TO_DO', 'IN_PROGRESS', 'IN_REVIEW',
                   'BLOCKED', 'DONE', 'DELIVERED', 'CANCELLED')
    ),
    substatus          TEXT    NOT NULL DEFAULT '',
    agentic            TEXT    NULL,
    name               TEXT    NOT NULL,
    description        TEXT    NOT NULL DEFAULT '',
    priority           INTEGER NOT NULL DEFAULT 1,
    creator_account_id UUID    REFERENCES idn_accounts (id),
    due_date           TIMESTAMPTZ,
    confidence         INTEGER NULL
        CHECK (confidence IS NULL OR (confidence >= 0 AND confidence <= 100)),
    complexity         TEXT    NULL
        CHECK (
            complexity IS NULL
            OR complexity IN ('SIMPLE', 'STANDARD', 'COMPLEX')
        ),
    purpose            TEXT    NULL
        CHECK (purpose IN ('IMPLEMENTATION', 'INVESTIGATION')),
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT tkt_tickets_agentic_check CHECK (
        (status = 'BACKLOG'     AND agentic IS NULL) OR
        (status = 'TO_DO'       AND (agentic IS NULL OR agentic IN
            ('QUEUED','RETURNED','REEVALUATING','EVALUATING','EVALUATED'))) OR
        (status = 'IN_PROGRESS' AND (agentic IS NULL OR agentic = 'RUNNING')) OR
        (status = 'IN_REVIEW'   AND (agentic IS NULL OR agentic IN
            ('QUEUED','REVIEWING','INDETERMINATED','APPROVED','REJECTED',
             'MERGE_FAILED','REVIEW_FAILED'))) OR
        (status = 'BLOCKED'     AND (agentic IS NULL OR agentic IN
            ('AMBIGUOUS','COMPLEX','DECOMPOSING','UNWORKABLE','DEPENDENCY','PROACTIVE'))) OR
        (status = 'DONE'        AND (agentic IS NULL OR agentic = 'AUTOMATIC')) OR
        (status = 'DELIVERED'   AND (agentic IS NULL OR agentic = 'AUTOMATIC')) OR
        (status = 'CANCELLED'   AND agentic IS NULL)
    )
);

CREATE INDEX idx_tkt_tickets_tracker ON tkt_tickets (ticket_tracker_id);
CREATE INDEX idx_tkt_tickets_status ON tkt_tickets (ticket_tracker_id, status);
ALTER TABLE tkt_tickets ENABLE ROW LEVEL SECURITY;

/**
 * tkt_ticket_agents — ticket assignment to org catalog agents (v1: one per ticket).
 */
CREATE TABLE tkt_ticket_agents (
    id               UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id  UUID        NOT NULL REFERENCES org_organizations (id) ON DELETE CASCADE,
    ticket_id        UUID        NOT NULL REFERENCES tkt_tickets (id) ON DELETE CASCADE,
    agent_id         UUID        NOT NULL REFERENCES org_agents (id) ON DELETE CASCADE,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (ticket_id)
);

ALTER TABLE tkt_ticket_agents ENABLE ROW LEVEL SECURITY;

CREATE INDEX tkt_ticket_agents_organization_id_idx
    ON tkt_ticket_agents (organization_id);

CREATE INDEX tkt_ticket_agents_ticket_id_idx
    ON tkt_ticket_agents (ticket_id);

CREATE INDEX tkt_ticket_agents_agent_id_idx
    ON tkt_ticket_agents (agent_id);

/**
 * tkt_labels
 */
CREATE TABLE tkt_labels (
    ticket_id  UUID        NOT NULL REFERENCES tkt_tickets (id) ON DELETE CASCADE,
    label      TEXT        NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (ticket_id, label)
);

ALTER TABLE tkt_labels ENABLE ROW LEVEL SECURITY;

/**
 * tkt_relations
 */
CREATE TABLE tkt_relations (
    id              UUID   PRIMARY KEY DEFAULT gen_random_uuid(),
    from_ticket_id  UUID   NOT NULL REFERENCES tkt_tickets (id) ON DELETE CASCADE,
    to_ticket_id    UUID   NOT NULL REFERENCES tkt_tickets (id) ON DELETE CASCADE,
    type            TEXT   NOT NULL CHECK (type IN ('CHILD_OF', 'BLOCKED_BY')),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (from_ticket_id, to_ticket_id, type)
);

CREATE INDEX idx_tkt_relations_from ON tkt_relations (from_ticket_id);
CREATE INDEX idx_tkt_relations_to ON tkt_relations (to_ticket_id);

ALTER TABLE tkt_relations ENABLE ROW LEVEL SECURITY;

/**
 * tkt_threads
 */
CREATE TABLE tkt_threads (
    id         UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    ticket_id  UUID        NOT NULL REFERENCES tkt_tickets (id) ON DELETE CASCADE,
    type       TEXT        NOT NULL CHECK (type IN ('DISCUSSION', 'WORKLOG', 'REVIEW', 'SYSTEM', 'CHAT')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_tkt_threads_ticket ON tkt_threads (ticket_id);

ALTER TABLE tkt_threads ENABLE ROW LEVEL SECURITY;

/**
 * tkt_messages
 */
CREATE TABLE tkt_messages (
    id                UUID   PRIMARY KEY DEFAULT gen_random_uuid(),
    ticket_thread_id  UUID   NOT NULL REFERENCES tkt_threads (id) ON DELETE CASCADE,
    account_id        UUID   REFERENCES idn_accounts (id),
    author            TEXT   NOT NULL CHECK (author IN ('USER', 'AGENT', 'SYSTEM')),
    message           TEXT   NOT NULL,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_tkt_messages_thread ON tkt_messages (ticket_thread_id);

ALTER TABLE tkt_messages ENABLE ROW LEVEL SECURITY;

-- Append-only structured event log per ticket. Replaces the per-kind audit
-- tables (evaluations, executions, decompositions, code_reviews,
-- execution_workspaces) — payload shape is keyed by `kind`.
/**
 * tkt_events
 */
CREATE TABLE tkt_events (
    id          UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    ticket_id   UUID        NOT NULL REFERENCES tkt_tickets (id) ON DELETE CASCADE,
    job_id      UUID        NULL,
    kind        TEXT        NOT NULL,
    status      TEXT        NOT NULL CHECK (status IN ('SUCCEEDED', 'FAILED', 'INFO')),
    payload     JSONB       NOT NULL DEFAULT '{}'::jsonb,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_tkt_events_ticket
    ON tkt_events (ticket_id, created_at DESC);
CREATE INDEX idx_tkt_events_ticket_kind
    ON tkt_events (ticket_id, kind, created_at DESC);
CREATE INDEX idx_tkt_events_job_id
    ON tkt_events (job_id)
    WHERE job_id IS NOT NULL;

ALTER TABLE tkt_events ENABLE ROW LEVEL SECURITY;
