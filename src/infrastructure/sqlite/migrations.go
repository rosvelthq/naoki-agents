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
CREATE TABLE jobs (
    id            TEXT PRIMARY KEY,
    issue_id      TEXT NOT NULL,
    status        TEXT NOT NULL DEFAULT 'pending',
    phase         TEXT NOT NULL DEFAULT 'ingestion',
    priority      INTEGER NOT NULL DEFAULT 0,
    created_at    TEXT NOT NULL,
    started_at    TEXT,
    completed_at  TEXT,
    error         TEXT,
    tokens_used   INTEGER NOT NULL DEFAULT 0,
    retry_count   INTEGER NOT NULL DEFAULT 0,
    locked_by     TEXT,
    locked_at     TEXT
);

CREATE UNIQUE INDEX idx_jobs_active_issue
    ON jobs(issue_id) WHERE status IN ('pending','running');

CREATE INDEX idx_jobs_dequeue
    ON jobs(status, priority DESC, created_at ASC) WHERE status = 'pending';

CREATE TABLE checkpoints (
    job_id           TEXT NOT NULL REFERENCES jobs(id) ON DELETE CASCADE,
    phase            TEXT NOT NULL,
    plan_snapshot    TEXT NOT NULL DEFAULT '',
    progress_summary TEXT NOT NULL DEFAULT '',
    key_decisions    TEXT NOT NULL DEFAULT '[]',
    last_errors      TEXT NOT NULL DEFAULT '[]',
    tool_outputs     TEXT NOT NULL DEFAULT '[]',
    created_at       TEXT NOT NULL,
    PRIMARY KEY (job_id, phase)
);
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
