package postgresql

import (
	"naokiagents/service/core/domain/chat"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
	"naokiagents/services/conversations"
)

var _ output.ChatRepository = (*Repository)(nil)

type Repository struct {
	org           input.CurrentOrganization
	conversations conversations.Conversations
}

func NewRepository(org input.CurrentOrganization, service conversations.Conversations) *Repository {
	if org == nil {
		panic("chatrepository: current organization is required")
	}
	if service == nil {
		panic("chatrepository: conversations service is required")
	}
	return &Repository{org: org, conversations: service}
}

func legacyConversation(value conversations.Thread) chat.Conversation {
	createdBy := ""
	if value.CreatedBy != nil {
		createdBy = *value.CreatedBy
	}
	return chat.Conversation{
		ID: value.ID, OrganizationID: value.OrganizationID, Title: value.Title,
		CreatedBy: createdBy, CreatedAt: value.CreatedAt, UpdatedAt: value.UpdatedAt,
		ArchivedAt: value.ArchivedAt,
	}
}

func mapConversationError(err error) error {
	switch err {
	case conversations.ErrNotFound:
		return chat.ErrNotFound
	case conversations.ErrInvalid:
		return chat.ErrInvalid
	case conversations.ErrLeaseBusy:
		return chat.ErrBusy
	default:
		return err
	}
}
