package organization

type Organization struct {
	ID               string
	Name             string
	Namespace        string
	CreatorAccountID string
}

type OrganizationWithMembership struct {
	Organization
	IsOrganizationOwner bool
	RoleID              *string
}
