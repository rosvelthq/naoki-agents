/**
 * tkt_trackers
 */
CREATE TABLE tkt_trackers (
    "organization_id"
        UUID NOT NULL,
    "id"
        UUID NOT NULL
        DEFAULT uuidv7(),
    "project_id"
        UUID NOT NULL,
    "name"
        TEXT NOT NULL,
    "alias"
        TEXT NOT NULL,
    "integration"
        TEXT NOT NULL
        CHECK ("integration" IN ('INTERNAL', 'JIRA', 'LINEAR', 'GITHUB')),
    "created_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),
    "updated_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),

    PRIMARY KEY ("organization_id", "id"),
    FOREIGN KEY ("organization_id", "project_id")
        REFERENCES prj_projects ("organization_id", "id")
        ON DELETE CASCADE,
    UNIQUE ("organization_id", "project_id", "alias")
);

ALTER TABLE tkt_trackers ENABLE ROW LEVEL SECURITY;

/**
 * tkt_tickets
 */
CREATE TABLE tkt_tickets (
    "organization_id"
        UUID NOT NULL,
    "id"
        UUID NOT NULL
        DEFAULT uuidv7(),
    "ticket_tracker_id"
        UUID NOT NULL,
    "status"
        TEXT NOT NULL
        DEFAULT 'BACKLOG'
        CHECK ("status" IN (
            'BACKLOG',
            'TO_DO',
            'IN_PROGRESS',
            'IN_REVIEW',
            'BLOCKED',
            'DONE',
            'DELIVERED',
            'CANCELLED'
        )),
    "substatus"
        TEXT NOT NULL
        DEFAULT '',
    "agentic"
        TEXT NULL,
    "name"
        TEXT NOT NULL,
    "description"
        TEXT NOT NULL
        DEFAULT '',
    "priority"
        INTEGER NOT NULL
        DEFAULT 1,
    "creator_account_id"
        UUID NULL
        REFERENCES idn_accounts (id),
    "due_date"
        TIMESTAMPTZ NULL,
    "confidence"
        INTEGER NULL
        CHECK (
            "confidence" IS NULL
            OR ("confidence" >= 0 AND "confidence" <= 100)
        ),
    "effort"
        TEXT NULL
        CHECK (
            "effort" IS NULL
            OR "effort" IN ('LIGHT', 'MODERATE', 'HEAVY')
        ),
    "purpose"
        TEXT NULL
        CHECK ("purpose" IN ('IMPLEMENTATION', 'INVESTIGATION')),
    "created_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),
    "updated_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),
    "kind"
        TEXT NOT NULL
        DEFAULT 'STANDARD'
        CHECK ("kind" IN ('STANDARD', 'INTERACTIVE')),
    "active_value_target"
        TEXT NOT NULL
        DEFAULT 'development'
        CHECK ("active_value_target" IN ('development', 'preview', 'production')),
    "active_run_mode"
        TEXT NOT NULL
        DEFAULT 'run'
        CHECK ("active_run_mode" IN ('run', 'build_start')),

    PRIMARY KEY ("organization_id", "id"),
    FOREIGN KEY ("organization_id", "ticket_tracker_id")
        REFERENCES tkt_trackers ("organization_id", "id")
        ON DELETE CASCADE,
    CONSTRAINT tkt_tickets_agentic_check CHECK (
        ("status" = 'BACKLOG' AND "agentic" IS NULL)
        OR ("status" = 'TO_DO' AND (
            "agentic" IS NULL
            OR "agentic" IN (
                'QUEUED',
                'RETURNED',
                'REEVALUATING',
                'EVALUATING',
                'EVALUATED'
            )
        ))
        OR ("status" = 'IN_PROGRESS' AND (
            "agentic" IS NULL OR "agentic" = 'RUNNING'
        ))
        OR ("status" = 'IN_REVIEW' AND (
            "agentic" IS NULL
            OR "agentic" IN (
                'QUEUED',
                'REVIEWING',
                'INDETERMINATED',
                'APPROVED',
                'REJECTED',
                'MERGE_FAILED',
                'REVIEW_FAILED'
            )
        ))
        OR ("status" = 'BLOCKED' AND (
            "agentic" IS NULL
            OR "agentic" IN (
                'AMBIGUOUS',
                'COMPLEX',
                'DECOMPOSING',
                'UNWORKABLE',
                'DEPENDENCY',
                'PROACTIVE'
            )
        ))
        OR ("status" = 'DONE' AND (
            "agentic" IS NULL OR "agentic" = 'AUTOMATIC'
        ))
        OR ("status" = 'DELIVERED' AND (
            "agentic" IS NULL OR "agentic" = 'AUTOMATIC'
        ))
        OR ("status" = 'CANCELLED' AND "agentic" IS NULL)
    )
);

CREATE INDEX idx_tkt_tickets_org_tracker
ON tkt_tickets ("organization_id", "ticket_tracker_id");

CREATE INDEX idx_tkt_tickets_org_tracker_status
ON tkt_tickets ("organization_id", "ticket_tracker_id", "status");

CREATE INDEX idx_tkt_tickets_creator
ON tkt_tickets ("creator_account_id")
WHERE "creator_account_id" IS NOT NULL;

CREATE INDEX idx_tkt_tickets_org_kind_status
ON tkt_tickets ("organization_id", "kind", "status");

ALTER TABLE tkt_tickets ENABLE ROW LEVEL SECURITY;

/**
 * tkt_ticket_agents
 */
CREATE TABLE tkt_ticket_agents (
    "organization_id"
        UUID NOT NULL
        REFERENCES org_organizations (id)
        ON DELETE CASCADE,
    "id"
        UUID NOT NULL
        DEFAULT uuidv7(),
    "ticket_id"
        UUID NOT NULL,
    "agent_id"
        UUID NOT NULL,
    "created_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),

    PRIMARY KEY ("organization_id", "id"),
    FOREIGN KEY ("organization_id", "ticket_id")
        REFERENCES tkt_tickets ("organization_id", "id")
        ON DELETE CASCADE,
    FOREIGN KEY ("organization_id", "agent_id")
        REFERENCES org_agents ("organization_id", "id")
        ON DELETE CASCADE,
    UNIQUE ("organization_id", "ticket_id")
);

CREATE INDEX tkt_ticket_agents_organization_id_idx
ON tkt_ticket_agents ("organization_id");

CREATE INDEX tkt_ticket_agents_ticket_id_idx
ON tkt_ticket_agents ("organization_id", "ticket_id");

CREATE INDEX tkt_ticket_agents_agent_id_idx
ON tkt_ticket_agents ("organization_id", "agent_id");

ALTER TABLE tkt_ticket_agents ENABLE ROW LEVEL SECURITY;

/**
 * tkt_labels
 */
CREATE TABLE tkt_labels (
    "organization_id"
        UUID NOT NULL,
    "ticket_id"
        UUID NOT NULL,
    "label"
        TEXT NOT NULL,
    "created_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),

    PRIMARY KEY ("organization_id", "ticket_id", "label"),
    FOREIGN KEY ("organization_id", "ticket_id")
        REFERENCES tkt_tickets ("organization_id", "id")
        ON DELETE CASCADE
);

ALTER TABLE tkt_labels ENABLE ROW LEVEL SECURITY;

/**
 * tkt_relations
 */
CREATE TABLE tkt_relations (
    "organization_id"
        UUID NOT NULL,
    "id"
        UUID NOT NULL
        DEFAULT uuidv7(),
    "from_ticket_id"
        UUID NOT NULL,
    "to_ticket_id"
        UUID NOT NULL,
    "type"
        TEXT NOT NULL
        CHECK ("type" IN ('CHILD_OF', 'BLOCKED_BY')),
    "created_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),

    PRIMARY KEY ("organization_id", "id"),
    FOREIGN KEY ("organization_id", "from_ticket_id")
        REFERENCES tkt_tickets ("organization_id", "id")
        ON DELETE CASCADE,
    FOREIGN KEY ("organization_id", "to_ticket_id")
        REFERENCES tkt_tickets ("organization_id", "id")
        ON DELETE CASCADE,
    UNIQUE ("organization_id", "from_ticket_id", "to_ticket_id", "type")
);

CREATE INDEX idx_tkt_relations_from
ON tkt_relations ("organization_id", "from_ticket_id");

CREATE INDEX idx_tkt_relations_to
ON tkt_relations ("organization_id", "to_ticket_id");

ALTER TABLE tkt_relations ENABLE ROW LEVEL SECURITY;

/**
 * tkt_threads
 */
CREATE TABLE tkt_threads (
    "organization_id"
        UUID NOT NULL,
    "id"
        UUID NOT NULL
        DEFAULT uuidv7(),
    "ticket_id"
        UUID NOT NULL,
    "type"
        TEXT NOT NULL
        CHECK ("type" IN (
            'DISCUSSION',
            'WORKLOG',
            'REVIEW',
            'SYSTEM',
            'CHAT'
        )),
    "created_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),

    PRIMARY KEY ("organization_id", "id"),
    FOREIGN KEY ("organization_id", "ticket_id")
        REFERENCES tkt_tickets ("organization_id", "id")
        ON DELETE CASCADE
);

CREATE INDEX idx_tkt_threads_ticket
ON tkt_threads ("organization_id", "ticket_id");

ALTER TABLE tkt_threads ENABLE ROW LEVEL SECURITY;

/**
 * tkt_messages
 */
CREATE TABLE tkt_messages (
    "organization_id"
        UUID NOT NULL,
    "id"
        UUID NOT NULL
        DEFAULT uuidv7(),
    "ticket_thread_id"
        UUID NOT NULL,
    "account_id"
        UUID NULL
        REFERENCES idn_accounts (id),
    "author"
        TEXT NOT NULL
        CHECK ("author" IN ('USER', 'AGENT', 'SYSTEM')),
    "message"
        TEXT NOT NULL,
    "created_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),

    PRIMARY KEY ("organization_id", "id"),
    FOREIGN KEY ("organization_id", "ticket_thread_id")
        REFERENCES tkt_threads ("organization_id", "id")
        ON DELETE CASCADE
);

CREATE INDEX idx_tkt_messages_thread
ON tkt_messages ("organization_id", "ticket_thread_id");

CREATE INDEX idx_tkt_messages_account
ON tkt_messages ("account_id")
WHERE "account_id" IS NOT NULL;

ALTER TABLE tkt_messages ENABLE ROW LEVEL SECURITY;

/**
 * tkt_events
 */
CREATE TABLE tkt_events (
    "organization_id"
        UUID NOT NULL,
    "id"
        UUID NOT NULL
        DEFAULT uuidv7(),
    "ticket_id"
        UUID NOT NULL,
    "job_id"
        UUID NULL,
    "kind"
        TEXT NOT NULL,
    "status"
        TEXT NOT NULL
        CHECK ("status" IN ('SUCCEEDED', 'FAILED', 'INFO')),
    "payload"
        JSONB NOT NULL
        DEFAULT '{}'::jsonb,
    "created_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),

    PRIMARY KEY ("organization_id", "id"),
    FOREIGN KEY ("organization_id", "ticket_id")
        REFERENCES tkt_tickets ("organization_id", "id")
        ON DELETE CASCADE
);

CREATE INDEX idx_tkt_events_ticket
ON tkt_events ("organization_id", "ticket_id", "created_at" DESC);

CREATE INDEX idx_tkt_events_ticket_kind
ON tkt_events ("organization_id", "ticket_id", "kind", "created_at" DESC);

CREATE INDEX idx_tkt_events_job_id
ON tkt_events ("job_id")
WHERE "job_id" IS NOT NULL;

ALTER TABLE tkt_events ENABLE ROW LEVEL SECURITY;

/**
 * tkt_ticket_members
 *
 * People (organization/project members) assigned to a ticket. Unlike
 * tkt_ticket_agents (one agent per ticket, drives automated execution),
 * a ticket may have N member assignees and they never trigger jobs.
 */
CREATE TABLE tkt_ticket_members (
    "organization_id"
        UUID NOT NULL
        REFERENCES org_organizations (id)
        ON DELETE CASCADE,
    "id"
        UUID NOT NULL
        DEFAULT uuidv7(),
    "ticket_id"
        UUID NOT NULL,
    "account_id"
        UUID NOT NULL
        REFERENCES idn_accounts (id)
        ON DELETE CASCADE,
    "created_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),

    PRIMARY KEY ("organization_id", "id"),
    FOREIGN KEY ("organization_id", "ticket_id")
        REFERENCES tkt_tickets ("organization_id", "id")
        ON DELETE CASCADE,
    UNIQUE ("organization_id", "ticket_id", "account_id")
);

CREATE INDEX tkt_ticket_members_organization_id_idx
ON tkt_ticket_members ("organization_id");

CREATE INDEX tkt_ticket_members_ticket_id_idx
ON tkt_ticket_members ("organization_id", "ticket_id");

CREATE INDEX tkt_ticket_members_account_id_idx
ON tkt_ticket_members ("account_id");

ALTER TABLE tkt_ticket_members ENABLE ROW LEVEL SECURITY;

/**
 * tkt_session_state
 *
 * 1:1 lease + turn counter for INTERACTIVE tickets (chat as ticket).
 */
CREATE TABLE tkt_session_state (
    "organization_id"
        UUID NOT NULL,
    "ticket_id"
        UUID NOT NULL,
    "current_send_id"
        UUID NULL,
    "current_send_account_id"
        UUID NULL
        REFERENCES idn_accounts (id)
        ON DELETE SET NULL,
    "current_send_started_at"
        TIMESTAMPTZ NULL,
    "turn_count"
        INTEGER NOT NULL
        DEFAULT 0
        CHECK ("turn_count" >= 0),
    "chat_thread_id"
        UUID NULL,
    "worklog_thread_id"
        UUID NULL,
    "created_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),
    "updated_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),

    PRIMARY KEY ("organization_id", "ticket_id"),
    FOREIGN KEY ("organization_id", "ticket_id")
        REFERENCES tkt_tickets ("organization_id", "id")
        ON DELETE CASCADE,
    CONSTRAINT tkt_session_state_lease_all_or_none CHECK (
        (
            "current_send_id" IS NULL
            AND "current_send_account_id" IS NULL
            AND "current_send_started_at" IS NULL
        )
        OR (
            "current_send_id" IS NOT NULL
            AND "current_send_account_id" IS NOT NULL
            AND "current_send_started_at" IS NOT NULL
        )
    )
);

ALTER TABLE tkt_session_state ENABLE ROW LEVEL SECURITY;
