package usecases

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"time"

	"naokiagents/core/domain/job"
	"naokiagents/core/ports"
)

// SyncIssues fetches assigned issues from the tracker and enqueues new jobs.
type SyncIssues struct {
	tracker ports.IssueTracker
	queue   ports.JobQueue
	logger  ports.Logger
}

// NewSyncIssues creates a new SyncIssues use case.
func NewSyncIssues(
	tracker ports.IssueTracker,
	queue ports.JobQueue,
	logger ports.Logger,
) *SyncIssues {
	return &SyncIssues{
		tracker: tracker,
		queue:   queue,
		logger:  logger,
	}
}

// Execute fetches assigned issues and creates/requeues jobs as needed.
func (s *SyncIssues) Execute(ctx context.Context, agentID string) error {
	issues, err := s.tracker.FetchAssignedIssues(ctx, agentID)
	if err != nil {
		return fmt.Errorf("fetch assigned issues: %w", err)
	}

	for _, iss := range issues {
		if !iss.IsProcessable() || !iss.Status.IsProcessable() {
			continue
		}

		existing, err := s.queue.GetByIssueID(ctx, iss.ExternalID)
		if err != nil {
			s.logger.Error("failed to check existing job",
				ports.F("issue_id", iss.ExternalID),
				ports.F("error", err.Error()))
			continue
		}

		if existing == nil {
			// No job exists — create and enqueue
			id, err := generateID()
			if err != nil {
				s.logger.Error("failed to generate job ID", ports.F("error", err.Error()))
				continue
			}

			urgency := iss.CalculateUrgency(time.Now())
			j := job.New(id, iss.ExternalID, urgency)

			if err := s.queue.Enqueue(ctx, j); err != nil {
				s.logger.Error("failed to enqueue job",
					ports.F("issue_id", iss.ExternalID),
					ports.F("error", err.Error()))
				continue
			}

			s.logger.Info("enqueued new job",
				ports.F("job_id", id),
				ports.F("issue_id", iss.ExternalID))
			continue
		}

		// Job exists — check if it's returned and the issue has changed
		if existing.Status == job.StatusReturned {
			changed, err := s.tracker.HasChanged(ctx, iss.ExternalID, existing.CreatedAt)
			if err != nil {
				s.logger.Error("failed to check issue changes",
					ports.F("issue_id", iss.ExternalID),
					ports.F("error", err.Error()))
				continue
			}

			if changed {
				if err := existing.Requeue(); err != nil {
					s.logger.Error("failed to requeue job",
						ports.F("job_id", existing.ID),
						ports.F("error", err.Error()))
					continue
				}

				if err := s.queue.Update(ctx, existing); err != nil {
					s.logger.Error("failed to update requeued job",
						ports.F("job_id", existing.ID),
						ports.F("error", err.Error()))
					continue
				}

				s.logger.Info("requeued returned job",
					ports.F("job_id", existing.ID),
					ports.F("issue_id", iss.ExternalID))
			}
		}
	}

	return nil
}

func generateID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
