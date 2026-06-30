package postgresql

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"naokiagents/service/core/domain/ticketevent"
)

func (r *Repository) ListByTicket(ctx context.Context, ticketID string, offset, limit int) ([]ticketevent.Event, int, error) {
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT `+eventColumns+`, count(*) OVER() AS total
		 FROM tkt_events
		 WHERE organization_id = $1 AND ticket_id = $2
		 ORDER BY created_at DESC, id
		 OFFSET $3 LIMIT NULLIF($4, 0)`,
		r.org.ID(), ticketID, offset, limit,
	)
	if err != nil {
		return nil, 0, fmt.Errorf("query ticket events: %w", err)
	}
	defer rows.Close()

	var items []ticketevent.Event
	var total int
	for rows.Next() {
		var e ticketevent.Event
		var kindStr, statusStr string
		var payload []byte
		var jobID sql.NullString
		if err := rows.Scan(&e.ID, &e.OrganizationID, &e.TicketID, &jobID, &kindStr, &statusStr, &payload, &e.CreatedAt, &total); err != nil {
			return nil, 0, fmt.Errorf("scan ticket event: %w", err)
		}
		if jobID.Valid {
			e.JobID = jobID.String
		}
		e.Kind = ticketevent.Kind(kindStr)
		e.Status = ticketevent.Status(statusStr)
		if len(payload) == 0 {
			e.Payload = json.RawMessage("{}")
		} else {
			e.Payload = payload
		}
		items = append(items, e)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate ticket events: %w", err)
	}
	return items, total, nil
}
