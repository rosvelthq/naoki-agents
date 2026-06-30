package currentorganization

import "naokiagents/service/core/ports/input"

// ScopeContext is mutable organization state for one DI scope.
type ScopeContext struct {
	organizationID string
	bound          bool
}

func NewScopeContext() *ScopeContext {
	return &ScopeContext{}
}

var _ input.ScopeContext = (*ScopeContext)(nil)

func (c *ScopeContext) OrganizationID() string {
	return c.organizationID
}

func (c *ScopeContext) SetOrganizationID(id string) {
	if c.bound {
		panic("currentorganization: organization ID already bound in scope")
	}
	c.organizationID = id
	c.bound = true
}
