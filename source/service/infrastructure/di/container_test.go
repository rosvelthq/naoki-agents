package di_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"naokiagents/service/infrastructure/di"
)

type counter struct {
	n int
}

func TestMustGet_Singleton_CachedAcrossScopes(t *testing.T) {
	t.Parallel()
	b := di.NewBuilder()
	if err := di.AddSingleton(b, func(di.Resolver) (*counter, error) {
		return &counter{n: 1}, nil
	}); err != nil {
		t.Fatal(err)
	}
	c := b.Build()
	defer c.Close()

	s1 := c.NewScope()
	defer s1.Close()
	s2 := c.NewScope()
	defer s2.Close()
	a := di.MustGet[*counter](s1)
	bInst := di.MustGet[*counter](s2)
	if a != bInst {
		t.Fatal("singleton: expected same instance across scopes")
	}
}

func TestMustGet_Scoped_IsolatedPerScope(t *testing.T) {
	t.Parallel()
	b := di.NewBuilder()
	_ = di.AddScoped(b, func(di.Resolver) (*counter, error) {
		return &counter{n: 1}, nil
	})
	c := b.Build()
	defer c.Close()

	s1 := c.NewScope()
	defer s1.Close()
	s2 := c.NewScope()
	defer s2.Close()
	a := di.MustGet[*counter](s1)
	bInst := di.MustGet[*counter](s2)
	if a == bInst {
		t.Fatal("scoped: expected different instances per scope")
	}
	a.n = 2
	if bInst.n != 1 {
		t.Fatalf("scoped: mutation leaked, b.n = %d", bInst.n)
	}
}

func TestMustGet_Scoped_CachedWithinScope(t *testing.T) {
	t.Parallel()
	b := di.NewBuilder()
	var builds int
	_ = di.AddScoped(b, func(di.Resolver) (*counter, error) {
		builds++
		return &counter{}, nil
	})
	c := b.Build()
	defer c.Close()

	s := c.NewScope()
	defer s.Close()
	_ = di.MustGet[*counter](s)
	_ = di.MustGet[*counter](s)
	if builds != 1 {
		t.Fatalf("scoped cache: builds = %d, want 1", builds)
	}
}

func TestMustGet_UnregisteredPanics(t *testing.T) {
	t.Parallel()
	c := di.NewBuilder().Build()
	defer c.Close()
	s := c.NewScope()
	defer s.Close()
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic for unregistered type")
		}
	}()
	_ = di.MustGet[int](s)
}

func TestGet_UnregisteredError(t *testing.T) {
	t.Parallel()
	c := di.NewBuilder().Build()
	defer c.Close()
	s := c.NewScope()
	defer s.Close()
	_, err := di.Get[int](s)
	if !errors.Is(err, di.ErrNotRegistered) {
		t.Fatalf("Get() error = %v, want ErrNotRegistered", err)
	}
}

func TestAdd_Duplicate(t *testing.T) {
	t.Parallel()
	b := di.NewBuilder()
	_ = di.AddSingleton(b, func(di.Resolver) (int, error) { return 1, nil })
	err := di.AddSingleton(b, func(di.Resolver) (int, error) { return 2, nil })
	if !errors.Is(err, di.ErrAlreadyRegistered) {
		t.Fatalf("AddSingleton duplicate = %v, want ErrAlreadyRegistered", err)
	}
}

func TestMustGet_Singleton_Concurrent(t *testing.T) {
	t.Parallel()
	b := di.NewBuilder()
	_ = di.AddSingleton(b, func(di.Resolver) (*counter, error) {
		return &counter{}, nil
	})
	c := b.Build()
	defer c.Close()

	var wg sync.WaitGroup
	instances := make([]*counter, 10)
	for i := range instances {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			s := c.NewScope()
			defer s.Close()
			instances[idx] = di.MustGet[*counter](s)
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

func TestWithScope_RoundTrip(t *testing.T) {
	t.Parallel()
	c := di.NewBuilder().Build()
	defer c.Close()
	s := c.NewScope()
	defer s.Close()
	ctx := di.WithScope(context.Background(), s)
	got, ok := di.ScopeFromContext(ctx)
	if !ok || got != s {
		t.Fatal("ScopeFromContext round-trip failed")
	}
}
