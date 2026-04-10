package output

import (
	"context"

	"naokiagents/core/domain/tracker"
)

// SchemaStore persists tracker schema discovery results and field mappings.
type SchemaStore interface {
	SaveDiscoveryResult(ctx context.Context, result *tracker.DiscoveryResult) error
	GetFieldMappings(ctx context.Context, trackerID string) ([]tracker.FieldMapping, error)
	UpdateProcessableStatuses(ctx context.Context, trackerID string, statuses []string) error
}
