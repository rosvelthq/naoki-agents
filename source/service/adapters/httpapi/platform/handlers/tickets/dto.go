package tickets

import (
	"encoding/json"
	"time"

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
}

type TransitionRequest struct {
	Status string `json:"status"`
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
	Type string `json:"type"`
}

type CreateMessageRequest struct {
	Message string `json:"message"`
}

type TrackerDTO struct {
	ID             string `json:"id"`
	OrganizationID string `json:"organizationId"`
	Name           string `json:"name"`
	Alias          string `json:"alias"`
	Integration    string `json:"integration"`
}

type TicketDTO struct {
	ID              string     `json:"id"`
	OrganizationID  string     `json:"organizationId"`
	Name            string     `json:"name"`
	Description     string     `json:"description"`
	Status          string     `json:"status"`
	Substatus       string     `json:"subStatus"`
	Agentic         *string    `json:"agentic,omitempty"`
	Priority        int        `json:"priority"`
	Confidence      *int       `json:"confidence,omitempty"`
	Effort          *string    `json:"effort,omitempty"`
	AssignedAgentID *string    `json:"assignedAgentId,omitempty"`
	DueDate         *time.Time `json:"dueDate,omitempty"`
	CreatedAt       time.Time  `json:"createdAt"`
	UpdatedAt       time.Time  `json:"updatedAt"`
}

type TicketSummaryDTO struct {
	ID              string  `json:"id"`
	OrganizationID  string  `json:"organizationId"`
	Name            string  `json:"name"`
	Status          string  `json:"status"`
	Substatus       string  `json:"subStatus"`
	Agentic         *string `json:"agentic,omitempty"`
	Priority        int     `json:"priority"`
	Confidence      *int    `json:"confidence,omitempty"`
	Effort          *string `json:"effort,omitempty"`
	AssignedAgentID *string `json:"assignedAgentId,omitempty"`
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
	ID             string `json:"id"`
	OrganizationID string `json:"organizationId"`
	Type           string `json:"type"`
}

type MessageDTO struct {
	ID             string    `json:"id"`
	OrganizationID string    `json:"organizationId"`
	Author         string    `json:"author"`
	Message        string    `json:"message"`
	CreatedAt      time.Time `json:"createdAt"`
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
