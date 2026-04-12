package create

type Command struct {
	AccountID      string
	OrganizationID string
	TrackerID      string
	Name           string
	Description    string
	Priority       *int
}
