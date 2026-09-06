package awslambda

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"naokiagents/service/core/ports/output/pod"
)

// ErrDestroyPending reports a DELETE the provisioner accepted but did not
// confirm within the caller's budget. The destroy worker finishes
// asynchronously and the platform sweeper re-invokes it for projects stuck in
// destroying, so this is not a teardown failure.
var ErrDestroyPending = errors.New("provisioner destroy not confirmed yet")

// waitUntilDestroyed polls GET until the project row is gone (404) or the
// provisioner reports destroy_failed. Status "destroying" keeps polling —
// DELETE re-invokes the worker when stuck.
func waitUntilDestroyed(
	ctx context.Context,
	c *client,
	projectID string,
	pollInterval time.Duration,
) error {
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	for {
		project, err := c.get(ctx, projectID)
		var apiErr *apiError
		if errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusNotFound {
			return nil
		}
		if err != nil {
			if ctx.Err() != nil {
				return fmt.Errorf("%w: project %q", ErrDestroyPending, projectID)
			}
			return fmt.Errorf("poll project destroy %q: %w", projectID, err)
		}
		if project.Status == "destroy_failed" {
			reason := project.Error
			if reason == "" {
				reason = "destroy_failed"
			}
			return fmt.Errorf(
				"destroy project %q: %w: %s",
				projectID,
				pod.ErrInfrastructure,
				reason,
			)
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("%w: project %q", ErrDestroyPending, projectID)
		case <-ticker.C:
		}
	}
}
