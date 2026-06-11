package organization

import "time"

type AgentStatus string

const (
	AgentStatusActive   AgentStatus = "ACTIVE"
	AgentStatusDisabled AgentStatus = "DISABLED"
)

type Agent struct {
	ID             string
	OrganizationID string
	Name           string
	Description    string
	Status         AgentStatus
	CreatedAt      time.Time
	UpdatedAt      time.Time
}
