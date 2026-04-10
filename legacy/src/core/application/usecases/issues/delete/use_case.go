package deleteissue

import (
	"context"
	"database/sql"
	"fmt"

	"naokiagents/core/ports"
	"naokiagents/core/ports/output"
)

type DeleteIssue struct {
	repo   output.InternalIssueRepository
	db     *sql.DB
	logger output.Logger
}

func NewDeleteIssue(repo output.InternalIssueRepository, logger output.Logger) *DeleteIssue {
	return &DeleteIssue{repo: repo, logger: logger}
}

// SetDB provides direct DB access to clean up FK references before deletion.
func (uc *DeleteIssue) SetDB(db *sql.DB) { uc.db = db }

func (uc *DeleteIssue) Execute(ctx context.Context, id string) error {
	// Nullify jobs.internal_issue_id FK (no ON DELETE CASCADE in schema).
	if uc.db != nil {
		if _, err := uc.db.ExecContext(ctx,
			`UPDATE jobs SET internal_issue_id = NULL WHERE internal_issue_id = ?`, id); err != nil {
			return fmt.Errorf("clear job references: %w", err)
		}
	}

	if err := uc.repo.Delete(ctx, id); err != nil {
		return fmt.Errorf("delete issue: %w", err)
	}

	uc.logger.Info("issue deleted", ports.F("issue_id", id))

	return nil
}
