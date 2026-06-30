package currentorganization

import "naokiagents/service/core/ports/input"

// Organization implements CurrentOrganization for a single org ID.
type Organization struct {
	id string
}

// New returns a standalone CurrentOrganization for paths without DI scope binding.
func New(id string) *Organization {
	return &Organization{id: id}
}

var _ input.CurrentOrganization = (*Organization)(nil)

func (o *Organization) ID() string {
	return o.id
}

// ReadonlyOrganization exposes ScopeContext as a readonly CurrentOrganization.
type ReadonlyOrganization struct {
	ctx input.ScopeContext
}

// FromScopeContext wraps scope organization state for repositories and use cases.
func FromScopeContext(ctx input.ScopeContext) *ReadonlyOrganization {
	return &ReadonlyOrganization{ctx: ctx}
}

var _ input.CurrentOrganization = (*ReadonlyOrganization)(nil)

func (o *ReadonlyOrganization) ID() string {
	return o.ctx.OrganizationID()
}
