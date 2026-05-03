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
	ID          string
	ProjectID   string
	Name        string
	Alias       string
	Integration Integration
	CreatedAt   time.Time
	UpdatedAt   time.Time

	// OrganizationID is derived via projects on read; not a column on
	// ticket_trackers. Repository SELECTs JOIN through projects to
	// populate it so authorization callers can keep their existing
	// `tracker.OrganizationID == cmd.OrganizationID` checks.
	OrganizationID string
}
