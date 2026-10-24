package environmentimages

import (
	"context"
	"fmt"

	"naokiagents/service/core/application/library/jobenqueue"
	naokifileenqueue "naokiagents/service/core/application/library/jobenqueue/naokifileevaluation"
	"naokiagents/service/core/domain/job"
)

// RequestRebuild reuses repository evaluation, including its repository
// lock. The queue atomically deduplicates the stable key across racing creates;
// terminal jobs do not prevent a later rebuild. The lookup also finds active
// manual evaluations, whose keys carry a retry suffix.
func (s *service) RequestRebuild(ctx context.Context, organizationID, repositoryID string) error {
	active, err := s.queue.ListByKeys(ctx, []string{job.RepositoryKey(repositoryID)}, true)
	if err != nil {
		return fmt.Errorf("list image rebuilds: %w", err)
	}
	for _, pending := range active {
		if pending.Kind == job.KindNaokifileEvaluation && pending.OrganizationID == organizationID {
			return nil
		}
	}
	_, err = s.dispatch.Enqueue(ctx, naokifileenqueue.JobRequest{
		JobConfiguration: jobenqueue.JobConfiguration{OrgID: organizationID},
		RepositoryID:     repositoryID,
	})
	if err != nil {
		return fmt.Errorf("enqueue image rebuild: %w", err)
	}
	return nil
}
