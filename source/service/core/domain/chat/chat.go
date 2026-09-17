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
	CallID           string          `json:"call_id"`
	ToolName         string          `json:"tool_name"`
	Arguments        json.RawMessage `json:"arguments"`
	ThoughtSignature string          `json:"thought_signature,omitempty"`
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

// ConversationContext tracks information already collected from the user during
// a conversation, avoiding redundant questions. It is built by analyzing the
// conversation history and passed to the system prompt generator.
type ConversationContext struct {
	// AnsweredTopics maps topic identifiers to their collected answers.
	// Keys: product_surface, target_user, design_style, core_job, runtime_framework, etc.
	AnsweredTopics map[string]AnsweredTopic
	// ProductType is the resolved product type (web, mobile, api, backend) if known.
	ProductType string
	// DesignStyle is the chosen visual style if already selected.
	DesignStyle string
}

// AnsweredTopic represents a question topic that has already been answered.
type AnsweredTopic struct {
	// Question is the original question text asked to the user.
	Question string
	// Answer is the user's response.
	Answer string
	// Source indicates how this was collected: "ask_user", "inferred", "design_canvas".
	Source string
}

// TopicKey constants for known question topics.
const (
	TopicProductSurface    = "product_surface"
	TopicTargetUser        = "target_user"
	TopicCoreJob           = "core_job"
	TopicDesignStyle       = "design_style"
	TopicRuntimeFramework  = "runtime_framework"
	TopicMustHaveV1        = "must_have_v1"
	TopicPrimaryWorkflow   = "primary_workflow"
	TopicAuthMethod        = "auth_method"
	TopicDataModel         = "data_model"
)
