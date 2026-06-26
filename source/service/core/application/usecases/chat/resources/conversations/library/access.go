package library

import "naokiagents/service/core/domain/chat"

// RequireOwner returns ErrNotFound when the account is not the conversation creator.
func RequireOwner(conv chat.Conversation, accountID string) error {
	if conv.CreatedBy != accountID {
		return chat.ErrNotFound
	}
	return nil
}

// RequireWritable returns ErrNotFound when the conversation is archived.
func RequireWritable(conv chat.Conversation) error {
	if conv.ArchivedAt != nil {
		return chat.ErrNotFound
	}
	return nil
}
