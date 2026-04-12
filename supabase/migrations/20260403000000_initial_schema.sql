-- Initial schema: all tables with RLS deny-all.
-- accounts.id is a soft reference to auth.users (no FK constraint).

-- ------------------------------------------------
-- Accounts (soft reference to auth.users)
-- ------------------------------------------------
CREATE TABLE accounts (
    id UUID PRIMARY KEY,  -- matches auth.users.id, no FK
    name TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

ALTER TABLE accounts ENABLE ROW LEVEL SECURITY;

-- ------------------------------------------------
-- Organizations
-- ------------------------------------------------
CREATE TABLE organizations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT NOT NULL,
    administrator_account_id UUID NOT NULL REFERENCES accounts (id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

ALTER TABLE organizations ENABLE ROW LEVEL SECURITY;

-- ------------------------------------------------
-- Account-Organization membership (N:N)
-- ------------------------------------------------
CREATE TABLE account_organizations (
    account_id UUID NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    organization_id UUID NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (account_id, organization_id)
);

ALTER TABLE account_organizations ENABLE ROW LEVEL SECURITY;

-- ------------------------------------------------
-- Projects
-- ------------------------------------------------
CREATE TABLE projects (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT NOT NULL UNIQUE,
    base_branch TEXT NOT NULL DEFAULT 'main',
    organization_id UUID NOT NULL REFERENCES organizations (id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

ALTER TABLE projects ENABLE ROW LEVEL SECURITY;

-- ------------------------------------------------
-- Repositories
-- ------------------------------------------------
CREATE TABLE repositories (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id UUID NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    local_path TEXT NOT NULL,
    remote TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

ALTER TABLE repositories ENABLE ROW LEVEL SECURITY;

-- ------------------------------------------------
-- Ticket trackers (organization-scoped)
-- ------------------------------------------------
CREATE TABLE ticket_trackers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations (id),
    name TEXT NOT NULL,
    alias TEXT NOT NULL,
    integration TEXT NOT NULL CHECK (integration IN ('INTERNAL', 'JIRA', 'LINEAR', 'GITHUB')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (organization_id, alias)
);

ALTER TABLE ticket_trackers ENABLE ROW LEVEL SECURITY;

-- ------------------------------------------------
-- Tickets
-- ------------------------------------------------
CREATE TABLE tickets (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    ticket_tracker_id UUID NOT NULL REFERENCES ticket_trackers (id) ON DELETE CASCADE,
    status TEXT NOT NULL DEFAULT 'BACKLOG' CHECK (
        status IN ('BACKLOG', 'TODO', 'DOING', 'REVIEWING', 'BLOCKED', 'DONE', 'CANCELLED')
    ),
    substatus TEXT NOT NULL DEFAULT '',
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    priority INTEGER NOT NULL DEFAULT 1,
    creator_account_id UUID REFERENCES accounts (id),
    due_date TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_tickets_tracker ON tickets (ticket_tracker_id);
CREATE INDEX idx_tickets_status ON tickets (ticket_tracker_id, status);

ALTER TABLE tickets ENABLE ROW LEVEL SECURITY;

-- ------------------------------------------------
-- Ticket labels
-- ------------------------------------------------
CREATE TABLE ticket_labels (
    ticket_id UUID NOT NULL REFERENCES tickets (id) ON DELETE CASCADE,
    label TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (ticket_id, label)
);

ALTER TABLE ticket_labels ENABLE ROW LEVEL SECURITY;

-- ------------------------------------------------
-- Ticket relations
-- ------------------------------------------------
CREATE TABLE ticket_relations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    from_ticket_id UUID NOT NULL REFERENCES tickets (id) ON DELETE CASCADE,
    to_ticket_id UUID NOT NULL REFERENCES tickets (id) ON DELETE CASCADE,
    type TEXT NOT NULL CHECK (type IN ('CHILD_OF', 'BLOCKED_BY')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (from_ticket_id, to_ticket_id, type)
);

CREATE INDEX idx_ticket_relations_from ON ticket_relations (from_ticket_id);
CREATE INDEX idx_ticket_relations_to ON ticket_relations (to_ticket_id);

ALTER TABLE ticket_relations ENABLE ROW LEVEL SECURITY;

-- ------------------------------------------------
-- Ticket threads
-- ------------------------------------------------
CREATE TABLE ticket_threads (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    ticket_id UUID NOT NULL REFERENCES tickets (id) ON DELETE CASCADE,
    type TEXT NOT NULL CHECK (type IN ('DISCUSSION', 'WORKLOG', 'REVIEW', 'SYSTEM', 'CHAT')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_ticket_threads_ticket ON ticket_threads (ticket_id);

ALTER TABLE ticket_threads ENABLE ROW LEVEL SECURITY;

-- ------------------------------------------------
-- Ticket thread messages
-- ------------------------------------------------
CREATE TABLE ticket_thread_messages (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    ticket_thread_id UUID NOT NULL REFERENCES ticket_threads (id) ON DELETE CASCADE,
    account_id UUID REFERENCES accounts (id),
    author TEXT NOT NULL CHECK (author IN ('USER', 'AGENT', 'SYSTEM')),
    message TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_ticket_thread_messages_thread ON ticket_thread_messages (ticket_thread_id);

ALTER TABLE ticket_thread_messages ENABLE ROW LEVEL SECURITY;

-- ------------------------------------------------
-- Directives
-- ------------------------------------------------
CREATE TABLE directives (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id UUID NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    kind TEXT NOT NULL CHECK (
        kind IN ('COMMAND', 'CONVENTION', 'RULE', 'WORKFLOW', 'GUIDE')
    ),
    name TEXT NOT NULL,
    description TEXT NOT NULL,
    apply_rules JSONB NOT NULL,
    content TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (project_id, kind, name)
);

ALTER TABLE directives ENABLE ROW LEVEL SECURITY;

-- ------------------------------------------------
-- Jobs
-- ------------------------------------------------
CREATE TABLE jobs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    ticket_id UUID NOT NULL REFERENCES tickets (id) ON DELETE CASCADE,
    project_id UUID NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    status TEXT NOT NULL DEFAULT 'pending',
    phase TEXT NOT NULL DEFAULT 'ingestion',
    priority INTEGER NOT NULL DEFAULT 0,
    complexity_tier TEXT NOT NULL DEFAULT 'simple',
    escalation_count INTEGER NOT NULL DEFAULT 0,
    failure_count INTEGER NOT NULL DEFAULT 0,
    tokens_used INTEGER NOT NULL DEFAULT 0,
    retry_count INTEGER NOT NULL DEFAULT 0,
    locked_by TEXT,
    locked_at TIMESTAMPTZ,
    return_reason TEXT,
    error TEXT,
    repository_ids JSONB NOT NULL DEFAULT '[]',
    parent_job_id UUID REFERENCES jobs (id),
    started_at TIMESTAMPTZ,
    completed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Only one active root job per ticket (sub-jobs excluded).
CREATE UNIQUE INDEX idx_jobs_active_ticket
ON jobs (ticket_id)
WHERE status IN ('pending', 'running') AND parent_job_id IS NULL;

CREATE INDEX idx_jobs_dequeue
ON jobs (status, priority DESC, created_at ASC)
WHERE status = 'pending';

CREATE INDEX idx_jobs_project ON jobs (project_id);
CREATE INDEX idx_jobs_ticket ON jobs (ticket_id);
CREATE INDEX idx_jobs_parent ON jobs (parent_job_id);

ALTER TABLE jobs ENABLE ROW LEVEL SECURITY;

-- ------------------------------------------------
-- Checkpoints
-- ------------------------------------------------
CREATE TABLE checkpoints (
    job_id UUID NOT NULL REFERENCES jobs (id) ON DELETE CASCADE,
    phase TEXT NOT NULL,
    plan_snapshot TEXT NOT NULL DEFAULT '',
    progress_summary TEXT NOT NULL DEFAULT '',
    key_decisions JSONB NOT NULL DEFAULT '[]',
    last_errors JSONB NOT NULL DEFAULT '[]',
    tool_outputs JSONB NOT NULL DEFAULT '[]',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (job_id, phase)
);

ALTER TABLE checkpoints ENABLE ROW LEVEL SECURITY;

-- ------------------------------------------------
-- Worktrees
-- ------------------------------------------------
CREATE TABLE worktrees (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    ticket_id UUID NOT NULL,
    repository_id UUID NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
    path TEXT NOT NULL,
    branch_name TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    cleaned_up_at TIMESTAMPTZ
);

CREATE INDEX idx_worktrees_ticket ON worktrees (ticket_id);
CREATE INDEX idx_worktrees_repository ON worktrees (repository_id);
CREATE UNIQUE INDEX idx_worktrees_active
ON worktrees (ticket_id, repository_id)
WHERE cleaned_up_at IS NULL;

ALTER TABLE worktrees ENABLE ROW LEVEL SECURITY;
