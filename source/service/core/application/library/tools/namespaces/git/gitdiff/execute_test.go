package gitdiff

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"naokiagents/service/core/application/unit"
)

type executorFunc func(context.Context, []string, string) (unit.Result, error)

func (f executorFunc) Exec(ctx context.Context, argv []string, workdir string) (unit.Result, error) {
	return f(ctx, argv, workdir)
}

func TestRun_DefaultsToCompactStatForLargeDiffs(t *testing.T) {
	var calls []string
	result, err := Run(context.Background(), executorFunc(func(_ context.Context, argv []string, _ string) (unit.Result, error) {
		calls = append(calls, strings.Join(argv, " "))
		if strings.HasSuffix(calls[len(calls)-1], "--numstat") {
			return unit.Result{Stdout: "3\t1\tfoo.go\n"}, nil
		}
		return unit.Result{Stdout: "diff --git a/foo.go b/foo.go\n" + strings.Repeat("+x\n", smallDiffBytes)}, nil
	}), json.RawMessage(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(calls) != 2 || calls[1] != "git -C /workspace diff --numstat" {
		t.Fatalf("calls = %q", calls)
	}
	for _, want := range []string{"files[1,]{path,added,removed}:", "foo.go,3,1", "totals{files,added,removed}:", "hint: call git_diff with paths to see hunks"} {
		if !strings.Contains(result.Content, want) {
			t.Errorf("output missing %q: %s", want, result.Content)
		}
	}
}

// A small diff comes back whole in one call.
func TestRun_SmallDiffComesBackWhole(t *testing.T) {
	calls := 0
	result, err := Run(context.Background(), executorFunc(func(_ context.Context, argv []string, _ string) (unit.Result, error) {
		calls++
		if got := strings.Join(argv, " "); got != "git -C /workspace diff" {
			t.Fatalf("command = %q", got)
		}
		return unit.Result{Stdout: "diff --git a/foo.go b/foo.go\n-a\n+b\n"}, nil
	}), json.RawMessage(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	if calls != 1 || !strings.HasPrefix(result.Content, "diff --git") {
		t.Fatalf("calls=%d content=%q", calls, result.Content)
	}
}

func TestRun_PathsReturnUnifiedDiff(t *testing.T) {
	result, err := Run(context.Background(), executorFunc(func(_ context.Context, argv []string, _ string) (unit.Result, error) {
		if got := strings.Join(argv, " "); got != "git -C /workspace diff -- /workspace/foo.go" {
			t.Fatalf("command = %q", got)
		}
		return unit.Result{Stdout: "diff --git a/foo.go b/foo.go\n"}, nil
	}), json.RawMessage(`{"paths":["foo.go"]}`))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(result.Content, "diff --git") {
		t.Fatalf("expected unified diff, got %q", result.Content)
	}
}

func TestFormatDiff_CapsOutputAndNamesCutFiles(t *testing.T) {
	raw := "diff --git a/a.go b/a.go\n" + strings.Repeat("a", maxDiffBytes) + "\ndiff --git a/b.go b/b.go\n"
	got := formatDiff(raw)
	if len(got) > maxDiffBytes {
		t.Fatalf("diff is %d bytes, want at most %d", len(got), maxDiffBytes)
	}
	for _, want := range []string{"has_more: true", "truncated: true", "a.go", "b.go"} {
		if !strings.Contains(got, want) {
			t.Errorf("output missing %q", want)
		}
	}
}
