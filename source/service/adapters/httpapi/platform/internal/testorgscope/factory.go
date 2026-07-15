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
	builder   *di.Builder
	container *di.Container
}

// New returns a factory with scope services registered on its DI builder.
// Call Builder().Add* before BindOrg/Container (Build is lazy and one-shot).
func New() *Factory {
	b := di.NewBuilder()
	registerScopeServices(b)
	return &Factory{builder: b}
}

// Builder exposes the mutable registration target before Build.
func (f *Factory) Builder() *di.Builder {
	return f.builder
}

func (f *Factory) build() *di.Container {
	if f.container == nil {
		f.container = f.builder.Build()
	}
	return f.container
}

// Container exposes the built DI container (builds once).
func (f *Factory) Container() *di.Container {
	return f.build()
}

// BindOrg sets a test request scope on the context.
func (f *Factory) BindOrg(ctx context.Context, orgID string) context.Context {
	s := f.build().NewScope()
	di.MustGet[input.ScopeContext](s).SetOrganizationID(orgID)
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
	s := f.build().NewScope()
	di.MustGet[input.ScopeContext](s).SetOrganizationID(orgID)
	return s
}

func registerScopeServices(b *di.Builder) {
	_ = di.AddScoped(b, func(di.Resolver) (input.ScopeContext, error) {
		return currentorganization.NewScopeContext(), nil
	})
	_ = di.AddScoped(b, func(r di.Resolver) (input.CurrentOrganization, error) {
		return currentorganization.FromScopeContext(di.MustGet[input.ScopeContext](r)), nil
	})
}
