package output

import (
	"context"

	"naokiagents/service/core/domain/naokifile"
)

// NaokifileHeadRepository persists mutable, compare-and-swap revision heads.
type NaokifileHeadRepository interface {
	Get(ctx context.Context, organizationID, projectID, repositoryID string) (*naokifile.Head, error)
	Set(ctx context.Context, head naokifile.Head, expectedVersion int64) (*naokifile.Head, error)
	Clear(ctx context.Context, organizationID, projectID, repositoryID string, expectedVersion int64) (*naokifile.Head, error)
}
