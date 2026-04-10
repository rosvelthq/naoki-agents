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
-- Issue trackers
-- ------------------------------------------------
CREATE TABLE isstrackers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id UUID NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    adapter TEXT NOT NULL,
    dashboard_id TEXT NOT NULL,
    agent_assignee_value TEXT,
    processable_statuses JSONB NOT NULL DEFAULT '[]',
    enabled BOOLEAN NOT NULL DEFAULT false,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (project_id, adapter, dashboard_id)
);

ALTER TABLE isstrackers ENABLE ROW LEVEL SECURITY;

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
-- Issues (local mirror of external issues)
-- ------------------------------------------------
CREATE TABLE issues (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    isstracker_id UUID NOT NULL REFERENCES isstrackers (id) ON DELETE CASCADE,
    external_id TEXT NOT NULL,
    title TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL,
    priority INTEGER NOT NULL DEFAULT 1,
    assignee TEXT NOT NULL DEFAULT '',
    due_date TIMESTAMPTZ,
    labels JSONB NOT NULL DEFAULT '[]',
    comments JSONB NOT NULL DEFAULT '[]',
    external_updated_at TIMESTAMPTZ,
    synced_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (isstracker_id, external_id)
);

CREATE INDEX idx_issues_tracker ON issues (isstracker_id);
CREATE INDEX idx_issues_status ON issues (isstracker_id, status);

ALTER TABLE issues ENABLE ROW LEVEL SECURITY;

-- ------------------------------------------------
-- Issue tracker schemas
-- ------------------------------------------------
CREATE TABLE isstracker_schemas (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    isstracker_id UUID NOT NULL REFERENCES isstrackers (id) ON DELETE CASCADE,
    raw_schema JSONB NOT NULL,
    discovered_at TIMESTAMPTZ NOT NULL,
    UNIQUE (isstracker_id)
);

ALTER TABLE isstracker_schemas ENABLE ROW LEVEL SECURITY;

-- ------------------------------------------------
-- Issue tracker field mappings
-- ------------------------------------------------
CREATE TABLE isstracker_field_mappings (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    isstracker_id UUID NOT NULL REFERENCES isstrackers (id) ON DELETE CASCADE,
    internal_field TEXT NOT NULL CHECK (
        internal_field IN (
            'title', 'description', 'status', 'priority',
            'due_date', 'assignee', 'comments', 'external_id'
        )
    ),
    external_field_key TEXT NOT NULL,
    external_field_path TEXT NOT NULL,
    external_field_type TEXT NOT NULL CHECK (
        external_field_type IN (
            'string', 'number', 'date', 'datetime', 'boolean',
            'enum', 'array', 'object', 'rich_text', 'people', 'url'
        )
    ),
    transform JSONB,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (isstracker_id, internal_field)
);

CREATE INDEX idx_isstracker_field_mappings_tracker
ON isstracker_field_mappings(isstracker_id);

ALTER TABLE isstracker_field_mappings ENABLE ROW LEVEL SECURITY;

-- ------------------------------------------------
-- Issue tracker value mappings
-- ------------------------------------------------
CREATE TABLE isstracker_value_mappings (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    field_mapping_id UUID NOT NULL REFERENCES isstracker_field_mappings (id) ON DELETE CASCADE,
    external_value TEXT NOT NULL,
    internal_value TEXT NOT NULL,
    UNIQUE (field_mapping_id, external_value)
);

CREATE INDEX idx_isstracker_value_mappings_field
ON isstracker_value_mappings (field_mapping_id);

ALTER TABLE isstracker_value_mappings ENABLE ROW LEVEL SECURITY;

-- ------------------------------------------------
-- Jobs
-- ------------------------------------------------
CREATE TABLE jobs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    issue_id UUID NOT NULL REFERENCES issues (id) ON DELETE CASCADE,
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

-- Only one active root job per issue (sub-jobs excluded).
CREATE UNIQUE INDEX idx_jobs_active_issue
ON jobs (issue_id)
WHERE status IN ('pending', 'running') AND parent_job_id IS NULL;

CREATE INDEX idx_jobs_dequeue
ON jobs (status, priority DESC, created_at ASC)
WHERE status = 'pending';

CREATE INDEX idx_jobs_project ON jobs (project_id);
CREATE INDEX idx_jobs_issue ON jobs (issue_id);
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
    issue_id UUID NOT NULL,
    repository_id UUID NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
    path TEXT NOT NULL,
    branch_name TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    cleaned_up_at TIMESTAMPTZ
);

CREATE INDEX idx_worktrees_issue ON worktrees (issue_id);
CREATE INDEX idx_worktrees_repository ON worktrees (repository_id);
CREATE UNIQUE INDEX idx_worktrees_active
ON worktrees (issue_id, repository_id)
WHERE cleaned_up_at IS NULL;

ALTER TABLE worktrees ENABLE ROW LEVEL SECURITY;
