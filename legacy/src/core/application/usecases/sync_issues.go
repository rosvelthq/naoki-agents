package usecases

import (
	syncissues "naokiagents/core/application/usecases/issues/sync"
	"naokiagents/core/ports/output"
)

type SyncIssues = syncissues.SyncIssues
type SyncIssuesMultiProject = syncissues.SyncIssuesMultiProject

func NewSyncIssues(tracker output.IssueTracker, jobQueue output.JobQueue, logger output.Logger) *SyncIssues {
	return syncissues.NewSyncIssues(tracker, jobQueue, logger)
}

func NewSyncIssuesMultiProject(
	trackers map[string]output.IssueTracker,
	trackerInternalIDs map[string]string,
	registry output.ProjectRegistry,
	issueStore output.IssueStore,
	jobQueue output.JobQueue,
	logger output.Logger,
) *SyncIssuesMultiProject {
	return syncissues.NewSyncIssuesMultiProject(trackers, trackerInternalIDs, registry, issueStore, jobQueue, logger)
}

func parseTrackerID(trackerID string) (trackerType, databaseID string) {
	return syncissues.ParseTrackerID(trackerID)
}
