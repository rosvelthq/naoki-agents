package sqlite

import (
	"database/sql"
	"fmt"
)

type migration struct {
	version int
	sql     string
}

var migrations = []migration{
	{
		version: 1,
		sql: `
CREATE TABLE accounts (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    email TEXT NOT NULL,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE TABLE projects (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL UNIQUE,
    base_branch TEXT NOT NULL DEFAULT 'main',
    account_id TEXT NOT NULL REFERENCES accounts(id),
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE TABLE repositories (
    id TEXT PRIMARY KEY,
    project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    local_path TEXT NOT NULL,
    remote TEXT NOT NULL,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE TABLE isstrackers (
    id TEXT PRIMARY KEY,
    project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    adapter TEXT NOT NULL,
    dashboard_id TEXT NOT NULL,
    agent_assignee_value TEXT,
    processable_statuses TEXT NOT NULL DEFAULT '[]',
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    UNIQUE (project_id, adapter, dashboard_id)
);

CREATE TABLE directives (
    id TEXT PRIMARY KEY,
    project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    kind TEXT NOT NULL CHECK (
        kind IN ('COMMAND', 'CONVENTION', 'RULE', 'WORKFLOW', 'GUIDE')
    ),
    name TEXT NOT NULL,
    description TEXT NOT NULL,
    apply_rules TEXT NOT NULL,
    content TEXT NOT NULL,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    UNIQUE (project_id, kind, name)
);

CREATE TABLE issues (
    id TEXT PRIMARY KEY,
    isstracker_id TEXT NOT NULL REFERENCES isstrackers(id) ON DELETE CASCADE,
    external_id TEXT NOT NULL,
    title TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL,
    priority INTEGER NOT NULL DEFAULT 1,
    assignee TEXT NOT NULL DEFAULT '',
    due_date TEXT,
    labels TEXT NOT NULL DEFAULT '[]',
    comments TEXT NOT NULL DEFAULT '[]',
    external_updated_at TEXT,
    synced_at TEXT NOT NULL,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    UNIQUE (isstracker_id, external_id)
);
CREATE INDEX idx_issues_tracker ON issues(isstracker_id);
CREATE INDEX idx_issues_status ON issues(isstracker_id, status);

CREATE TABLE isstracker_schemas (
    id TEXT PRIMARY KEY,
    isstracker_id TEXT NOT NULL REFERENCES isstrackers(id) ON DELETE CASCADE,
    raw_schema TEXT NOT NULL,
    discovered_at TEXT NOT NULL,
    UNIQUE (isstracker_id)
);

CREATE TABLE isstracker_field_mappings (
    id TEXT PRIMARY KEY,
    isstracker_id TEXT NOT NULL REFERENCES isstrackers(id) ON DELETE CASCADE,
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
    transform TEXT,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    UNIQUE (isstracker_id, internal_field)
);

CREATE TABLE isstracker_value_mappings (
    id TEXT PRIMARY KEY,
    field_mapping_id TEXT NOT NULL REFERENCES isstracker_field_mappings(id) ON DELETE CASCADE,
    external_value TEXT NOT NULL,
    internal_value TEXT NOT NULL,
    UNIQUE (field_mapping_id, external_value)
);

CREATE INDEX idx_isstracker_field_mappings_tracker
ON isstracker_field_mappings(isstracker_id);

CREATE INDEX idx_isstracker_value_mappings_field
ON isstracker_value_mappings(field_mapping_id);

CREATE TABLE jobs (
    id TEXT PRIMARY KEY,
    issue_id TEXT NOT NULL REFERENCES issues(id),
    project_id TEXT NOT NULL REFERENCES projects(id),
    status TEXT NOT NULL DEFAULT 'pending',
    phase TEXT NOT NULL DEFAULT 'ingestion',
    priority INTEGER NOT NULL DEFAULT 0,
    complexity_tier TEXT NOT NULL DEFAULT 'simple',
    escalation_count INTEGER NOT NULL DEFAULT 0,
    failure_count INTEGER NOT NULL DEFAULT 0,
    tokens_used INTEGER NOT NULL DEFAULT 0,
    retry_count INTEGER NOT NULL DEFAULT 0,
    locked_by TEXT,
    locked_at TEXT,
    return_reason TEXT,
    error TEXT,
    started_at TEXT,
    completed_at TEXT,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE UNIQUE INDEX idx_jobs_active_issue
ON jobs(issue_id)
WHERE status IN ('pending', 'running');

CREATE INDEX idx_jobs_dequeue
ON jobs(status, priority DESC, created_at ASC)
WHERE status = 'pending';

CREATE INDEX idx_jobs_project ON jobs(project_id);
CREATE INDEX idx_jobs_issue ON jobs(issue_id);

CREATE TABLE checkpoints (
    job_id TEXT NOT NULL REFERENCES jobs(id) ON DELETE CASCADE,
    phase TEXT NOT NULL,
    plan_snapshot TEXT NOT NULL DEFAULT '',
    progress_summary TEXT NOT NULL DEFAULT '',
    key_decisions TEXT NOT NULL DEFAULT '[]',
    last_errors TEXT NOT NULL DEFAULT '[]',
    tool_outputs TEXT NOT NULL DEFAULT '[]',
    created_at TEXT NOT NULL,
    PRIMARY KEY (job_id, phase)
);
`,
	},
	{
		version: 2,
		sql: `
CREATE TABLE worktrees (
    id TEXT PRIMARY KEY,
    issue_id TEXT NOT NULL,
    repository_id TEXT NOT NULL REFERENCES repositories(id) ON DELETE CASCADE,
    path TEXT NOT NULL,
    branch_name TEXT NOT NULL,
    created_at TEXT NOT NULL,
    cleaned_up_at TEXT
);

CREATE INDEX idx_worktrees_issue ON worktrees(issue_id);
CREATE INDEX idx_worktrees_repository ON worktrees(repository_id);
CREATE UNIQUE INDEX idx_worktrees_active ON worktrees(issue_id, repository_id) WHERE cleaned_up_at IS NULL;
`,
	},
	{
		version: 3,
		sql: `
-- Recreate jobs table with ON DELETE CASCADE on issue_id and project_id.
-- SQLite does not support ALTER CONSTRAINT, so we recreate the table.
CREATE TABLE jobs_new (
    id TEXT PRIMARY KEY,
    issue_id TEXT NOT NULL REFERENCES issues(id) ON DELETE CASCADE,
    project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    status TEXT NOT NULL DEFAULT 'pending',
    phase TEXT NOT NULL DEFAULT 'ingestion',
    priority INTEGER NOT NULL DEFAULT 0,
    complexity_tier TEXT NOT NULL DEFAULT 'simple',
    escalation_count INTEGER NOT NULL DEFAULT 0,
    failure_count INTEGER NOT NULL DEFAULT 0,
    tokens_used INTEGER NOT NULL DEFAULT 0,
    retry_count INTEGER NOT NULL DEFAULT 0,
    locked_by TEXT,
    locked_at TEXT,
    return_reason TEXT,
    error TEXT,
    started_at TEXT,
    completed_at TEXT,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

INSERT INTO jobs_new SELECT * FROM jobs;
DROP TABLE jobs;
ALTER TABLE jobs_new RENAME TO jobs;

CREATE UNIQUE INDEX idx_jobs_active_issue
ON jobs(issue_id)
WHERE status IN ('pending', 'running');

CREATE INDEX idx_jobs_dequeue
ON jobs(status, priority DESC, created_at ASC)
WHERE status = 'pending';

CREATE INDEX idx_jobs_project ON jobs(project_id);
CREATE INDEX idx_jobs_issue ON jobs(issue_id);
`,
	},
	{
		version: 4,
		sql:     `ALTER TABLE isstrackers ADD COLUMN enabled INTEGER NOT NULL DEFAULT 0;`,
	},
	{
		version: 5,
		sql: `
ALTER TABLE jobs ADD COLUMN repository_ids TEXT NOT NULL DEFAULT '[]';
ALTER TABLE jobs ADD COLUMN parent_job_id TEXT REFERENCES jobs(id);
CREATE INDEX idx_jobs_parent ON jobs(parent_job_id);
`,
	},
	{
		version: 6,
		sql: `
-- Recreate unique index to allow multiple active sub-jobs for the same issue.
-- Sub-jobs (parent_job_id IS NOT NULL) share the parent's issue_id, so they
-- must be excluded from the one-active-job-per-issue constraint.
DROP INDEX idx_jobs_active_issue;
CREATE UNIQUE INDEX idx_jobs_active_issue
ON jobs(issue_id)
WHERE status IN ('pending', 'running') AND parent_job_id IS NULL;
`,
	},
	{
		version: 7,
		sql: `
CREATE TABLE internal_issues (
    id          TEXT PRIMARY KEY,
    project_id  TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    title       TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    status      TEXT NOT NULL DEFAULT 'backlog',
    priority    TEXT NOT NULL DEFAULT 'medium',
    labels      TEXT NOT NULL DEFAULT '[]',
    due_date    TEXT,
    assignee    TEXT NOT NULL DEFAULT '',
    created_at  TEXT NOT NULL,
    updated_at  TEXT NOT NULL,
    source      TEXT NOT NULL DEFAULT 'manual',
    external_id TEXT,
    external_url TEXT,
    synced_at   TEXT
);

CREATE INDEX idx_internal_issues_project_status ON internal_issues(project_id, status);
CREATE INDEX idx_internal_issues_project_priority ON internal_issues(project_id, priority);
CREATE UNIQUE INDEX idx_internal_issues_external ON internal_issues(project_id, source, external_id)
    WHERE external_id IS NOT NULL;
`,
	},
	{
		version: 8,
		sql: `
ALTER TABLE jobs ADD COLUMN internal_issue_id TEXT REFERENCES internal_issues(id);
CREATE INDEX idx_jobs_internal_issue ON jobs(internal_issue_id) WHERE internal_issue_id IS NOT NULL;
`,
	},
	{
		version: 9,
		sql: `
CREATE TABLE issue_events (
    id         TEXT PRIMARY KEY,
    issue_id   TEXT NOT NULL REFERENCES internal_issues(id) ON DELETE CASCADE,
    project_id TEXT NOT NULL,
    event_type TEXT NOT NULL,
    payload    TEXT NOT NULL DEFAULT '{}',
    created_at TEXT NOT NULL
);

CREATE INDEX idx_issue_events_project ON issue_events(project_id, created_at);
CREATE INDEX idx_issue_events_issue ON issue_events(issue_id, created_at);
`,
	},
	{
		version: 10,
		sql: `
CREATE TABLE issue_comments (
    id         TEXT PRIMARY KEY,
    issue_id   TEXT NOT NULL REFERENCES internal_issues(id) ON DELETE CASCADE,
    parent_id  TEXT REFERENCES issue_comments(id) ON DELETE CASCADE,
    author     TEXT NOT NULL,
    role       TEXT NOT NULL CHECK (role IN ('agent', 'human', 'system')),
    kind       TEXT NOT NULL CHECK (kind IN ('comment', 'question', 'answer', 'decision', 'blocker', 'decomposition')),
    body       TEXT NOT NULL,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE INDEX idx_issue_comments_issue ON issue_comments(issue_id, created_at);
CREATE INDEX idx_issue_comments_parent ON issue_comments(parent_id) WHERE parent_id IS NOT NULL;
CREATE INDEX idx_issue_comments_kind ON issue_comments(issue_id, kind);
`,
	},
	{
		version: 11,
		sql: `
-- Drop FK constraint on jobs.issue_id so internal issues can be enqueued.
-- SQLite cannot ALTER constraints, so recreate the table.
CREATE TABLE jobs_new (
    id TEXT PRIMARY KEY,
    issue_id TEXT NOT NULL,
    project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    status TEXT NOT NULL DEFAULT 'pending',
    phase TEXT NOT NULL DEFAULT 'ingestion',
    priority INTEGER NOT NULL DEFAULT 0,
    complexity_tier TEXT NOT NULL DEFAULT 'simple',
    escalation_count INTEGER NOT NULL DEFAULT 0,
    failure_count INTEGER NOT NULL DEFAULT 0,
    tokens_used INTEGER NOT NULL DEFAULT 0,
    retry_count INTEGER NOT NULL DEFAULT 0,
    locked_by TEXT,
    locked_at TEXT,
    return_reason TEXT,
    error TEXT,
    started_at TEXT,
    completed_at TEXT,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    repository_ids TEXT NOT NULL DEFAULT '[]',
    parent_job_id TEXT REFERENCES jobs_new(id),
    internal_issue_id TEXT REFERENCES internal_issues(id)
);

INSERT INTO jobs_new SELECT * FROM jobs;
DROP TABLE jobs;
ALTER TABLE jobs_new RENAME TO jobs;

CREATE INDEX idx_jobs_dequeue ON jobs(status, priority DESC, created_at ASC) WHERE status = 'pending';
CREATE INDEX idx_jobs_project ON jobs(project_id);
CREATE INDEX idx_jobs_issue ON jobs(issue_id);
CREATE INDEX idx_jobs_parent ON jobs(parent_job_id);
CREATE UNIQUE INDEX idx_jobs_active_issue ON jobs(issue_id) WHERE status IN ('pending', 'running') AND parent_job_id IS NULL;
CREATE INDEX idx_jobs_internal_issue ON jobs(internal_issue_id) WHERE internal_issue_id IS NOT NULL;
`,
	},
}

// Migrate runs all pending migrations on the database.
func Migrate(db *sql.DB) error {
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (
		version INTEGER PRIMARY KEY
	)`); err != nil {
		return fmt.Errorf("create schema_migrations: %w", err)
	}

	var current int
	err := db.QueryRow("SELECT COALESCE(MAX(version), 0) FROM schema_migrations").Scan(&current)
	if err != nil {
		return fmt.Errorf("query migration version: %w", err)
	}

	for _, m := range migrations {
		if m.version <= current {
			continue
		}

		tx, err := db.Begin()
		if err != nil {
			return fmt.Errorf("begin migration %d: %w", m.version, err)
		}

		if _, err := tx.Exec(m.sql); err != nil {
			tx.Rollback()
			return fmt.Errorf("run migration %d: %w", m.version, err)
		}

		if _, err := tx.Exec("INSERT INTO schema_migrations (version) VALUES (?)", m.version); err != nil {
			tx.Rollback()
			return fmt.Errorf("record migration %d: %w", m.version, err)
		}

		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit migration %d: %w", m.version, err)
		}
	}

	return nil
}
