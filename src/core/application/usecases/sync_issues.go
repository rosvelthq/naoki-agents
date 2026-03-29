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
	tracker   ports.IssueTracker
	jobQueue  ports.JobQueue
	logger    ports.Logger
	onReclaim func([]string)
}

func NewSyncIssues(tracker ports.IssueTracker, jobQueue ports.JobQueue, logger ports.Logger) *SyncIssues {
	return &SyncIssues{tracker: tracker, jobQueue: jobQueue, logger: logger}
}

// SetOnReclaim registers a callback invoked with the IDs of jobs reclaimed as stale.
func (uc *SyncIssues) SetOnReclaim(fn func([]string)) { uc.onReclaim = fn }

func (uc *SyncIssues) Execute(ctx context.Context, agentID string) error {
	reclaimedIDs, err := uc.jobQueue.ReclaimStale(ctx, staleJobThreshold)
	if err != nil {
		uc.logger.Error("reclaim stale jobs failed", ports.F("error", err.Error()))
	} else if len(reclaimedIDs) > 0 {
		uc.logger.Info("reclaimed stale jobs", ports.F("count", len(reclaimedIDs)))
		if uc.onReclaim != nil {
			uc.onReclaim(reclaimedIDs)
		}
	}

	issues, err := uc.tracker.FetchAssignedIssues(ctx, agentID)
	if err != nil {
		return fmt.Errorf("fetch assigned issues: %w", err)
	}

	uc.logger.Info("syncing issues", ports.F("count", len(issues)))

	for _, iss := range issues {
		if missing := iss.MissingFields(); len(missing) > 0 {
			uc.logger.Info("skipping issue with missing fields",
				ports.F("issue_id", iss.ExternalID),
				ports.F("missing", missing),
			)
			continue
		}
		if !iss.Status.IsProcessable() {
			uc.logger.Info("skipping issue with non-processable status",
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

// SyncIssuesMultiProject handles syncing issues from multiple trackers with project resolution.
type SyncIssuesMultiProject struct {
	trackers           map[string]ports.IssueTracker // compositeKey → tracker
	trackerInternalIDs map[string]string             // compositeKey → isstrackers.id
	registry           ports.ProjectRegistry
	issueStore         ports.IssueStore
	jobQueue           ports.JobQueue
	logger             ports.Logger
	onReclaim          func([]string)
}

func NewSyncIssuesMultiProject(
	trackers map[string]ports.IssueTracker,
	trackerInternalIDs map[string]string,
	registry ports.ProjectRegistry,
	issueStore ports.IssueStore,
	jobQueue ports.JobQueue,
	logger ports.Logger,
) *SyncIssuesMultiProject {
	return &SyncIssuesMultiProject{
		trackers:           trackers,
		trackerInternalIDs: trackerInternalIDs,
		registry:           registry,
		issueStore:         issueStore,
		jobQueue:           jobQueue,
		logger:             logger,
	}
}

// SetOnReclaim registers a callback invoked with the IDs of jobs reclaimed as stale.
func (uc *SyncIssuesMultiProject) SetOnReclaim(fn func([]string)) { uc.onReclaim = fn }

func (uc *SyncIssuesMultiProject) Execute(ctx context.Context, agentID string) error {
	reclaimedIDs, err := uc.jobQueue.ReclaimStale(ctx, staleJobThreshold)
	if err != nil {
		uc.logger.Error("reclaim stale jobs failed", ports.F("error", err.Error()))
	} else if len(reclaimedIDs) > 0 {
		uc.logger.Info("reclaimed stale jobs", ports.F("count", len(reclaimedIDs)))
		if uc.onReclaim != nil {
			uc.onReclaim(reclaimedIDs)
		}
	}

	for trackerID, tracker := range uc.trackers {
		if err := uc.syncTracker(ctx, trackerID, tracker, agentID); err != nil {
			uc.logger.Error("sync tracker failed",
				ports.F("tracker_id", trackerID),
				ports.F("error", err.Error()),
			)
		}
	}

	return nil
}

func (uc *SyncIssuesMultiProject) syncTracker(ctx context.Context, trackerID string, tracker ports.IssueTracker, agentID string) error {
	// Parse tracker type and database ID from trackerID (format: "type:database_id")
	trackerType, databaseID := parseTrackerID(trackerID)

	// Resolve project from tracker
	project, err := uc.registry.FindByIssueTracker(ctx, trackerType, databaseID)
	if err != nil {
		return fmt.Errorf("find project for tracker %s: %w", trackerID, err)
	}
	if project == nil {
		uc.logger.Warn("no project found for tracker", ports.F("tracker_id", trackerID))
		return nil
	}

	issues, err := tracker.FetchAssignedIssues(ctx, agentID)
	if err != nil {
		return fmt.Errorf("fetch assigned issues: %w", err)
	}

	uc.logger.Info("syncing issues from tracker",
		ports.F("tracker_id", trackerID),
		ports.F("project", project.Name),
		ports.F("count", len(issues)),
	)

	// Resolve internal tracker ID for issue storage
	internalTrackerID := uc.trackerInternalIDs[trackerID]

	for _, iss := range issues {
		if missing := iss.MissingFields(); len(missing) > 0 {
			uc.logger.Info("skipping issue with missing fields",
				ports.F("issue_id", iss.ExternalID),
				ports.F("missing", missing),
			)
			continue
		}
		if !iss.Status.IsProcessable() {
			uc.logger.Info("skipping issue with non-processable status",
				ports.F("issue_id", iss.ExternalID),
				ports.F("status", iss.Status.String()),
			)
			continue
		}

		// Upsert issue into the store so the jobs FK is satisfied.
		// Use ExternalID as the primary key — ProcessIssue looks up
		// issues by this same value via tracker.GetIssue(j.IssueID).
		iss.ID = iss.ExternalID
		iss.IssTrackerID = internalTrackerID
		iss.SyncedAt = time.Now()
		if err := uc.issueStore.Upsert(ctx, &iss); err != nil {
			uc.logger.Error("upsert issue",
				ports.F("issue_id", iss.ExternalID),
				ports.F("error", err.Error()),
			)
			continue
		}

		existing, err := uc.jobQueue.GetByIssueIDAndProject(ctx, iss.ExternalID, project.ID)
		if err != nil {
			uc.logger.Error("check existing job",
				ports.F("issue_id", iss.ExternalID),
				ports.F("project", project.Name),
				ports.F("error", err.Error()),
			)
			continue
		}

		if existing != nil {
			uc.logger.Info("skipping issue with existing job",
				ports.F("issue_id", iss.ExternalID),
				ports.F("project", project.Name),
				ports.F("job_id", existing.ID),
				ports.F("job_status", string(existing.Status)),
			)
			// For returned jobs, check if the issue has been updated and requeue
			if existing.Status == job.StatusReturned && existing.CompletedAt != nil {
				changed, err := tracker.HasChanged(ctx, iss.ExternalID, *existing.CompletedAt)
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

		// Create job with project context
		newJob := job.NewWithProject(id, iss.ExternalID, project.ID, iss.CalculateUrgency(time.Now()))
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
			ports.F("project", project.Name),
		)
	}

	return nil
}

func parseTrackerID(trackerID string) (trackerType, databaseID string) {
	for i, c := range trackerID {
		if c == ':' {
			return trackerID[:i], trackerID[i+1:]
		}
	}
	return trackerID, ""
}
