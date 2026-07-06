package di

import (
	"fmt"
	"reflect"
	"sort"
	"sync"
)

// Lifetime controls how long a registered service instance lives.
type Lifetime int

const (
	Singleton Lifetime = iota
	Scoped
)

type provider struct {
	lifetime Lifetime
	build    func(*Scope) any
}

// Container holds service registrations and cached singleton instances.
type Container struct {
	mu         sync.RWMutex
	providers  map[reflect.Type]provider
	singletons map[reflect.Type]any
}

// Scope is a request- or job-scoped resolution context with optional seeded values.
type Scope struct {
	container *Container
	instances map[reflect.Type]any
}

// New returns an empty container.
func New() *Container {
	return &Container{
		providers:  make(map[reflect.Type]provider),
		singletons: make(map[reflect.Type]any),
	}
}

func typeOf[T any]() reflect.Type {
	return reflect.TypeOf((*T)(nil)).Elem()
}

// Register associates T with a builder. Duplicate registration panics.
func Register[T any](c *Container, lt Lifetime, build func(s *Scope) T) {
	t := typeOf[T]()
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, exists := c.providers[t]; exists {
		panic(fmt.Sprintf("di: type %v already registered", t))
	}
	c.providers[t] = provider{
		lifetime: lt,
		build: func(s *Scope) any {
			return build(s)
		},
	}
}

// NewScope creates an isolated scoped resolution context.
func (c *Container) NewScope() *Scope {
	return &Scope{
		container: c,
		instances: make(map[reflect.Type]any),
	}
}

// Seed pre-populates the scoped instance for T (e.g. CurrentOrganization per org).
func Seed[T any](s *Scope, v T) {
	t := typeOf[T]()
	if _, exists := s.instances[t]; exists {
		panic(fmt.Sprintf("di: type %v already seeded in scope", t))
	}
	s.instances[t] = v
}

// TryResolve behaves like [Resolve] but reports whether T was registered
// instead of panicking. Use it for optional dependencies that are only wired
// under certain configurations (e.g. hosted VCS use cases).
func TryResolve[T any](s *Scope) (T, bool) {
	t := typeOf[T]()
	if _, ok := s.instances[t]; ok {
		return Resolve[T](s), true
	}
	s.container.mu.RLock()
	_, registered := s.container.providers[t]
	s.container.mu.RUnlock()
	if !registered {
		var zero T
		return zero, false
	}
	return Resolve[T](s), true
}

// Resolve returns the registered instance for T from the scope or container.
func Resolve[T any](s *Scope) T {
	return ResolveType(s, typeOf[T]()).(T)
}

// ResolveType is the non-generic counterpart of [Resolve], used by boot-time
// smoke checks that iterate [Container.Types]. It panics like Resolve when t
// is not registered.
func ResolveType(s *Scope, t reflect.Type) any {
	if v, ok := s.instances[t]; ok {
		return v
	}

	s.container.mu.RLock()
	p, registered := s.container.providers[t]
	s.container.mu.RUnlock()
	if !registered {
		panic(fmt.Sprintf("di: type %v not registered", t))
	}

	switch p.lifetime {
	case Singleton:
		s.container.mu.Lock()
		defer s.container.mu.Unlock()
		if v, ok := s.container.singletons[t]; ok {
			return v
		}
		v := p.build(s)
		s.container.singletons[t] = v
		return v
	case Scoped:
		v := p.build(s)
		s.instances[t] = v
		return v
	default:
		panic(fmt.Sprintf("di: unknown lifetime for %v", t))
	}
}

// Types returns every registered type, sorted by name. Boot-time smoke
// checks iterate this to build the whole graph once before serving.
func (c *Container) Types() []reflect.Type {
	c.mu.RLock()
	defer c.mu.RUnlock()
	types := make([]reflect.Type, 0, len(c.providers))
	for t := range c.providers {
		types = append(types, t)
	}
	sort.Slice(types, func(i, j int) bool {
		return types[i].String() < types[j].String()
	})
	return types
}
