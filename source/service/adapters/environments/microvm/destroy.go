package microvm

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"naokiagents/service/core/ports/output"
)

var ErrDestroyPending = errors.New("node-agent destroy not confirmed yet")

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
				output.ErrInfrastructure,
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
