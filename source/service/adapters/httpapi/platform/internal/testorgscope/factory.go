// Package testorgscope builds org-scoped DI scopes for platform handler tests
// without importing presentation bootstrap internals.
package testorgscope

import (
	"context"

	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	currentorganization "naokiagents/service/core/application/services/currentorganization"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/infrastructure/di"
)

// Factory mirrors composition.App scope creation for adapter-layer tests.
type Factory struct {
	container *di.Container
}

// New returns a factory with scope services registered on its DI container.
func New() *Factory {
	c := di.New()
	registerScopeServices(c)
	return &Factory{container: c}
}

// Container exposes the underlying DI container for test registration.
func (f *Factory) Container() *di.Container {
	return f.container
}

// BindOrg sets a test request scope on the context.
func (f *Factory) BindOrg(ctx context.Context, orgID string) context.Context {
	s := f.container.NewScope()
	di.Resolve[input.ScopeContext](s).SetOrganizationID(orgID)
	ctx, err := requestscope.Set(ctx, s)
	if err != nil {
		panic(err)
	}
	ctx = currentorganization.WithContextOrganizationID(ctx, orgID)
	return ctx
}

// Scope is a convenience helper for unit tests that seed use cases directly.
func Scope(orgID string) *di.Scope {
	f := New()
	s := f.container.NewScope()
	di.Resolve[input.ScopeContext](s).SetOrganizationID(orgID)
	return s
}

func registerScopeServices(c *di.Container) {
	di.Register[input.ScopeContext](c, di.Scoped, func(*di.Scope) input.ScopeContext {
		return currentorganization.NewScopeContext()
	})
	di.Register[input.CurrentOrganization](c, di.Scoped, func(s *di.Scope) input.CurrentOrganization {
		return currentorganization.FromScopeContext(di.Resolve[input.ScopeContext](s))
	})
}
