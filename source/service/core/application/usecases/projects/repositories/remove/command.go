package remove

type Command struct {
	OrganizationID string
	ProjectID      string
	Refs           []string
}
