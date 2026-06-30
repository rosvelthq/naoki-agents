package input

// ScopeContext holds mutable per-scope organization state, bound once at request or job boundaries.
type ScopeContext interface {
	OrganizationID() string
	SetOrganizationID(id string)
}
