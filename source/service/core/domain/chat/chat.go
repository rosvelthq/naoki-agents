package chat

import (
	"encoding/json"
	"time"
)

type Role string

const (
	RoleUser       Role = "user"
	RoleAssistant  Role = "assistant"
	RoleToolResult Role = "tool_result"
)

func (r Role) Valid() bool {
	switch r {
	case RoleUser, RoleAssistant, RoleToolResult:
		return true
	default:
		return false
	}
}

type MemberRole string

const (
	MemberRoleOwner       MemberRole = "owner"
	MemberRoleParticipant MemberRole = "participant"
)

func (r MemberRole) Valid() bool {
	switch r {
	case MemberRoleOwner, MemberRoleParticipant:
		return true
	default:
		return false
	}
}

type Conversation struct {
	ID                   string
	OrganizationID       string
	Title                *string
	CreatedBy            string
	CreatedAt            time.Time
	UpdatedAt            time.Time
	ArchivedAt           *time.Time
	CurrentSendID        *string
	CurrentSendAccountID *string
	CurrentSendStartedAt *time.Time
}

type Member struct {
	OrganizationID string
	ConversationID string
	AccountID      string
	Role           MemberRole
	JoinedAt       time.Time
}

type Message struct {
	ID             string
	OrganizationID string
	ConversationID string
	Position       int64
	Role           Role
	AccountID      *string
	Content        json.RawMessage
	CreatedAt      time.Time
	Interrupted    bool
}

type UserContent struct {
	Text        string              `json:"text"`
	Attachments []MessageAttachment `json:"attachments,omitempty"`
}

type MessageAttachment struct {
	ObjectID    string `json:"objectId"`
	ContentType string `json:"contentType"`
	Purpose     string `json:"purpose,omitempty"`
}

type AssistantContent struct {
	Text             string            `json:"text"`
	ReasoningContent string            `json:"reasoning_content"`
	ToolCalls        []ToolCallContent `json:"tool_calls"`
}

type ToolCallContent struct {
	CallID    string          `json:"call_id"`
	ToolName  string          `json:"tool_name"`
	Arguments json.RawMessage `json:"arguments"`
}

type ToolResultContent struct {
	CallID string  `json:"call_id"`
	Output string  `json:"output"`
	Error  *string `json:"error"`
}

type LeaseAcquireResult string

const (
	LeaseAcquired LeaseAcquireResult = "acquired"
	LeaseBusy     LeaseAcquireResult = "busy"
	LeaseNotFound LeaseAcquireResult = "not_found"
)
