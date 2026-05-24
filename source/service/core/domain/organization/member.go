package organization

type Member struct {
	ID                  string
	AccountID           string
	OrganizationID      string
	IsOrganizationOwner bool
	RoleID              *string // nil for owners
	Status              string  // ACTIVE | INVITED | DISABLED
	Email               string
}
