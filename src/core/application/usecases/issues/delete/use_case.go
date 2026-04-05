package deleteissue

import (
	"context"
	"fmt"

	"naokiagents/core/ports"
	"naokiagents/core/ports/output"
)

type DeleteIssue struct {
	repo   output.InternalIssueRepository
	logger output.Logger
}

func NewDeleteIssue(repo output.InternalIssueRepository, logger output.Logger) *DeleteIssue {
	return &DeleteIssue{repo: repo, logger: logger}
}

func (uc *DeleteIssue) Execute(ctx context.Context, id string) error {
	if err := uc.repo.Delete(ctx, id); err != nil {
		return fmt.Errorf("delete issue: %w", err)
	}

	uc.logger.Info("issue deleted", ports.F("issue_id", id))

	return nil
}
