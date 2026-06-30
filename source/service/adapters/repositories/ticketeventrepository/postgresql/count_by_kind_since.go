package postgresql

import (
	"context"
	"fmt"
	"time"

	"naokiagents/service/core/domain/ticketevent"
)

// CountByKindSince returns the count of events for (ticketID, kind)
// with created_at > since.
func (r *Repository) CountByKindSince(ctx context.Context, ticketID string, kind ticketevent.Kind, since time.Time) (int, error) {
	const q = `
		SELECT COUNT(*) FROM tkt_events
		WHERE organization_id = $1 AND ticket_id = $2 AND kind = $3 AND created_at > $4`

	var n int
	err := r.pg.Conn(ctx).QueryRowContext(ctx, q, r.org.ID(), ticketID, string(kind), since).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("count by kind since: %w", err)
	}
	return n, nil
}
