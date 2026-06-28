package assistantwrites

import (
	"context"
	"fmt"
)

// resolveTracker maps a project id to its default tracker id. It returns a
// user-facing message (and empty id) when the project is missing or has no
// tracker, so the tool can surface guidance instead of failing the run.
func (s *service) resolveTracker(ctx context.Context, projectID string) (trackerID string, msg string, err error) {
	if projectID == "" {
		return "", fmt.Sprintf("%s: provide either `project_id` or `tracker_id`.", createTicketName), nil
	}
	trackers, _, err := s.deps.Trackers.ListByProject(ctx, projectID, 0, 1)
	if err != nil {
		return "", "", err
	}
	if len(trackers) == 0 {
		return "", fmt.Sprintf("No tracker found for project %s. The project may not exist or you may lack access.", projectID), nil
	}
	return trackers[0].ID, "", nil
}
