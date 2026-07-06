package di_test

import (
	"sync"
	"testing"

	"naokiagents/service/infrastructure/di"
)

type counter struct {
	n int
}

func TestResolve_Singleton_CachedAcrossScopes(t *testing.T) {
	t.Parallel()
	c := di.New()
	di.Register[*counter](c, di.Singleton, func(_ *di.Scope) *counter {
		return &counter{n: 1}
	})

	s1 := c.NewScope()
	s2 := c.NewScope()
	a := di.Resolve[*counter](s1)
	b := di.Resolve[*counter](s2)
	if a != b {
		t.Fatal("singleton: expected same instance across scopes")
	}
}

func TestResolve_Scoped_IsolatedPerScope(t *testing.T) {
	t.Parallel()
	c := di.New()
	di.Register[*counter](c, di.Scoped, func(_ *di.Scope) *counter {
		return &counter{n: 1}
	})

	s1 := c.NewScope()
	s2 := c.NewScope()
	a := di.Resolve[*counter](s1)
	b := di.Resolve[*counter](s2)
	if a == b {
		t.Fatal("scoped: expected different instances per scope")
	}
	a.n = 2
	if b.n != 1 {
		t.Fatalf("scoped: mutation leaked, b.n = %d", b.n)
	}
}

func TestSeed_PrePopulatesScoped(t *testing.T) {
	t.Parallel()
	c := di.New()
	di.Register[string](c, di.Scoped, func(_ *di.Scope) string {
		return "built"
	})

	s := c.NewScope()
	di.Seed[string](s, "seeded")
	if got := di.Resolve[string](s); got != "seeded" {
		t.Fatalf("Resolve() = %q, want seeded", got)
	}
}

func TestResolve_Scoped_CachedWithinScope(t *testing.T) {
	t.Parallel()
	c := di.New()
	var builds int
	di.Register[*counter](c, di.Scoped, func(_ *di.Scope) *counter {
		builds++
		return &counter{}
	})

	s := c.NewScope()
	_ = di.Resolve[*counter](s)
	_ = di.Resolve[*counter](s)
	if builds != 1 {
		t.Fatalf("scoped cache: builds = %d, want 1", builds)
	}
}

func TestResolve_UnregisteredPanics(t *testing.T) {
	t.Parallel()
	c := di.New()
	s := c.NewScope()
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic for unregistered type")
		}
	}()
	_ = di.Resolve[int](s)
}

func TestRegister_DuplicatePanics(t *testing.T) {
	t.Parallel()
	c := di.New()
	di.Register[int](c, di.Singleton, func(_ *di.Scope) int { return 1 })
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic for duplicate registration")
		}
	}()
	di.Register[int](c, di.Singleton, func(_ *di.Scope) int { return 2 })
}

func TestResolve_Singleton_Concurrent(t *testing.T) {
	t.Parallel()
	c := di.New()
	di.Register[*counter](c, di.Singleton, func(_ *di.Scope) *counter {
		return &counter{}
	})

	var wg sync.WaitGroup
	instances := make([]*counter, 10)
	for i := range instances {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			s := c.NewScope()
			instances[idx] = di.Resolve[*counter](s)
		}(i)
	}
	wg.Wait()
	first := instances[0]
	for i, inst := range instances {
		if inst != first {
			t.Fatalf("goroutine %d: got different singleton instance", i)
		}
	}
}

func TestTypes_ListsRegisteredSorted(t *testing.T) {
	t.Parallel()
	c := di.New()
	di.Register[*counter](c, di.Scoped, func(_ *di.Scope) *counter { return &counter{} })
	di.Register[int](c, di.Singleton, func(_ *di.Scope) int { return 1 })

	types := c.Types()
	if len(types) != 2 {
		t.Fatalf("expected 2 registered types, got %d", len(types))
	}
	for i := 1; i < len(types); i++ {
		if types[i-1].String() > types[i].String() {
			t.Fatalf("types not sorted: %v before %v", types[i-1], types[i])
		}
	}
}

func TestResolveType_MatchesGenericResolve(t *testing.T) {
	t.Parallel()
	c := di.New()
	di.Register[*counter](c, di.Scoped, func(_ *di.Scope) *counter { return &counter{n: 7} })

	s := c.NewScope()
	types := c.Types()
	got := di.ResolveType(s, types[0])
	if got.(*counter) != di.Resolve[*counter](s) {
		t.Fatal("ResolveType and Resolve returned different scoped instances")
	}
}

func TestResolveType_UnregisteredPanics(t *testing.T) {
	t.Parallel()
	c := di.New()
	s := c.NewScope()
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic for unregistered type")
		}
	}()
	_ = di.Resolve[string](s)
}
