package update

type Command struct {
	OrganizationID string
	TicketID       string
	Name           *string
	Description    *string
	Priority       *int
}
