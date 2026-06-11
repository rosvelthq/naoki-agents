package organization

import "time"

type Skill struct {
	ID             string
	OrganizationID string
	Name           string
	Description    string
	Content        string
	CreatedAt      time.Time
	UpdatedAt      time.Time
}
