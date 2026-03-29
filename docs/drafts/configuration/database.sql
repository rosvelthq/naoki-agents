CREATE TABLE accounts (
    id UUID PRIMARY KEY,
    name TEXT NOT NULL,
    email TEXT NOT NULL,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE TABLE projects (
    id UUID PRIMARY KEY,
    name TEXT NOT NULL UNIQUE,
    /* default branch for PRs and merges */
    base_branch TEXT NOT NULL DEFAULT 'main',
    account_id UUID NOT NULL REFERENCES accounts (id),
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE TABLE repositories (
    id UUID PRIMARY KEY,
    project_id UUID NOT NULL REFERENCES projects (id),
    /* absolute path on disk */
    local_path TEXT NOT NULL,
    /* git remote URL */
    remote TEXT NOT NULL,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE TABLE isstrackers (
    id UUID PRIMARY KEY,
    project_id UUID NOT NULL REFERENCES projects (id),
    /* provider: notion, linear, github, etc. */
    adapter TEXT NOT NULL,
    /* external board or database ID in the provider */
    dashboard_id TEXT NOT NULL,
    /* value used to filter issues assigned to the agent */
    agent_assignee_value TEXT,
    /* JSON<string[]>: statuses the agent should pick up */
    processable_statuses TEXT NOT NULL DEFAULT '[]',
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    UNIQUE (project_id, adapter, dashboard_id)
);

CREATE TABLE directives (
    id UUID PRIMARY KEY,
    project_id UUID NOT NULL REFERENCES projects (id),
    /* COMMAND, CONVENTION, RULE, WORKFLOW, GUIDE */
    kind TEXT NOT NULL CHECK (
        kind IN (
            'COMMAND',
            'CONVENTION',
            'RULE',
            'WORKFLOW',
            'GUIDE'
        )
    ),
    name TEXT NOT NULL,
    description TEXT NOT NULL,
    /* JSON: {description: string, always: boolean, glob: string[]} */
    apply_rules TEXT NOT NULL,
    content TEXT NOT NULL,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    UNIQUE (project_id, kind, name)
);

/*
 Local mirror of external issues.
 Sync compares fetched data against rows here.
 */
CREATE TABLE issues (
    id UUID PRIMARY KEY,
    isstracker_id UUID NOT NULL REFERENCES isstrackers (id) ON DELETE CASCADE,
    /* issue ID in the external tracker */
    external_id TEXT NOT NULL,
    title TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    /* backlog, todo, in_progress, done, cancelled */
    status TEXT NOT NULL,
    /* 0=low, 1=medium, 2=high, 3=urgent */
    priority INTEGER NOT NULL DEFAULT 1,
    assignee TEXT NOT NULL DEFAULT '',
    due_date TEXT,
    /* JSON<string[]> */
    labels TEXT NOT NULL DEFAULT '[]',
    /* JSON<{author, body, created_at}[]> */
    comments TEXT NOT NULL DEFAULT '[]',
    /* last_edited_time from the external tracker */
    external_updated_at TEXT,
    /* when the agent last synced this issue */
    synced_at TEXT NOT NULL,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    UNIQUE (isstracker_id, external_id)
);
CREATE INDEX idx_issues_tracker ON issues (isstracker_id);
CREATE INDEX idx_issues_status ON issues (isstracker_id, status);

/*
 Schema snapshot from the external tracker.
 Stores field definitions, types, and options.
 */
CREATE TABLE isstracker_schemas (
    id UUID PRIMARY KEY,
    isstracker_id UUID NOT NULL REFERENCES isstrackers (id) ON DELETE CASCADE,
    /* JSON: field definitions from the tracker API */
    raw_schema TEXT NOT NULL,
    discovered_at TEXT NOT NULL,
    UNIQUE (isstracker_id)
);

/*
 Maps internal fields to external tracker fields.
 */
CREATE TABLE isstracker_field_mappings (
    id UUID PRIMARY KEY,
    isstracker_id UUID NOT NULL REFERENCES isstrackers (id) ON DELETE CASCADE,
    /* internal issue field this mapping targets */
    internal_field TEXT NOT NULL CHECK (
        internal_field IN (
            'title',
            'description',
            'status',
            'priority',
            'due_date',
            'assignee',
            'comments',
            'external_id'
        )
    ),
    /* field name in the external tracker */
    external_field_key TEXT NOT NULL,
    /* dot-notation path in the payload */
    external_field_path TEXT NOT NULL,
    /* data type of the external field */
    external_field_type TEXT NOT NULL CHECK (
        external_field_type IN (
            'string',
            'number',
            'date',
            'datetime',
            'boolean',
            'enum',
            'array',
            'object',
            'rich_text',
            'people',
            'url'
        )
    ),
    /*
     JSON<{
     fn: identity | date_format | join
     | first | template,
     args?: Record<string, string>
     }>
     */
    transform TEXT,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    UNIQUE (isstracker_id, internal_field)
);

/*
 Translates external values to internal ones.
 e.g. "In Progress" → "in_progress"
 */
CREATE TABLE isstracker_value_mappings (
    id UUID PRIMARY KEY,
    field_mapping_id UUID NOT NULL REFERENCES
    isstracker_field_mappings (id) ON DELETE CASCADE,
    /* value as-is from the tracker */
    external_value TEXT NOT NULL,
    /* normalized internal value */
    internal_value TEXT NOT NULL,
    UNIQUE (field_mapping_id, external_value)
);

CREATE INDEX idx_isstracker_field_mappings_tracker
ON isstracker_field_mappings (isstracker_id);

CREATE INDEX idx_isstracker_value_mappings_field
ON isstracker_value_mappings (field_mapping_id);

/* ------------------------------------------------
 Jobs: N per issue (history). Only one active at a
 time enforced by partial unique index.
 ------------------------------------------------ */
CREATE TABLE jobs (
    id UUID PRIMARY KEY,
    /* FK to local issue mirror */
    issue_id UUID NOT NULL REFERENCES issues (id),
    project_id UUID NOT NULL REFERENCES projects (id),
    /* pending, running, completed, failed, returned, cancelled */
    status TEXT NOT NULL DEFAULT 'pending',
    /* current pipeline phase */
    phase TEXT NOT NULL DEFAULT 'ingestion',
    priority INTEGER NOT NULL DEFAULT 0,
    /* simple, standard, complex */
    complexity_tier TEXT NOT NULL DEFAULT 'simple',
    escalation_count INTEGER NOT NULL DEFAULT 0,
    failure_count INTEGER NOT NULL DEFAULT 0,
    tokens_used INTEGER NOT NULL DEFAULT 0,
    retry_count INTEGER NOT NULL DEFAULT 0,
    /* agent instance processing this job */
    locked_by TEXT,
    locked_at TEXT,
    /* reason for returning to author */
    return_reason TEXT,
    error TEXT,
    started_at TEXT,
    completed_at TEXT,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

/* only one active job per issue at a time */
CREATE UNIQUE INDEX idx_jobs_active_issue
ON jobs (issue_id)
WHERE status IN ('pending', 'running');

/* dequeue: highest priority first, oldest first */
CREATE INDEX idx_jobs_dequeue
ON jobs (status, priority DESC, created_at ASC)
WHERE status = 'pending';

CREATE INDEX idx_jobs_project ON jobs (project_id);
CREATE INDEX idx_jobs_issue ON jobs (issue_id);

/* ------------------------------------------------
 Checkpoints: phase-level snapshots for resumption.
 ------------------------------------------------ */
CREATE TABLE checkpoints (
    job_id UUID NOT NULL REFERENCES jobs (id) ON DELETE CASCADE,
    /* phase this checkpoint belongs to */
    phase TEXT NOT NULL,
    /* JSON: structured solution plan */
    plan_snapshot TEXT NOT NULL DEFAULT '',
    /* free-text progress notes */
    progress_summary TEXT NOT NULL DEFAULT '',
    /* JSON<string[]>: key decisions made */
    key_decisions TEXT NOT NULL DEFAULT '[]',
    /* JSON<string[]>: errors encountered */
    last_errors TEXT NOT NULL DEFAULT '[]',
    /* JSON<string[]>: tool outputs collected */
    tool_outputs TEXT NOT NULL DEFAULT '[]',
    created_at TEXT NOT NULL,
    PRIMARY KEY (job_id, phase)
);
