package postgresql

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// LastActivityByTickets returns, per ticket, when the newest message entered the
// history of any of its threads. Tickets without published messages are absent.
// The newest row of each thread comes from the (thread, position) index.
func (r *Repository) LastActivityByTickets(ctx context.Context, organizationID string, ticketIDs []string) (map[string]time.Time, error) {
	if organizationID == "" {
		return nil, fmt.Errorf("organization_id is required")
	}
	out := make(map[string]time.Time, len(ticketIDs))
	if len(ticketIDs) == 0 {
		return out, nil
	}
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT l.ticket_id::text, max(last.published_at)
		 FROM thr_ticket_threads l
		 CROSS JOIN LATERAL (
		     SELECT m.published_at
		     FROM thr_messages m
		     WHERE m.organization_id = l.organization_id
		       AND m.thread_id = l.thread_id
		       AND m.position IS NOT NULL
		     ORDER BY m.position DESC
		     LIMIT 1
		 ) last
		 WHERE l.organization_id = $1
		   AND l.ticket_id = ANY($2::uuid[])
		 GROUP BY l.ticket_id`,
		organizationID, "{"+strings.Join(ticketIDs, ",")+"}",
	)
	if err != nil {
		return nil, fmt.Errorf("last activity by tickets: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var at time.Time
		if err := rows.Scan(&id, &at); err != nil {
			return nil, fmt.Errorf("scan last activity: %w", err)
		}
		out[id] = at
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("last activity rows: %w", err)
	}
	return out, nil
}
