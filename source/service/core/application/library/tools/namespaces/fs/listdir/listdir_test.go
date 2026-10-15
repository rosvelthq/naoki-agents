package listdir_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"naokiagents/service/core/application/library/tools/internal/core"
	"naokiagents/service/core/application/library/tools/namespaces/fs/listdir"
	"naokiagents/service/core/application/unit"
)

func TestRun_PortableListBaseTOON(t *testing.T) {
	t.Parallel()
	env := &scriptEnv{handlers: []execHandler{
		{match: prefixMatch("sh -c"), result: unit.Result{ExitCode: 0}},
		{match: joinMatch("git", "-C", "/workspace", "rev-parse", "--show-toplevel"), result: unit.Result{ExitCode: 0, Stdout: "/workspace\n"}},
		{match: joinMatch("find", "/workspace", "-mindepth", "1", "-maxdepth", "1", "-type", "d"), result: unit.Result{ExitCode: 0, Stdout: "/workspace/node_modules\n/workspace/src\n"}},
		{match: joinMatch("find", "/workspace", "-mindepth", "1", "-maxdepth", "1", "-type", "l"), result: unit.Result{ExitCode: 0, Stdout: ""}},
		{match: joinMatch("find", "/workspace", "-mindepth", "1", "-maxdepth", "1", "!", "-type", "d", "!", "-type", "l"), result: unit.Result{ExitCode: 0, Stdout: "/workspace/package.json\n/workspace/TODO.md\n"}},
		{match: prefixMatch("git -C /workspace check-ignore --"), result: unit.Result{ExitCode: 0, Stdout: "node_modules\nTODO.md\n"}},
	}}

	res, err := listdir.Run(context.Background(), env, json.RawMessage(`{"path":".","recursive":false}`))
	if err != nil {
		t.Fatal(err)
	}
	want := strings.TrimSpace(`
listed[2,]{path}:
  package.json
  src/
omitted[2,]{path}:
  TODO.md
  node_modules/
chunk{offset,limit,has_more,child_limit}:
  0,25,false,5
items_count: 2
`)
	if res.Content != want {
		t.Fatalf("got:\n%s\n\nwant:\n%s", res.Content, want)
	}
}

func TestRun_FullFields(t *testing.T) {
	t.Parallel()
	env := &scriptEnv{handlers: []execHandler{
		{match: prefixMatch("sh -c"), result: unit.Result{ExitCode: 0}},
		{match: joinMatch("git", "-C", "/workspace", "rev-parse", "--show-toplevel"), result: unit.Result{ExitCode: 128}},
		{match: joinMatch("find", "/workspace", "-mindepth", "1", "-maxdepth", "1", "-type", "d"), result: unit.Result{ExitCode: 0, Stdout: "/workspace/src\n"}},
		{match: joinMatch("find", "/workspace", "-mindepth", "1", "-maxdepth", "1", "-type", "l"), result: unit.Result{ExitCode: 0, Stdout: ""}},
		{match: joinMatch("find", "/workspace", "-mindepth", "1", "-maxdepth", "1", "!", "-type", "d", "!", "-type", "l"), result: unit.Result{ExitCode: 0, Stdout: "/workspace/a.go\n"}},
		// child_count for src/
		{match: joinMatch("find", "/workspace/src", "-mindepth", "1", "-maxdepth", "1", "-type", "d"), result: unit.Result{ExitCode: 0, Stdout: ""}},
		{match: joinMatch("find", "/workspace/src", "-mindepth", "1", "-maxdepth", "1", "-type", "l"), result: unit.Result{ExitCode: 0, Stdout: ""}},
		{match: joinMatch("find", "/workspace/src", "-mindepth", "1", "-maxdepth", "1", "!", "-type", "d", "!", "-type", "l"), result: unit.Result{ExitCode: 0, Stdout: "/workspace/src/x.go\n/workspace/src/y.go\n"}},
	}}

	res, err := listdir.Run(context.Background(), env, json.RawMessage(
		`{"path":".","fields":["path","kind","child_count"],"omitted_fields":["path","reason"]}`,
	))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Content, "listed[2,]{path,kind,child_count}:") {
		t.Fatalf("header:\n%s", res.Content)
	}
	if !strings.Contains(res.Content, "a.go,file,0") || !strings.Contains(res.Content, "src/,dir,2") {
		t.Fatalf("rows:\n%s", res.Content)
	}
	if !strings.Contains(res.Content, "chunk{offset,limit,has_more,child_limit}:") {
		t.Fatalf("chunk:\n%s", res.Content)
	}
}

func TestRun_NoGitStillLists(t *testing.T) {
	t.Parallel()
	env := &scriptEnv{handlers: []execHandler{
		{match: prefixMatch("sh -c"), result: unit.Result{ExitCode: 0}},
		{match: joinMatch("git", "-C", "/workspace", "rev-parse", "--show-toplevel"), result: unit.Result{ExitCode: 127, Stderr: "git: not found"}},
		{match: joinMatch("find", "/workspace", "-mindepth", "1", "-maxdepth", "1", "-type", "d"), result: unit.Result{ExitCode: 0, Stdout: "/workspace/src\n/workspace/.git\n"}},
		{match: joinMatch("find", "/workspace", "-mindepth", "1", "-maxdepth", "1", "-type", "l"), result: unit.Result{ExitCode: 0, Stdout: ""}},
		{match: joinMatch("find", "/workspace", "-mindepth", "1", "-maxdepth", "1", "!", "-type", "d", "!", "-type", "l"), result: unit.Result{ExitCode: 0, Stdout: "/workspace/package.json\n"}},
	}}

	res, err := listdir.Run(context.Background(), env, json.RawMessage(`{"path":".","recursive":false,"omitted_fields":["path","reason"]}`))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Content, "package.json") || !strings.Contains(res.Content, "src/") {
		t.Fatalf("expected listing without git, got:\n%s", res.Content)
	}
	if !strings.Contains(res.Content, "vcs") || !strings.Contains(res.Content, ".git/") {
		t.Fatalf("expected .git omitted as vcs, got:\n%s", res.Content)
	}
	if strings.Contains(res.Content, "gitignored") {
		t.Fatalf("without git must not claim gitignored:\n%s", res.Content)
	}
}

func TestRun_GitCheckIgnoreFailureDegrades(t *testing.T) {
	t.Parallel()
	env := &scriptEnv{handlers: []execHandler{
		{match: prefixMatch("sh -c"), result: unit.Result{ExitCode: 0}},
		{match: joinMatch("git", "-C", "/workspace", "rev-parse", "--show-toplevel"), result: unit.Result{ExitCode: 0, Stdout: "/workspace\n"}},
		{match: joinMatch("find", "/workspace", "-mindepth", "1", "-maxdepth", "1", "-type", "d"), result: unit.Result{ExitCode: 0, Stdout: "/workspace/src\n"}},
		{match: joinMatch("find", "/workspace", "-mindepth", "1", "-maxdepth", "1", "-type", "l"), result: unit.Result{ExitCode: 0, Stdout: ""}},
		{match: joinMatch("find", "/workspace", "-mindepth", "1", "-maxdepth", "1", "!", "-type", "d", "!", "-type", "l"), result: unit.Result{ExitCode: 0, Stdout: "/workspace/a.go\n"}},
		{match: prefixMatch("git -C /workspace check-ignore --"), result: unit.Result{ExitCode: 128, Stderr: "fatal: boom"}},
	}}

	res, err := listdir.Run(context.Background(), env, json.RawMessage(`{"path":".","recursive":false}`))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Content, "a.go") || !strings.Contains(res.Content, "src/") {
		t.Fatalf("expected full list after check-ignore failure:\n%s", res.Content)
	}
}

func TestRun_FindMissingFallsBackToLS(t *testing.T) {
	t.Parallel()
	env := &scriptEnv{handlers: []execHandler{
		{match: prefixMatch("sh -c test"), result: unit.Result{ExitCode: 0}},
		{match: joinMatch("git", "-C", "/workspace", "rev-parse", "--show-toplevel"), result: unit.Result{ExitCode: 128}},
		{match: joinMatch("find", "/workspace", "-mindepth", "1", "-maxdepth", "1", "-type", "d"), result: unit.Result{ExitCode: 127, Stderr: "find: not found"}},
		{match: joinMatch("ls", "-1A", "/workspace"), result: unit.Result{ExitCode: 0, Stdout: "src\npackage.json\n"}},
		{match: prefixMatch("sh -c dir="), result: unit.Result{ExitCode: 0, Stdout: "dsrc\nfpackage.json\n"}},
	}}

	res, err := listdir.Run(context.Background(), env, json.RawMessage(`{"path":".","recursive":false}`))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Content, "package.json") || !strings.Contains(res.Content, "src/") {
		t.Fatalf("ls fallback failed:\n%s", res.Content)
	}
}

func TestRun_BusyBoxSafeFindArgs(t *testing.T) {
	t.Parallel()
	var seen [][]string
	env := &scriptEnv{handlers: []execHandler{
		{match: prefixMatch("sh -c"), result: unit.Result{ExitCode: 0}},
		{match: joinMatch("git", "-C", "/workspace", "rev-parse", "--show-toplevel"), result: unit.Result{ExitCode: 128, Stderr: "not a git repo"}},
		{match: func(cmd []string) bool {
			seen = append(seen, append([]string{}, cmd...))
			return cmd[0] == "find"
		}, result: unit.Result{ExitCode: 0}},
	}}
	_, err := listdir.Run(context.Background(), env, json.RawMessage(`{"path":"/workspace","recursive":false}`))
	if err != nil {
		t.Fatal(err)
	}
	for _, cmd := range seen {
		for _, arg := range cmd {
			if arg == "-printf" {
				t.Fatalf("must not use -printf: %v", cmd)
			}
		}
	}
	if len(seen) < 3 {
		t.Fatalf("expected find invocations (dirs/links/files), got %d", len(seen))
	}
}

func TestRun_EmptyPathUsesWorkspaceRoot(t *testing.T) {
	t.Parallel()
	env := &scriptEnv{handlers: []execHandler{
		{match: prefixMatch("sh -c test"), result: unit.Result{ExitCode: 0}},
		{match: joinMatch("git", "-C", "/workspace", "rev-parse", "--show-toplevel"), result: unit.Result{ExitCode: 128}},
		{match: func(cmd []string) bool { return len(cmd) > 0 && cmd[0] == "find" }, result: unit.Result{ExitCode: 0}},
	}}
	res, err := listdir.Run(context.Background(), env, json.RawMessage(`{"path":""}`))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Content, "listed[0,") {
		t.Fatalf("content=%s", res.Content)
	}
}

func TestRun_PrefersPodTools(t *testing.T) {
	t.Parallel()
	env := &toolEnv{
		result: unit.ToolResult{OK: true, Content: "listed[1,]{path}:\n  from-nkpod\n"},
	}
	ctx := core.WithWorkspaceTools(context.Background(), env)
	res, err := listdir.Run(ctx, env, json.RawMessage(`{"path":".","recursive":false}`))
	if err != nil {
		t.Fatal(err)
	}
	if res.Content != env.result.Content {
		t.Fatalf("got %q", res.Content)
	}
	if env.execs != 0 {
		t.Fatalf("must not Exec when pod Tools works, execs=%d", env.execs)
	}
}

// TestRun_FallsBackWhenTheUnitHasNoSuchTool is the branch the whole in-unit tool
// path depends on. A unit that runs tools can still not have this one — nkpod answers
// per tool name — and the tool has to finish the job over a shell instead of failing.
func TestRun_FallsBackWhenTheUnitHasNoSuchTool(t *testing.T) {
	t.Parallel()
	env := &toolEnv{err: unit.ErrToolUnsupported}
	ctx := core.WithWorkspaceTools(context.Background(), env)
	if _, err := listdir.Run(ctx, env, json.RawMessage(`{"path":".","recursive":false}`)); err != nil {
		t.Fatal(err)
	}
	if env.execs == 0 {
		t.Fatal("an absent tool must fall through to the shell listing, not fail")
	}
}

// And the opposite: a tool that broke is not a tool that is missing. Falling back
// there hides an outage behind a slower answer nobody asked for.
func TestRun_ToolFailureIsNotAFallback(t *testing.T) {
	t.Parallel()
	env := &toolEnv{err: errors.New("nkpod closed the connection")}
	ctx := core.WithWorkspaceTools(context.Background(), env)
	if _, err := listdir.Run(ctx, env, json.RawMessage(`{"path":".","recursive":false}`)); err == nil {
		t.Fatal("expected the tool failure to surface")
	}
	if env.execs != 0 {
		t.Fatalf("must not shell out after a real failure, execs=%d", env.execs)
	}
}

type toolEnv struct {
	result unit.ToolResult
	err    error
	execs  int
}

func (*toolEnv) Key() string       { return "tool" }
func (*toolEnv) Ref() string       { return "tool" }
func (*toolEnv) Disconnect() error { return nil }

func (e *toolEnv) Exec(_ context.Context, _ []string, _ string) (unit.Result, error) {
	e.execs++
	return unit.Result{}, nil
}

func (e *toolEnv) RunTool(_ context.Context, name string, _ json.RawMessage) (unit.ToolResult, error) {
	if name != "list_dir" {
		tPanic("unexpected tool " + name)
	}
	if e.err != nil {
		return unit.ToolResult{}, e.err
	}
	return e.result, nil
}

func tPanic(msg string) { panic(msg) }

type execHandler struct {
	match  func([]string) bool
	result unit.Result
}

type scriptEnv struct {
	handlers []execHandler
	i        int
}

func (*scriptEnv) Key() string       { return "script" }
func (*scriptEnv) Ref() string       { return "script" }
func (*scriptEnv) Disconnect() error { return nil }

func (e *scriptEnv) Exec(_ context.Context, command []string, _ string) (unit.Result, error) {
	joined := strings.Join(command, " ")
	for offset := 0; offset < len(e.handlers); offset++ {
		idx := (e.i + offset) % len(e.handlers)
		h := e.handlers[idx]
		if h.match(command) {
			e.i = idx + 1
			return h.result, nil
		}
	}
	return unit.Result{ExitCode: 1, Stderr: "unexpected: " + joined}, nil
}

func joinMatch(parts ...string) func([]string) bool {
	want := strings.Join(parts, " ")
	return func(cmd []string) bool { return strings.Join(cmd, " ") == want }
}

func prefixMatch(prefix string) func([]string) bool {
	return func(cmd []string) bool { return strings.HasPrefix(strings.Join(cmd, " "), prefix) }
}
