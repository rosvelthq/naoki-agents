package list

import (
	"encoding/json"
	"time"

	"naokiagents/service/core/application/interfaces"
)

type EventItem struct {
	ID        string
	TicketID  string
	JobID     string
	Kind      string
	Status    string
	Payload   json.RawMessage
	CreatedAt time.Time
}

type Response struct {
	interfaces.UseCaseBaseResponse
	Items []EventItem
	Total int
}
