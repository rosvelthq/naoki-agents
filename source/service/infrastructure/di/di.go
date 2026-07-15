// Package di re-exports github.com/MY-RV/goxdi and adds request-scope
// context helpers (WithScope / ScopeFromContext).
package di

import "github.com/MY-RV/goxdi"

type (
	Lifetime  = goxdi.Lifetime
	Resolver  = goxdi.Resolver
	Builder   = goxdi.Builder
	Container = goxdi.Container
	Scope     = goxdi.Scope
)

// Factory is the goxdi factory shape for type parameter T.
type Factory[T any] = goxdi.Factory[T]

const (
	Singleton = goxdi.Singleton
	Scoped    = goxdi.Scoped
	Transient = goxdi.Transient
)

var (
	ErrNotRegistered      = goxdi.ErrNotRegistered
	ErrScopeRequired      = goxdi.ErrScopeRequired
	ErrClosed             = goxdi.ErrClosed
	ErrScopeClosed        = goxdi.ErrScopeClosed
	ErrAlreadyRegistered  = goxdi.ErrAlreadyRegistered
	ErrCircularDependency = goxdi.ErrCircularDependency
)

func NewBuilder() *Builder {
	return goxdi.NewBuilder()
}

func AddSingleton[T any](b *Builder, factory Factory[T]) error {
	return goxdi.AddSingleton(b, factory)
}

func AddScoped[T any](b *Builder, factory Factory[T]) error {
	return goxdi.AddScoped(b, factory)
}

func AddTransient[T any](b *Builder, factory Factory[T]) error {
	return goxdi.AddTransient(b, factory)
}

func Get[T any](from Resolver) (T, error) {
	return goxdi.Get[T](from)
}

func MustGet[T any](from Resolver) T {
	return goxdi.MustGet[T](from)
}
