package output

import (
	"context"
	"time"
)

// NaokifileThread links a thr_threads row to a project+repository Lab scope.
type NaokifileThread struct {
	OrganizationID string
	ProjectID      string
	RepositoryID   string
	ThreadID       string
	Title          string
	CreatedBy      string
	CreatedAt      time.Time
}

// NaokifileThreadRepository persists thr_naokifile_threads relations.
type NaokifileThreadRepository interface {
	// CreateThread inserts thr_threads (type NAOKIFILE) and the relation row.
	CreateThread(ctx context.Context, row NaokifileThread) (*NaokifileThread, error)
	Create(ctx context.Context, row NaokifileThread) (*NaokifileThread, error)
	GetByThread(ctx context.Context, organizationID, threadID string) (*NaokifileThread, error)
	ListByScope(ctx context.Context, organizationID, projectID, repositoryID string) ([]NaokifileThread, error)
}
