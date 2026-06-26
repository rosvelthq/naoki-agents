package list

import (
	"time"

	"naokiagents/service/core/application/interfaces"
)

type ConversationItem struct {
	ID         string
	Title      *string
	CreatedAt  time.Time
	UpdatedAt  time.Time
	ArchivedAt *time.Time
}

type Response struct {
	interfaces.UseCaseBaseResponse
	Items []ConversationItem
}
