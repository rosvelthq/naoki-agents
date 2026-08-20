package chat

import (
	"encoding/json"
	"time"
)

type conversationDTO struct {
	ID             string     `json:"id"`
	OrganizationID string     `json:"organizationId"`
	Title          *string    `json:"title"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
	ArchivedAt     *time.Time `json:"archived_at,omitempty"`
}

type listConversationsResponse struct {
	Conversations []conversationDTO `json:"conversations"`
}

type createConversationRequest struct {
	Title *string `json:"title"`
}

type updateConversationRequest struct {
	Title    *string `json:"title"`
	Archived *bool   `json:"archived"`
}

type sendMessageRequest struct {
	Content       string   `json:"content"`
	Model         string   `json:"model"`
	Mode          string   `json:"mode"`
	AttachmentIDs []string `json:"attachmentIds,omitempty"`
}

type messageDTO struct {
	ID             string          `json:"id"`
	OrganizationID string          `json:"organizationId"`
	Position       int64           `json:"position"`
	Role           string          `json:"role"`
	AccountID      *string         `json:"account_id,omitempty"`
	Content        json.RawMessage `json:"content"`
	CreatedAt      time.Time       `json:"created_at"`
	Interrupted    bool            `json:"interrupted"`
}

type listMessagesResponse struct {
	Messages []messageDTO `json:"messages"`
}
