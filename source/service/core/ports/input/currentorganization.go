package input

// CurrentOrganization is the readonly organization view for scoped repositories and services.
// OrganizationID comes from the scope's ScopeContext, bound once by the composition root.
type CurrentOrganization interface {
	ID() string
}
