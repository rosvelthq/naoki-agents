package tickets

import (
	"encoding/json"
	"time"

	"naokiagents/service/core/domain/commentpin"
	"naokiagents/service/core/domain/ticket"
)

// EffortString serializes effort for JSON responses (read-only fields).
func EffortString(e *ticket.Effort) *string {
	if e == nil {
		return nil
	}
	s := string(*e)
	return &s
}

func AgenticString(ag *ticket.Agentic) *string {
	if ag == nil {
		return nil
	}
	s := string(*ag)
	return &s
}

// nonNilIDs returns a non-nil slice so JSON encodes [] instead of null for
// fields that should always be present as an array.
func nonNilIDs(ids []string) []string {
	if ids == nil {
		return []string{}
	}
	return ids
}

type CreateTicketRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Priority    *int   `json:"priority,omitempty"`
}

type UpdateTicketRequest struct {
	Name            *string `json:"name,omitempty"`
	Description     *string `json:"description,omitempty"`
	Priority        *int    `json:"priority,omitempty"`
	AssignedAgentID *string `json:"assignedAgentId,omitempty"`
	// DueDate is RFC 3339; null clears it, absent leaves it unchanged.
	DueDate json.RawMessage `json:"dueDate,omitempty"`
}

type TransitionRequest struct {
	Status string `json:"status"`
}

type AssignMemberRequest struct {
	AccountID string `json:"accountId"`
}

type TicketMembersDTO struct {
	TicketID   string   `json:"ticketId"`
	AccountIDs []string `json:"accountIds"`
}

type PublishTicketDTO struct {
	TicketID    string `json:"ticketId"`
	MergedPRs   []int  `json:"mergedPrs"`
	MovedToDone bool   `json:"movedToDone"`
	SyncQueued  bool   `json:"syncQueued,omitempty"`
	SyncJobID   string `json:"syncJobId,omitempty"`
}

type BranchStatusDTO struct {
	TicketID string                      `json:"ticketId"`
	Repos    []BranchStatusRepositoryDTO `json:"repos"`
}

type BranchStatusRepositoryDTO struct {
	RepoKey           string `json:"repoKey"`
	BaseBranch        string `json:"baseBranch"`
	HeadBranch        string `json:"headBranch"`
	Behind            int    `json:"behind"`
	Ahead             int    `json:"ahead"`
	Conflict          bool   `json:"conflict"`
	PullRequestNumber int    `json:"pullRequestNumber"`
}

type AddLabelRequest struct {
	Label string `json:"label"`
}

type RemoveLabelRequest struct {
	Label string `json:"label"`
}

type AddRelationRequest struct {
	ToTicketID string `json:"toTicketId"`
	Type       string `json:"type"`
}

type RemoveRelationRequest struct {
	RelationID string `json:"relationId"`
}

type CreateThreadRequest struct {
	Type            string   `json:"type"`
	Name            string   `json:"name,omitempty"`
	AssignedAgentID *string  `json:"assignedAgentId,omitempty"`
	MemberIDs       []string `json:"memberIds,omitempty"`
}

type UpdateThreadRequest struct {
	Name            *string   `json:"name,omitempty"`
	AssignedAgentID *string   `json:"assignedAgentId,omitempty"`
	MemberIDs       *[]string `json:"memberIds,omitempty"`
}

type CreateMessageRequest struct {
	Message         string   `json:"message"`
	AttachmentIDs   []string `json:"attachmentIds,omitempty"`
	ParentMessageID *string  `json:"parentMessageId,omitempty"`
}

type CreateCommentPinRequest struct {
	Route    string              `json:"route"`
	Endpoint *string             `json:"endpoint,omitempty"`
	Context  *commentpin.Context `json:"context,omitempty"`
	Selector string              `json:"selector"`
	Label    string              `json:"label"`
	AnchorX  float64             `json:"anchorX"`
	AnchorY  float64             `json:"anchorY"`
	PageX    float64             `json:"pageX"`
	PageY    float64             `json:"pageY"`
	Message  string              `json:"message"`
}

type CreateCommentPinMessageRequest struct {
	Text string `json:"text"`
}

type UpdateCommentPinRequest struct {
	Resolved bool `json:"resolved"`
}

type CommentPinMessageDTO struct {
	ID        string    `json:"id"`
	Text      string    `json:"text"`
	CreatedBy *string   `json:"createdBy,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
}

type CommentPinDTO struct {
	ID        string                 `json:"id"`
	TicketID  string                 `json:"ticketId"`
	Route     string                 `json:"route"`
	Endpoint  *string                `json:"endpoint"`
	Context   *commentpin.Context    `json:"context"`
	Selector  string                 `json:"selector"`
	Label     string                 `json:"label"`
	AnchorX   float64                `json:"anchorX"`
	AnchorY   float64                `json:"anchorY"`
	PageX     float64                `json:"pageX"`
	PageY     float64                `json:"pageY"`
	Resolved  bool                   `json:"resolved"`
	CreatedBy *string                `json:"createdBy,omitempty"`
	CreatedAt time.Time              `json:"createdAt"`
	Messages  []CommentPinMessageDTO `json:"messages"`
}

type TrackerDTO struct {
	ID             string `json:"id"`
	OrganizationID string `json:"organizationId"`
	Name           string `json:"name"`
	Alias          string `json:"alias"`
	Integration    string `json:"integration"`
}

type TicketDTO struct {
	ID                string           `json:"id"`
	OrganizationID    string           `json:"organizationId"`
	Name              string           `json:"name"`
	Description       string           `json:"description"`
	Kind              string           `json:"kind,omitempty"`
	Status            string           `json:"status"`
	Substatus         string           `json:"subStatus"`
	Agentic           *string          `json:"agentic,omitempty"`
	Priority          int              `json:"priority"`
	Confidence        *int             `json:"confidence,omitempty"`
	Effort            *string          `json:"effort,omitempty"`
	AssignedAgentID   *string          `json:"assignedAgentId,omitempty"`
	AssignedMemberIDs []string         `json:"assignedMemberIds"`
	DueDate           *time.Time       `json:"dueDate,omitempty"`
	ActiveValueTarget string           `json:"activeValueTarget"`
	ActiveRunMode     string           `json:"activeRunMode"`
	Origin            *TicketOriginDTO `json:"origin"`
	CreatedAt         time.Time        `json:"createdAt"`
	UpdatedAt         time.Time        `json:"updatedAt"`
}

type TicketOriginDTO struct {
	ThreadID string `json:"threadId"`
	Position int64  `json:"position"`
}

func OriginDTO(origin *ticket.Origin) *TicketOriginDTO {
	if origin == nil {
		return nil
	}
	return &TicketOriginDTO{ThreadID: origin.ThreadID, Position: origin.Position}
}

type TicketSummaryDTO struct {
	ID                string     `json:"id"`
	OrganizationID    string     `json:"organizationId"`
	Name              string     `json:"name"`
	Kind              string     `json:"kind,omitempty"`
	Status            string     `json:"status"`
	Substatus         string     `json:"subStatus"`
	Agentic           *string    `json:"agentic,omitempty"`
	Priority          int        `json:"priority"`
	Confidence        *int       `json:"confidence,omitempty"`
	Effort            *string    `json:"effort,omitempty"`
	AssignedAgentID   *string    `json:"assignedAgentId,omitempty"`
	AssignedMemberIDs []string   `json:"assignedMemberIds,omitempty"`
	DueDate           *time.Time `json:"dueDate,omitempty"`
}

// BoardRelationDTO is an outgoing relation on a board card.
type BoardRelationDTO struct {
	Type         string `json:"type"`
	ToTicketID   string `json:"toTicketId"`
	ToTicketName string `json:"toTicketName,omitempty"`
}

// BoardTicketDTO carries everything a board card renders in one payload.
type BoardTicketDTO struct {
	ID                string             `json:"id"`
	OrganizationID    string             `json:"organizationId"`
	Name              string             `json:"name"`
	Kind              string             `json:"kind,omitempty"`
	Status            string             `json:"status"`
	Substatus         string             `json:"subStatus"`
	Agentic           *string            `json:"agentic,omitempty"`
	Priority          int                `json:"priority"`
	Confidence        *int               `json:"confidence,omitempty"`
	Effort            *string            `json:"effort,omitempty"`
	AssignedAgentID   *string            `json:"assignedAgentId,omitempty"`
	AssignedMemberIDs []string           `json:"assignedMemberIds"`
	ProjectID         string             `json:"projectId"`
	ProjectName       string             `json:"projectName"`
	TrackerID         string             `json:"trackerId"`
	TrackerAlias      string             `json:"trackerAlias"`
	Labels            []string           `json:"labels"`
	Relations         []BoardRelationDTO `json:"relations"`
	CreatedAt         time.Time          `json:"createdAt"`
	DueDate           *time.Time         `json:"dueDate,omitempty"`
	UpdatedAt         time.Time          `json:"updatedAt"`
	LastActivityAt    time.Time          `json:"lastActivityAt"`
}

type BoardProjectDTO struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// BoardDTO is the single cross-project board snapshot response.
type BoardDTO struct {
	Tickets          []BoardTicketDTO    `json:"tickets"`
	Projects         []BoardProjectDTO   `json:"projects"`
	MembersByProject map[string][]string `json:"membersByProject"`
	// MyRoleByProject maps a project id to the caller's project role name.
	MyRoleByProject map[string]string `json:"myRoleByProject"`
}

type LabelDTO struct {
	Label string `json:"label"`
}

type RelationDTO struct {
	ID             string `json:"id"`
	OrganizationID string `json:"organizationId"`
	FromTicketID   string `json:"fromTicketId"`
	ToTicketID     string `json:"toTicketId"`
	Type           string `json:"type"`
}

type ThreadDTO struct {
	ID              string   `json:"id"`
	OrganizationID  string   `json:"organizationId"`
	Type            string   `json:"type"`
	Name            string   `json:"name,omitempty"`
	AssignedAgentID *string  `json:"assignedAgentId,omitempty"`
	MemberIDs       []string `json:"memberIds,omitempty"`
}

type MessageDTO struct {
	ID              string                 `json:"id"`
	OrganizationID  string                 `json:"organizationId"`
	ParentMessageID *string                `json:"parentMessageId,omitempty"`
	AccountID       *string                `json:"accountId,omitempty"`
	AgentID         *string                `json:"agentId,omitempty"`
	Author          string                 `json:"author"`
	Message         string                 `json:"message"`
	Kind            string                 `json:"kind,omitempty"`
	ToolCallID      *string                `json:"toolCallId,omitempty"`
	ToolName        *string                `json:"toolName,omitempty"`
	ToolCalls       []MessageToolCallDTO   `json:"toolCalls,omitempty"`
	Attachments     []MessageAttachmentDTO `json:"attachments,omitempty"`
	Significance    string                 `json:"significance,omitempty"`
	CreatedAt       time.Time              `json:"createdAt"`
}

type MessageAttachmentDTO struct {
	ObjectID    string `json:"objectId"`
	ContentType string `json:"contentType"`
	Purpose     string `json:"purpose,omitempty"`
	SignedURL   string `json:"signedUrl,omitempty"`
}

type MessageToolCallDTO struct {
	ID           string                 `json:"id"`
	Name         string                 `json:"name"`
	HumanPreview string                 `json:"humanPreview,omitempty"`
	Position     int                    `json:"position"`
	Interaction  *MessageInteractionDTO `json:"interaction,omitempty"`
}

// MessageInteractionDTO is the public UI payload for interactive tools (ask_user).
type MessageInteractionDTO struct {
	Kind        string   `json:"kind"`
	Question    string   `json:"question"`
	Options     []string `json:"options,omitempty"`
	AllowCustom bool     `json:"allowCustom"`
}

type TicketEventDTO struct {
	ID             string          `json:"id"`
	OrganizationID string          `json:"organizationId"`
	TicketID       string          `json:"ticketId"`
	JobID          *string         `json:"jobId,omitempty"`
	Kind           string          `json:"kind"`
	Status         string          `json:"status"`
	Payload        json.RawMessage `json:"payload"`
	CreatedAt      time.Time       `json:"createdAt"`
}

type IDResponse struct {
	ID string `json:"id"`
}
