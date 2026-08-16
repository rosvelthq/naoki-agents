package postgresql

import (
	"context"
	"fmt"
	"time"

	"naokiagents/service/infrastructure/postgresql"
)

func (r *Repository) Claim(ctx context.Context, eventRID, eventType string, providerCreatedAt time.Time) (bool, error) {
	if eventRID == "" || eventType == "" || providerCreatedAt.IsZero() {
		return false, fmt.Errorf("event_rid, type, and provider_created_at are required")
	}
	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`INSERT INTO bil_webhook_events (event_rid, type, provider_created_at)
		 VALUES ($1, $2, $3)`,
		eventRID, eventType, providerCreatedAt,
	)
	if err != nil {
		if postgresql.IsUniqueViolation(err) {
			return false, nil
		}
		return false, fmt.Errorf("claim bil_webhook_events: %w", err)
	}
	return true, nil
}
