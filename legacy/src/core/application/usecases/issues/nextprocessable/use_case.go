package nextprocessable

import (
	"context"
	"fmt"
	"time"

	"naokiagents/core/domain/issue"
	"naokiagents/core/ports/output"
)

// NextProcessable returns the highest-urgency todo issue for a project.
type NextProcessable struct {
	repo output.InternalIssueRepository
}

func NewNextProcessable(repo output.InternalIssueRepository) *NextProcessable {
	return &NextProcessable{repo: repo}
}

// Execute returns the most urgent todo issue, or a zero Issue with found=false
// when the queue is empty.
func (uc *NextProcessable) Execute(ctx context.Context, projectID string) (issue.Issue, bool, error) {
	if projectID == "" {
		return issue.Issue{}, false, fmt.Errorf("project_id is required")
	}

	status := issue.StatusTodo
	opts := output.ListIssuesOptions{
		Filter: output.IssueFilter{Status: &status},
	}

	issues, err := uc.repo.ListByProject(ctx, projectID, opts)
	if err != nil {
		return issue.Issue{}, false, fmt.Errorf("list todo issues: %w", err)
	}

	if len(issues) == 0 {
		return issue.Issue{}, false, nil
	}

	now := time.Now()
	best := 0
	bestScore := issues[0].CalculateUrgency(now)
	for i := 1; i < len(issues); i++ {
		score := issues[i].CalculateUrgency(now)
		if score > bestScore {
			best = i
			bestScore = score
		}
	}

	return issues[best], true, nil
}
