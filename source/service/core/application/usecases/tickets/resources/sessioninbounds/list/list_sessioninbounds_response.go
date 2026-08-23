package list

import (
	"naokiagents/service/core/application/interfaces"
	"time"
)

type InboundItem struct {
	ID            string
	AccountID     string
	Delivery      string
	Content       string
	Model         *string
	AttachmentIDs []string
	MessageID     *string
	CreatedAt     time.Time
}

type Response struct {
	interfaces.UseCaseBaseResponse
	Items []InboundItem
}
