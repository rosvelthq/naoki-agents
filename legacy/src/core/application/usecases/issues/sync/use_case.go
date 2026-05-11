package syncissues

import (
	"context"
	"crypto/rand"
	"fmt"
	"time"

	"naokiagents/core/application/usecases/issues/sync/inbound"
	"naokiagents/core/application/usecases/issues/sync/outbound"
	"naokiagents/core/domain/issue"
	"naokiagents/core/domain/job"
	"naokiagents/core/ports"
	"naokiagents/core/ports/output"
)

// staleJobThreshold is how long a running job can go without a heartbeat
// before it is considered stale and reclaimed.
const staleJobThreshold = 5 * time.Minute

type SyncIssues struct {
	tracker   output.IssueTracker
	jobQueue  output.JobQueue
	logger    output.Logger
	onReclaim func([]string)
}

func NewSyncIssues(tracker output.IssueTracker, jobQueue output.JobQueue, logger output.Logger) *SyncIssues {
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
	trackers           map[string]output.IssueTracker // compositeKey → tracker
	trackerInternalIDs map[string]string              // compositeKey → isstrackers.id
	registry           output.ProjectRegistry
	issueStore         output.IssueStore
	internalRepo       output.InternalIssueRepository // optional; enables bidirectional sync
	jobQueue           output.JobQueue
	logger             output.Logger
	onReclaim          func([]string)
}

func NewSyncIssuesMultiProject(
	trackers map[string]output.IssueTracker,
	trackerInternalIDs map[string]string,
	registry output.ProjectRegistry,
	issueStore output.IssueStore,
	jobQueue output.JobQueue,
	logger output.Logger,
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

// SetInternalRepo enables bidirectional sync by providing the internal issue
// repository. When set, each sync cycle also runs inbound and outbound sync
// against the internal tracker store.
func (uc *SyncIssuesMultiProject) SetInternalRepo(repo output.InternalIssueRepository) {
	uc.internalRepo = repo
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

	// Pick up internal issues (created via frontend) and enqueue them.
	if uc.internalRepo != nil {
		uc.enqueueInternalIssues(ctx)
	}

	// Bidirectional sync with internal issue repository (if configured).
	if uc.internalRepo != nil {
		uc.runBidirectionalSync(ctx, agentID)
	}

	return nil
}

// enqueueInternalIssues finds processable internal issues across all projects
// and enqueues jobs for any that don't already have one.
func (uc *SyncIssuesMultiProject) enqueueInternalIssues(ctx context.Context) {
	projects, err := uc.registry.List(ctx)
	if err != nil {
		uc.logger.Error("list projects for internal sync", ports.F("error", err.Error()))
		return
	}

	uc.logger.Info("internal issue scan", ports.F("project_count", len(projects)))

	for _, p := range projects {
		// Fetch todo and backlog issues
		for _, status := range []issue.Status{issue.StatusTodo, issue.StatusBacklog} {
			statusFilter := status
			issues, err := uc.internalRepo.ListByProject(ctx, p.ID, output.ListIssuesOptions{
				Filter: output.IssueFilter{Status: &statusFilter},
			})
			if err != nil {
				uc.logger.Error("list internal issues",
					ports.F("project", p.Name),
					ports.F("project_id", p.ID),
					ports.F("status", string(status)),
					ports.F("error", err.Error()),
				)
				continue
			}

			uc.logger.Info("internal issues found",
				ports.F("project", p.Name),
				ports.F("project_id", p.ID),
				ports.F("status", string(status)),
				ports.F("count", len(issues)),
			)

			for _, iss := range issues {
				existing, err := uc.jobQueue.GetByIssueIDAndProject(ctx, iss.ID, p.ID)
				if err != nil {
					uc.logger.Error("check existing job for internal issue",
						ports.F("issue_id", iss.ID),
						ports.F("error", err.Error()),
					)
					continue
				}
				if existing != nil {
					uc.logger.Debug("internal issue already has job",
						ports.F("issue_id", iss.ID),
						ports.F("job_id", existing.ID),
						ports.F("job_status", string(existing.Status)),
					)
					continue // already has a job
				}

				id, err := generateID()
				if err != nil {
					continue
				}

				newJob := job.NewFromInternalIssue(id, iss.ID, p.ID, iss.CalculateUrgency(time.Now()))
				if enqueueErr := uc.jobQueue.Enqueue(ctx, newJob); enqueueErr != nil {
					uc.logger.Error("enqueue internal issue",
						ports.F("issue_id", iss.ID),
						ports.F("project", p.Name),
						ports.F("error", enqueueErr.Error()),
					)
					continue
				}

				uc.logger.Info("enqueued internal issue",
					ports.F("job_id", newJob.ID),
					ports.F("issue_id", iss.ID),
					ports.F("issue_title", iss.Title),
					ports.F("project", p.Name),
				)
			}
		}
	}
}

func (uc *SyncIssuesMultiProject) runBidirectionalSync(ctx context.Context, agentID string) {
	inboundUC := inboundsync.NewInboundSync(uc.internalRepo, uc.logger)
	outboundUC := outboundsync.NewOutboundSync(uc.internalRepo, uc.logger)

	for trackerID, tracker := range uc.trackers {
		trackerType, databaseID := ParseTrackerID(trackerID)

		project, err := uc.registry.FindByIssueTracker(ctx, trackerType, databaseID)
		if err != nil || project == nil {
			continue
		}

		// Inbound: remote → internal
		if _, err := inboundUC.Execute(ctx, inboundsync.Command{
			ProjectID: project.ID,
			Source:    trackerType,
			AgentID:   agentID,
			Tracker:   tracker,
		}); err != nil {
			uc.logger.Error("inbound sync failed",
				ports.F("tracker_id", trackerID),
				ports.F("error", err.Error()),
			)
		}

		// Outbound: internal → remote
		if _, err := outboundUC.Execute(ctx, outboundsync.Command{
			ProjectID: project.ID,
			Source:    trackerType,
			Tracker:   tracker,
		}); err != nil {
			uc.logger.Error("outbound sync failed",
				ports.F("tracker_id", trackerID),
				ports.F("error", err.Error()),
			)
		}
	}
}

func (uc *SyncIssuesMultiProject) syncTracker(ctx context.Context, trackerID string, tracker output.IssueTracker, agentID string) error {
	// Parse tracker type and database ID from trackerID (format: "type:database_id")
	trackerType, databaseID := ParseTrackerID(trackerID)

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
		now := time.Now()
		iss.SyncedAt = &now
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

func ParseTrackerID(trackerID string) (trackerType, databaseID string) {
	for i, c := range trackerID {
		if c == ':' {
			return trackerID[:i], trackerID[i+1:]
		}
	}
	return trackerID, ""
}
