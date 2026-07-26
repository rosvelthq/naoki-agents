package list

import (
	"time"

	"naokiagents/service/core/application/interfaces"
)

type MessageItem struct {
	ID        string
	Text      string
	CreatedBy *string
	CreatedAt time.Time
}

type PinItem struct {
	ID        string
	TicketID  string
	Route     string
	Selector  string
	Label     string
	AnchorX   float64
	AnchorY   float64
	PageX     float64
	PageY     float64
	Resolved  bool
	CreatedBy *string
	CreatedAt time.Time
	Messages  []MessageItem
}

type Response struct {
	interfaces.UseCaseBaseResponse
	Items []PinItem
	Total int
}
