package postgresql

import (
	"context"
	"fmt"
)

func (r *Repository) CountNonSystemByTicket(ctx context.Context, organizationID, ticketID string) (int64, error) {
	if organizationID == "" || ticketID == "" {
		return 0, fmt.Errorf("organization_id and ticket_id are required")
	}
	var n int64
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT COUNT(*)
		 FROM thr_ticket_threads l
		 JOIN thr_threads t
		   ON t.organization_id = l.organization_id
		  AND t.id = l.thread_id
		 WHERE l.organization_id = $1
		   AND l.ticket_id = $2
		   AND t.type <> 'SYSTEM'`,
		organizationID, ticketID,
	).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("count non-system thr_threads: %w", err)
	}
	return n, nil
}
