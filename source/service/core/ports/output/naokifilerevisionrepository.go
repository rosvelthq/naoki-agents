package output

import (
	"context"

	"naokiagents/service/core/domain/naokifile"
)

// NaokifileRevisionRepository persists immutable NAOKIFILE content snapshots.
type NaokifileRevisionRepository interface {
	Create(ctx context.Context, revision naokifile.Revision) (*naokifile.Revision, error)
	Get(ctx context.Context, organizationID, projectID, repositoryID, revisionID string) (*naokifile.Revision, error)
	Decide(ctx context.Context, revision naokifile.Revision, expectedState naokifile.ProposalState) (*naokifile.Revision, error)
}
