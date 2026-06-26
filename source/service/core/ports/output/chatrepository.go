package output

import (
	"context"
	"time"

	"naokiagents/service/core/domain/chat"
)

type ChatRepository interface {
	CreateConversationWithOwner(ctx context.Context, conv chat.Conversation, ownerAccountID string) (chat.Conversation, error)
	GetConversation(ctx context.Context, orgID, id string) (chat.Conversation, error)
	ListConversations(ctx context.Context, orgID, accountID string, archived bool) ([]chat.Conversation, error)
	UpdateConversation(ctx context.Context, conv chat.Conversation) error
	AppendMessage(ctx context.Context, msg chat.Message) (chat.Message, error)
	ListMessages(ctx context.Context, conversationID string, cursor int64, limit int) ([]chat.Message, error)
	GetMessage(ctx context.Context, conversationID, messageID string) (chat.Message, error)
	MarkLastAssistantInterrupted(ctx context.Context, conversationID string) error

	AcquireSendLease(ctx context.Context, orgID, conversationID, accountID, leaseID string, timeout time.Duration) (chat.LeaseAcquireResult, error)
	ReleaseSendLease(ctx context.Context, conversationID, leaseID string, markInterrupted bool) error
}
