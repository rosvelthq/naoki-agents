package output

import (
	"context"

	"naokiagents/service/core/domain/vcs"
)

// VCSLinkSetupRepository persists vcs_link_setups: repositories being created
// from a template, scoped to the current organization.
type VCSLinkSetupRepository interface {
	// Create inserts a setup and returns its id.
	Create(ctx context.Context, setup vcs.LinkSetup) (string, error)

	// SetJob records the job that carries the setup.
	SetJob(ctx context.Context, id, jobID string) error

	// Advance moves the setup to stage. errText is stored for LinkSetupFailed
	// and cleared otherwise; linkID is stored when non-empty (an empty one
	// keeps the current value).
	Advance(ctx context.Context, id string, stage vcs.LinkSetupStage, errText, linkID string) error

	// Remove deletes a setup. Used when enqueueing found the same work already
	// queued under another setup.
	Remove(ctx context.Context, id string) error

	// GetByID returns one setup, or (nil, nil) when not found.
	GetByID(ctx context.Context, id string) (*vcs.LinkSetup, error)

	// ListByProject returns the project's setups, newest first, at most limit.
	ListByProject(ctx context.Context, projectID string, limit int) ([]vcs.LinkSetup, error)
}
