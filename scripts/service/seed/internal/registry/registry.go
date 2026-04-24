// Package registry is the process-wide registry of seed sets. Each set
// registers itself from an init() in its package; main imports the set
// package for side effects so the set is available under its name.
package registry

import (
	"context"
	"fmt"
	"sync"

	"naokiagents/scripts/service-seed/internal/wiring"
)

// Set is a self-contained collection of idempotent seeders.
type Set interface {
	// Name is the string passed on the command line to invoke this set.
	Name() string
	// Seed applies the set. Must be safe to re-run against the same DB.
	Seed(ctx context.Context, deps *wiring.Deps) error
}

var (
	mu   sync.Mutex
	sets = map[string]Set{}
)

// Register adds a set to the registry. Panics on duplicate names — a
// duplicate is always a programmer error, never user-facing.
func Register(s Set) {
	mu.Lock()
	defer mu.Unlock()
	if _, dup := sets[s.Name()]; dup {
		panic(fmt.Sprintf("seed set %q registered twice", s.Name()))
	}
	sets[s.Name()] = s
}

// Get returns the set registered under name.
func Get(name string) (Set, bool) {
	mu.Lock()
	defer mu.Unlock()
	s, ok := sets[name]
	return s, ok
}

// Names returns all registered set names in an unspecified order.
func Names() []string {
	mu.Lock()
	defer mu.Unlock()
	out := make([]string, 0, len(sets))
	for name := range sets {
		out = append(out, name)
	}
	return out
}
