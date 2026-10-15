package referencehints

import (
	"context"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"naokiagents/service/core/application/unit"
)

type fakeHost struct {
	names []string
	envs  map[string]unit.Executor
}

func (h fakeHost) WorkspaceNames() []string { return h.names }

func (h fakeHost) ResolveWorkspace(name string) (unit.Executor, bool) {
	env, ok := h.envs[name]
	return env, ok
}

type fakeExecutor struct {
	mu    sync.Mutex
	calls [][]string
	run   func(context.Context, []string) (unit.Result, error)
}

func (e *fakeExecutor) Exec(ctx context.Context, argv []string, _ string) (unit.Result, error) {
	e.mu.Lock()
	e.calls = append(e.calls, slices.Clone(argv))
	e.mu.Unlock()
	return e.run(ctx, argv)
}

func (e *fakeExecutor) argv() [][]string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return slices.Clone(e.calls)
}

func TestResolverRanksQueriesAndPrefersEndpointService(t *testing.T) {
	web := &fakeExecutor{run: func(_ context.Context, argv []string) (unit.Result, error) {
		if queryOf(argv) == "Personas que viven" {
			return unit.Result{Stdout: "/workspace/src/landing.tsx:42:    <h1>PERSONAS QUE VIVEN</h1>\n"}, nil
		}
		return unit.Result{ExitCode: 1}, nil
	}}
	api := &fakeExecutor{run: func(_ context.Context, argv []string) (unit.Result, error) {
		if queryOf(argv) == "Personas que viven" {
			return unit.Result{Stdout: "/workspace/templates/copy.go:9:const copy = \"Personas que viven\"\n"}, nil
		}
		return unit.Result{ExitCode: 1}, nil
	}}
	docs := &fakeExecutor{run: func(_ context.Context, argv []string) (unit.Result, error) {
		if queryOf(argv) == "function Hero" {
			return unit.Result{Stdout: "/workspace/src/hero.tsx:8:function Hero() {\n"}, nil
		}
		return unit.Result{ExitCode: 1}, nil
	}}
	host := fakeHost{
		names: []string{"api", "docs", "web"},
		envs:  map[string]unit.Executor{"api": api, "docs": docs, "web": web},
	}
	resolved, stats, err := (Resolver{}).Resolve(context.Background(), host, []Ref{{
		Content: "Personas que viven", Component: "Hero", Label: "Heading", Endpoint: "web:5173",
	}})
	if err != nil {
		t.Fatal(err)
	}
	if stats.Candidates != 3 || len(resolved) != 1 {
		t.Fatalf("resolved = %#v, stats = %#v", resolved, stats)
	}
	candidates := resolved[0].Candidates
	if candidates[0].Query.Kind != QueryText || candidates[0].Workspace != "web" || candidates[0].Path != "src/landing.tsx" {
		t.Fatalf("first candidate = %#v", candidates[0])
	}
	if candidates[1].Query.Kind != QueryText || candidates[1].Workspace != "api" {
		t.Fatalf("second candidate = %#v", candidates[1])
	}
	if candidates[2].Query.Kind != QueryComponent {
		t.Fatalf("third candidate = %#v", candidates[2])
	}
	if len(web.argv()) != 1 || len(api.argv()) != 1 || len(docs.argv()) != 2 {
		t.Fatalf("calls: web=%#v api=%#v docs=%#v", web.argv(), api.argv(), docs.argv())
	}
	firstCall := web.argv()[0]
	for _, required := range []string{"git", "safe.directory=*", "grep", "-F", "-i", "-n", "-I"} {
		if !slices.Contains(firstCall, required) {
			t.Fatalf("git grep args %q do not contain %q", firstCall, required)
		}
	}
	if len([]rune(candidates[0].Snippet)) > 120 {
		t.Fatalf("snippet length = %d", len([]rune(candidates[0].Snippet)))
	}
}

func TestResolverFallsBackWhenRGIsMissing(t *testing.T) {
	env := &fakeExecutor{run: func(_ context.Context, argv []string) (unit.Result, error) {
		if argv[0] == "git" {
			return unit.Result{ExitCode: 128, Stderr: "fatal: not a git repository"}, nil
		}
		if argv[0] == "rg" {
			return unit.Result{ExitCode: 127, Stderr: "rg: not found"}, nil
		}
		return unit.Result{Stdout: "/workspace/src/page.tsx:12:Buy now\n"}, nil
	}}
	host := fakeHost{names: []string{"web"}, envs: map[string]unit.Executor{"web": env}}
	resolved, _, err := (Resolver{}).Resolve(context.Background(), host, []Ref{{Content: "Buy now"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(resolved) != 1 || len(resolved[0].Candidates) != 1 {
		t.Fatalf("resolved = %#v", resolved)
	}
	calls := env.argv()
	if len(calls) != 3 || calls[0][0] != "git" || calls[2][0] != "grep" {
		t.Fatalf("calls = %#v", calls)
	}
	joined := strings.Join(calls[2], " ")
	for _, required := range []string{"--exclude-dir=node_modules", "--exclude=*.min.*", "--exclude=*.map", "--exclude=*.lock"} {
		if !strings.Contains(joined, required) {
			t.Fatalf("grep args %q do not contain %q", joined, required)
		}
	}
}

func TestResolverStopsTargetAfterFirstMatchingTier(t *testing.T) {
	env := &fakeExecutor{run: func(_ context.Context, argv []string) (unit.Result, error) {
		if queryOf(argv) == "function Hero" {
			return unit.Result{Stdout: "/workspace/src/hero.tsx:8:function Hero() {\n"}, nil
		}
		return unit.Result{ExitCode: 1}, nil
	}}
	host := fakeHost{names: []string{"web"}, envs: map[string]unit.Executor{"web": env}}
	resolved, _, err := (Resolver{}).Resolve(context.Background(), host, []Ref{
		{Content: "Heading", Component: "Hero", Label: "Title"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(resolved) != 1 || len(resolved[0].Candidates) != 1 {
		t.Fatalf("resolved = %#v", resolved)
	}
	calls := env.argv()
	if len(calls) != 2 || queryOf(calls[0]) != "Heading" || queryOf(calls[1]) != "function Hero" {
		t.Fatalf("calls = %#v", calls)
	}
}

func TestResolverBoundsConcurrentTargets(t *testing.T) {
	release := make(chan struct{})
	reachedLimit := make(chan struct{})
	var reachedOnce sync.Once
	var active atomic.Int32
	var maximum atomic.Int32
	envs := make(map[string]unit.Executor)
	names := make([]string, 0, 6)
	for i := range 6 {
		name := string(rune('a' + i))
		names = append(names, name)
		envs[name] = &fakeExecutor{run: func(ctx context.Context, _ []string) (unit.Result, error) {
			current := active.Add(1)
			defer active.Add(-1)
			for {
				previous := maximum.Load()
				if current <= previous || maximum.CompareAndSwap(previous, current) {
					break
				}
			}
			if current == maxConcurrentTargets {
				reachedOnce.Do(func() { close(reachedLimit) })
			}
			select {
			case <-release:
				return unit.Result{ExitCode: 1}, nil
			case <-ctx.Done():
				return unit.Result{}, ctx.Err()
			}
		}}
	}

	done := make(chan error, 1)
	go func() {
		_, _, err := (Resolver{Budget: time.Second}).Resolve(context.Background(), fakeHost{names: names, envs: envs}, []Ref{{Content: "Heading"}})
		done <- err
	}()
	select {
	case <-reachedLimit:
		close(release)
	case <-time.After(500 * time.Millisecond):
		close(release)
		t.Fatal("concurrent target limit was not reached")
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if maximum.Load() != maxConcurrentTargets {
		t.Fatalf("maximum concurrency = %d", maximum.Load())
	}
}

func TestResolverReturnsPartialCandidatesOnBudgetTimeout(t *testing.T) {
	fast := &fakeExecutor{run: func(_ context.Context, _ []string) (unit.Result, error) {
		return unit.Result{Stdout: "/workspace/src/page.tsx:12:<h1>Heading</h1>\n"}, nil
	}}
	blocked := &fakeExecutor{run: func(ctx context.Context, _ []string) (unit.Result, error) {
		<-ctx.Done()
		return unit.Result{}, ctx.Err()
	}}
	host := fakeHost{
		names: []string{"fast", "blocked"},
		envs:  map[string]unit.Executor{"fast": fast, "blocked": blocked},
	}
	resolved, stats, err := (Resolver{Budget: 20 * time.Millisecond}).Resolve(
		context.Background(), host, []Ref{{Content: "Heading", Endpoint: "fast:5173"}},
	)
	if err != nil {
		t.Fatal(err)
	}
	if !stats.TimedOut || stats.Candidates != 1 || len(resolved) != 1 || len(resolved[0].Candidates) != 1 {
		t.Fatalf("resolved = %#v, stats = %#v", resolved, stats)
	}
	if resolved[0].Candidates[0].Workspace != "fast" {
		t.Fatalf("candidate = %#v", resolved[0].Candidates[0])
	}
}

func TestResolverSuppressesPromptOnEmptyBudgetTimeout(t *testing.T) {
	env := &fakeExecutor{run: func(ctx context.Context, _ []string) (unit.Result, error) {
		<-ctx.Done()
		return unit.Result{}, ctx.Err()
	}}
	host := fakeHost{names: []string{"web"}, envs: map[string]unit.Executor{"web": env}}
	resolved, stats, err := (Resolver{Budget: 10 * time.Millisecond}).Resolve(context.Background(), host, []Ref{{Content: "Heading"}})
	if err != nil {
		t.Fatal(err)
	}
	if !stats.TimedOut || resolved != nil || Prompt(resolved) != "" {
		t.Fatalf("resolved = %#v, stats = %#v", resolved, stats)
	}
}

// queryOf is the searched value in either command shape: git grep ends with
// "-e value", rg/grep end with "-- value /workspace".
func queryOf(argv []string) string {
	if argv[0] == "git" {
		return argv[len(argv)-1]
	}
	return argv[len(argv)-2]
}

func TestResolverAsksGitFirstAndTrustsItsNoMatch(t *testing.T) {
	env := &fakeExecutor{run: func(_ context.Context, argv []string) (unit.Result, error) {
		if argv[0] == "git" && queryOf(argv) == "INCLUYE IVA Y PROPINA" {
			return unit.Result{Stdout: "src/components/items/TotalsSummary.tsx:57:  Incluye IVA y propina\n"}, nil
		}
		if argv[0] == "git" {
			return unit.Result{ExitCode: 1}, nil
		}
		t.Fatalf("searched without git: %v", argv)
		return unit.Result{}, nil
	}}
	host := fakeHost{names: []string{"web"}, envs: map[string]unit.Executor{"web": env}}
	resolved, _, err := (Resolver{}).Resolve(context.Background(), host, []Ref{{Content: "INCLUYE IVA Y PROPINA", Label: "Other label"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(resolved) != 1 || len(resolved[0].Candidates) != 1 || resolved[0].Candidates[0].Path != "src/components/items/TotalsSummary.tsx" || resolved[0].Candidates[0].Line != 57 {
		t.Fatalf("resolved = %#v", resolved)
	}
	for _, call := range env.argv() {
		joined := strings.Join(call, " ")
		if !strings.Contains(joined, "safe.directory=*") || !strings.Contains(joined, " -F ") || !strings.Contains(joined, " -i ") {
			t.Fatalf("git grep args %q", joined)
		}
	}
}
