package tickettracker

import (
	"fmt"
	"time"
)

type Integration string

const (
	IntegrationInternal Integration = "INTERNAL"
	IntegrationJira     Integration = "JIRA"
	IntegrationLinear   Integration = "LINEAR"
	IntegrationGitHub   Integration = "GITHUB"
)

var validIntegrations = map[Integration]bool{
	IntegrationInternal: true,
	IntegrationJira:     true,
	IntegrationLinear:   true,
	IntegrationGitHub:   true,
}

func ParseIntegration(s string) (Integration, error) {
	i := Integration(s)
	if !validIntegrations[i] {
		return "", fmt.Errorf("invalid integration: %q", s)
	}
	return i, nil
}

type TicketTracker struct {
	ID             string
	OrganizationID string
	ProjectID      string
	Name           string
	Alias          string
	Integration    Integration
	CreatedAt      time.Time
	UpdatedAt      time.Time
}
