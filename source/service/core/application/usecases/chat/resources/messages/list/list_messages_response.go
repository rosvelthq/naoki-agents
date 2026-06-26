package list

import (
	"encoding/json"
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/chat"
)

type MessageItem struct {
	ID          string
	Position    int64
	Role        chat.Role
	AccountID   *string
	Content     json.RawMessage
	CreatedAt   time.Time
	Interrupted bool
}

type Response struct {
	interfaces.UseCaseBaseResponse
	Items []MessageItem
}
