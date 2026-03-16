package usecases

import (
	"context"
	"crypto/rand"
	"fmt"
	"time"

	"naokiagents/core/domain/job"
	"naokiagents/core/ports"
)

// staleJobThreshold is how long a running job can go without a heartbeat
// before it is considered stale and reclaimed.
const staleJobThreshold = 5 * time.Minute

type SyncIssues struct {
	tracker  ports.IssueTracker
	jobQueue ports.JobQueue
	logger   ports.Logger
}

func NewSyncIssues(tracker ports.IssueTracker, jobQueue ports.JobQueue, logger ports.Logger) *SyncIssues {
	return &SyncIssues{tracker: tracker, jobQueue: jobQueue, logger: logger}
}

func (uc *SyncIssues) Execute(ctx context.Context, agentID string) error {
	reclaimed, err := uc.jobQueue.ReclaimStale(ctx, staleJobThreshold)
	if err != nil {
		uc.logger.Error("reclaim stale jobs failed", ports.F("error", err.Error()))
	} else if reclaimed > 0 {
		uc.logger.Info("reclaimed stale jobs", ports.F("count", reclaimed))
	}

	issues, err := uc.tracker.FetchAssignedIssues(ctx, agentID)
	if err != nil {
		return fmt.Errorf("fetch assigned issues: %w", err)
	}

	uc.logger.Info("syncing issues", ports.F("count", len(issues)))

	for _, iss := range issues {
		if !iss.IsProcessable() || !iss.Status.IsProcessable() {
			uc.logger.Info("skipping non-processable issue",
				ports.F("issue_id", iss.ExternalID),
				ports.F("status", iss.Status.String()),
			)
			continue
		}

		existing, err := uc.jobQueue.GetByIssueID(ctx, iss.ExternalID)
		if err != nil {
			uc.logger.Error("check existing job",
				ports.F("issue_id", iss.ExternalID),
				ports.F("error", err.Error()),
			)
			continue
		}

		if existing != nil {
			uc.logger.Info("skipping issue with existing job",
				ports.F("issue_id", iss.ExternalID),
				ports.F("job_id", existing.ID),
				ports.F("job_status", string(existing.Status)),
			)
			// For returned jobs, check if the issue has been updated and requeue
			if existing.Status == job.StatusReturned && existing.CompletedAt != nil {
				changed, err := uc.tracker.HasChanged(ctx, iss.ExternalID, *existing.CompletedAt)
				if err != nil {
					uc.logger.Error("check issue changes",
						ports.F("issue_id", iss.ExternalID),
						ports.F("error", err.Error()),
					)
					continue
				}
				if changed {
					if requeueErr := existing.Requeue(); requeueErr != nil {
						uc.logger.Error("requeue returned job",
							ports.F("job_id", existing.ID),
							ports.F("error", requeueErr.Error()),
						)
						continue
					}
					if updateErr := uc.jobQueue.Update(ctx, existing); updateErr != nil {
						uc.logger.Error("update requeued job",
							ports.F("job_id", existing.ID),
							ports.F("error", updateErr.Error()),
						)
					} else {
						uc.logger.Info("requeued returned job",
							ports.F("job_id", existing.ID),
							ports.F("issue_id", iss.ExternalID),
						)
					}
				}
			}
			continue
		}

		id, err := generateID()
		if err != nil {
			uc.logger.Error("generate job ID",
				ports.F("issue_id", iss.ExternalID),
				ports.F("error", err.Error()),
			)
			continue
		}

		newJob := job.New(id, iss.ExternalID, iss.CalculateUrgency(time.Now()))
		if enqueueErr := uc.jobQueue.Enqueue(ctx, newJob); enqueueErr != nil {
			uc.logger.Error("enqueue job",
				ports.F("issue_id", iss.ExternalID),
				ports.F("error", enqueueErr.Error()),
			)
			continue
		}

		uc.logger.Info("enqueued new job",
			ports.F("job_id", newJob.ID),
			ports.F("issue_id", iss.ExternalID),
		)
	}

	return nil
}

func generateID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("generate job ID: %w", err)
	}
	return fmt.Sprintf("job-%x", b), nil
}
