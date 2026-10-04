package threadsv2

import (
	"encoding/json"
	"time"

	"naokiagents/services/conversations"
)

// ThreadDTO is a thread on /v2.
type ThreadDTO struct {
	ID                 string     `json:"id"`
	OrganizationID     string     `json:"organizationId"`
	Type               string     `json:"type"`
	Title              *string    `json:"title,omitempty"`
	Name               *string    `json:"name,omitempty"`
	CreatedBy          *string    `json:"createdBy,omitempty"`
	AssignedAgentID    *string    `json:"assignedAgentId,omitempty"`
	TicketID           *string    `json:"ticketId,omitempty"`
	ForkedFromThreadID *string    `json:"forkedFromThreadId,omitempty"`
	ForkedAtPosition   *int64     `json:"forkedAtPosition,omitempty"`
	CreatedAt          time.Time  `json:"createdAt"`
	UpdatedAt          time.Time  `json:"updatedAt"`
	ArchivedAt         *time.Time `json:"archivedAt,omitempty"`
}

// StateDTO is the thread's derived state. An empty field means the default
// (no mode set, the platform's own agent).
type StateDTO struct {
	Mode    string `json:"mode"`
	AgentID string `json:"agentId"`
	// RunningTurnID is the turn in progress; empty when none is. A turn on a
	// crashed replica never ends, so clients bound how long they follow it.
	RunningTurnID string `json:"runningTurnId"`
}

// PendingAskDTO is the interactive call still waiting for its answer: the
// assistant row that asked, the call inside it, and the UI to render.
type PendingAskDTO struct {
	MessageID   string                     `json:"messageId"`
	CallID      string                     `json:"callId"`
	Interaction *conversations.Interaction `json:"interaction"`
}

type ThreadResponse struct {
	Thread     ThreadDTO      `json:"thread"`
	State      StateDTO       `json:"state"`
	PendingAsk *PendingAskDTO `json:"pendingAsk,omitempty"`
}

// AuthorDTO says who wrote a row: a user (id = account), an agent (id = the
// catalog agent; none means the platform's own) or the system.
type AuthorDTO struct {
	Kind string  `json:"kind"`
	ID   *string `json:"id,omitempty"`
}

const (
	authorUser   = "user"
	authorAgent  = "agent"
	authorSystem = "system"
)

// MessageDTO is a row on /v2. It carries the human view and nothing of the
// provider part: no raw arguments, outputs or signatures leave through here.
type MessageDTO struct {
	ID              string          `json:"id"`
	Position        int64           `json:"position"`
	Type            string          `json:"type"`
	Author          AuthorDTO       `json:"author"`
	TurnID          *string         `json:"turnId"`
	ParentMessageID *string         `json:"parentMessageId"`
	ToolCallID      *string         `json:"toolCallId"`
	View            json.RawMessage `json:"view"`
	// Status is set on tool results only: "error" when the view has one.
	Status      string     `json:"status,omitempty"`
	Redacted    bool       `json:"redacted"`
	PublishedAt *time.Time `json:"publishedAt"`
	CreatedAt   time.Time  `json:"createdAt"`
	// Attachments are the files a user sent with the row, with fresh signed
	// URLs. They live beside the row (thr_message_attachments), not in its view.
	Attachments []AttachmentDTO `json:"attachments,omitempty"`
}

// AttachmentDTO is one file sent with a message.
type AttachmentDTO struct {
	ObjectID    string `json:"objectId"`
	ContentType string `json:"contentType"`
	Purpose     string `json:"purpose,omitempty"`
	SignedURL   string `json:"signedUrl,omitempty"`
}

// MessagesResponse is one page, oldest first. HasMore says rows exist past
// the page in the direction it was read: older ones for the newest page and
// for before=, newer ones for after=.
type MessagesResponse struct {
	Messages []MessageDTO `json:"messages"`
	HasMore  bool         `json:"hasMore"`
	// Authors names the people who wrote the page's user rows, keyed by
	// accountId: only people the reader already sees in this thread.
	Authors map[string]AuthorInfoDTO `json:"authors,omitempty"`
}

// AuthorInfoDTO is how a person is shown. The app identifies people by email.
type AuthorInfoDTO struct {
	Email string `json:"email"`
}

func toThreadDTO(t conversations.Thread) ThreadDTO {
	return ThreadDTO{
		ID:                 t.ID,
		OrganizationID:     t.OrganizationID,
		Type:               string(t.Type),
		Title:              t.Title,
		Name:               t.Name,
		CreatedBy:          t.CreatedBy,
		AssignedAgentID:    t.AssignedAgentID,
		TicketID:           t.TicketID,
		ForkedFromThreadID: t.ForkedFromThreadID,
		ForkedAtPosition:   t.ForkedAtPosition,
		CreatedAt:          t.CreatedAt,
		UpdatedAt:          t.UpdatedAt,
		ArchivedAt:         t.ArchivedAt,
	}
}

func toMessageDTO(m conversations.Message) MessageDTO {
	dto := MessageDTO{
		ID:              m.ID,
		Type:            string(m.Type),
		Author:          authorOf(m),
		TurnID:          m.TurnID,
		ParentMessageID: m.ParentMessageID,
		ToolCallID:      m.ToolCallID,
		View:            m.Payload.View,
		Redacted:        m.Redacted(),
		PublishedAt:     m.PublishedAt,
		CreatedAt:       m.CreatedAt,
	}
	if m.Position != nil {
		dto.Position = *m.Position
	}
	if m.Type == conversations.TypeToolResult {
		dto.Status = "ok"
		if toolResultView(m).Error != "" {
			dto.Status = "error"
		}
	}
	return dto
}

func authorOf(m conversations.Message) AuthorDTO {
	switch m.Type {
	case conversations.TypeUser:
		return AuthorDTO{Kind: authorUser, ID: m.AccountID}
	case conversations.TypeAssistant:
		return AuthorDTO{Kind: authorAgent, ID: m.AgentID}
	case conversations.TypeToolResult:
		// A tool result is a person's only when a human answered the call.
		if m.AccountID != nil {
			return AuthorDTO{Kind: authorUser, ID: m.AccountID}
		}
		if by := toolResultView(m).AnsweredBy; by != "" {
			return AuthorDTO{Kind: authorUser, ID: &by}
		}
	}
	return AuthorDTO{Kind: authorSystem}
}

// toolResultView decodes what the DTO needs from a tool result's view; a view
// that does not decode reads as an ok, unanswered result.
func toolResultView(m conversations.Message) conversations.ToolResultView {
	var v conversations.ToolResultView
	_ = m.Payload.DecodeView(&v)
	return v
}
