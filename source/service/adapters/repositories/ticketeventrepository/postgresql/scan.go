package postgresql

import (
	"database/sql"
	"encoding/json"

	"naokiagents/service/core/domain/ticketevent"
)

func scanEvent(row interface {
	Scan(dest ...any) error
}) (ticketevent.Event, error) {
	var e ticketevent.Event
	var kindStr, statusStr string
	var payload []byte
	var jobID sql.NullString
	if err := row.Scan(&e.ID, &e.OrganizationID, &e.TicketID, &jobID, &kindStr, &statusStr, &payload, &e.CreatedAt); err != nil {
		return ticketevent.Event{}, err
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
	return e, nil
}

const eventColumns = `id, organization_id, ticket_id, job_id, kind, status, payload, created_at`
