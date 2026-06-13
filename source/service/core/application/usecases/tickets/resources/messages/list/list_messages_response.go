package list

import (
	"naokiagents/service/core/application/interfaces"
	"time"
)

type MessageItem struct {
	ID        string
	Author    string
	Message   string
	CreatedAt time.Time
}

type Response struct {
	interfaces.UseCaseBaseResponse
	Items []MessageItem
	Total int
}
