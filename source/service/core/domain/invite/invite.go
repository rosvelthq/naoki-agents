package invite

import "time"

type InviteToken struct {
	ID             string
	Token          string
	OrganizationID string
	Email          string
	RoleID         string
	AcceptedBy     *string
	ExpiresAt      time.Time
	CreatedAt      time.Time
	Used           bool
}
