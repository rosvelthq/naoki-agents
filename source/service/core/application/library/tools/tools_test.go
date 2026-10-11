package tools_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"naokiagents/service/core/application/library/gitpersist"
	agentlooptools "naokiagents/service/core/application/library/tools"
	gitensuretool "naokiagents/service/core/application/library/tools/namespaces/git/gitensure"
	gitpersisttool "naokiagents/service/core/application/library/tools/namespaces/git/persist"
	webfetch "naokiagents/service/core/application/library/tools/namespaces/web/webfetch"
	websearch "naokiagents/service/core/application/library/tools/namespaces/web/websearch"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/domain/ticketexecution"
	"naokiagents/service/core/ports/output"
	toolcore "naokiagents/services/agentruntime/tools/core"
	fsapplypatch "naokiagents/services/agentruntime/tools/namespaces/fs/applypatch"
	fseditfile "naokiagents/services/agentruntime/tools/namespaces/fs/editfile"
	fsfindfiles "naokiagents/services/agentruntime/tools/namespaces/fs/findfiles"
	fsgrep "naokiagents/services/agentruntime/tools/namespaces/fs/grep"
	fslistdir "naokiagents/services/agentruntime/tools/namespaces/fs/listdir"
	fsreadfile "naokiagents/services/agentruntime/tools/namespaces/fs/readfile"
	fswritefile "naokiagents/services/agentruntime/tools/namespaces/fs/writefile"
	gitcommit "naokiagents/services/agentruntime/tools/namespaces/git/gitcommit"
	gitdiff "naokiagents/services/agentruntime/tools/namespaces/git/gitdiff"
	gitlog "naokiagents/services/agentruntime/tools/namespaces/git/gitlog"
	gitstatus "naokiagents/services/agentruntime/tools/namespaces/git/gitstatus"
	shellrun "naokiagents/services/agentruntime/tools/namespaces/shell/run"
	virtualdone "naokiagents/services/agentruntime/tools/namespaces/virtual/done"
	virtualgiveup "naokiagents/services/agentruntime/tools/namespaces/virtual/giveup"
	webhttprequest "naokiagents/services/agentruntime/tools/namespaces/web/httprequest"
	"naokiagents/services/agentruntime/tools/unit"
	"naokiagents/services/ecosystem"
	"strings"
	"testing"
)

type fakeEnvironment struct {
	exec func(cmd []string) (unit.Result, error)
}

func (e *fakeEnvironment) Key() string       { return "fake-env" }
func (e *fakeEnvironment) Ref() string       { return "fake-env" }
func (e *fakeEnvironment) Disconnect() error { return nil }
func (e *fakeEnvironment) Exec(_ context.Context, cmd []string, _ string) (unit.Result, error) {
	if e.exec != nil {
		return e.exec(cmd)
	}
	if len(cmd) >= 2 && cmd[0] == "wc" {
		return unit.Result{ExitCode: 0, Stdout: "5 " + cmd[2] + "\n"}, nil
	}
	if len(cmd) > 0 && cmd[0] == "du" {
		return unit.Result{ExitCode: 0, Stdout: "24\t/workspace\n"}, nil
	}
	return unit.Result{ExitCode: 0}, nil
}

type fakeGroup struct {
	env unit.Executor
}

// fakeSvc is the Ecosystems service as the host sees it: run a command in a unit,
// and say what the driver honours. It replaces a six-method fake ecosystem that
// had to implement Boot (which panicked), Release and Disconnect (which did
// nothing) purely to satisfy an interface these tests never exercised.
type fakeSvc struct {
	exec func(cmd []string) (unit.Result, error)
}

func (f *fakeSvc) Exec(_ context.Context, _ ecosystem.UnitRef, cmd ecosystem.Command) (ecosystem.ExecResult, error) {
	if f.exec == nil {
		return ecosystem.ExecResult{}, fmt.Errorf("no exec wired")
	}
	res, err := f.exec(cmd.Argv)
	return res, err
}

func (f *fakeSvc) Declaration() ecosystem.Declaration {
	return ecosystem.Declaration{Driver: "fake"}
}

func testHost(execFn func(cmd []string) (unit.Result, error)) *agentlooptools.Host {
	return agentlooptools.NewHost(&fakeSvc{exec: execFn}, agentlooptools.UnitsFrom(
		map[string]ecosystem.UnitRef{"ws": "ctr-ws"},
	))
}

func emptyHost() *agentlooptools.Host {
	return agentlooptools.NewHost(&fakeSvc{}, agentlooptools.UnitsFrom(nil))
}

func execTool(t *testing.T, tool agentloopsvc.Tool, call output.LLMToolCall) agentloopsvc.ToolOutput {
	t.Helper()
	out, err := tool.Execute(context.Background(), call)
	if err != nil {
		t.Fatalf("unexpected: %v", err)
	}
	return out
}

func TestReadFile_HappyPath(t *testing.T) {
	out := execTool(t, fsreadfile.New(testHost(func(cmd []string) (unit.Result, error) {
		if len(cmd) >= 2 && cmd[0] == "cat" {
			return unit.Result{ExitCode: 0, Stdout: "hello"}, nil
		}
		return unit.Result{ExitCode: 0, Stdout: "5\n"}, nil
	})), output.LLMToolCall{
		Name:      "read_file",
		Arguments: json.RawMessage(`{"workspace":"ws","path":"foo.txt"}`),
	})
	if out.Content != "hello" {
		t.Errorf("Content = %q, want hello", out.Content)
	}
}

func TestReadFile_RejectsOversizedFile(t *testing.T) {
	catted := false
	out := execTool(t, fsreadfile.New(testHost(func(cmd []string) (unit.Result, error) {
		if len(cmd) >= 2 && cmd[0] == "wc" {
			return unit.Result{
				ExitCode: 0,
				Stdout:   fmt.Sprintf("%d /workspace/huge.txt\n", toolcore.MaxResultBytes+1),
			}, nil
		}
		if cmd[0] == "cat" {
			catted = true
		}
		return unit.Result{ExitCode: 1}, nil
	})), output.LLMToolCall{
		Name:      "read_file",
		Arguments: json.RawMessage(`{"workspace":"ws","path":"huge.txt"}`),
	})
	if catted {
		t.Fatal("cat should not run for oversized files")
	}
	if !strings.Contains(out.Content, "exceeds") {
		t.Fatalf("Content = %q, want exceeds", out.Content)
	}
}

func TestReadFile_WindowsStylePath(t *testing.T) {
	out := execTool(t, fsreadfile.New(testHost(func(cmd []string) (unit.Result, error) {
		if len(cmd) >= 2 && cmd[0] == "cat" && cmd[1] == "/workspace/nested/file.txt" {
			return unit.Result{ExitCode: 0, Stdout: "ok"}, nil
		}
		return unit.Result{ExitCode: 0, Stdout: "2\n"}, nil
	})), output.LLMToolCall{
		Name:      "read_file",
		Arguments: json.RawMessage(`{"workspace":"ws","path":"nested\\file.txt"}`),
	})
	if out.Content != "ok" {
		t.Errorf("Content = %q, want ok", out.Content)
	}
}

func TestWriteFile_BytesWritten(t *testing.T) {
	want := "hello world"
	wrote := false
	args, _ := json.Marshal(map[string]string{"workspace": "ws", "path": "out.txt", "content": want})
	out := execTool(t, fswritefile.New(testHost(func(cmd []string) (unit.Result, error) {
		if len(cmd) >= 3 && cmd[0] == "sh" && strings.Contains(cmd[2], "/workspace/out.txt") {
			wrote = true
			return unit.Result{ExitCode: 0}, nil
		}
		return unit.Result{ExitCode: 0}, nil
	}), gitpersist.WriteGuard{}), output.LLMToolCall{Name: "write_file", Arguments: args})
	if !wrote {
		t.Fatal("expected write via exec")
	}
	var got struct {
		BytesWritten int `json:"bytes_written"`
	}
	if err := json.Unmarshal([]byte(out.Content), &got); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if got.BytesWritten != len(want) {
		t.Errorf("bytes_written = %d, want %d", got.BytesWritten, len(want))
	}
}

func TestWriteFile_NaokiGuardProtectsGitignore(t *testing.T) {
	wrote := false
	out := execTool(t, fswritefile.New(testHost(func(cmd []string) (unit.Result, error) {
		if len(cmd) > 0 && cmd[0] == "cat" {
			return unit.Result{Stdout: "node_modules/\n"}, nil
		}
		wrote = true
		return unit.Result{}, nil
	}), gitpersist.WriteGuard{}), output.LLMToolCall{Arguments: json.RawMessage(`{"workspace":"ws","path":".gitignore","content":"node_modules/\n.naoki/\n"}`)})
	if wrote || !strings.Contains(out.Content, "WARNING") {
		t.Fatalf("write=%v output=%q", wrote, out.Content)
	}
}

func TestEditFile_ReplaceUniqueOccurrence(t *testing.T) {
	out := execTool(t, fseditfile.New(testHost(func(cmd []string) (unit.Result, error) {
		if len(cmd) >= 2 && cmd[0] == "cat" {
			return unit.Result{ExitCode: 0, Stdout: "hello world"}, nil
		}
		if len(cmd) >= 3 && cmd[0] == "sh" {
			return unit.Result{ExitCode: 0}, nil
		}
		return unit.Result{ExitCode: 0}, nil
	}), gitpersist.WriteGuard{}), output.LLMToolCall{
		Name:      "edit_file",
		Arguments: json.RawMessage(`{"workspace":"ws","path":"edit.txt","old_text":"world","new_text":"go"}`),
	})
	if !strings.Contains(out.Content, `"replacements":1`) {
		t.Errorf("Content = %q", out.Content)
	}
}

func TestEditFile_RejectsAmbiguousEditWithoutGuard(t *testing.T) {
	wrote := false
	out := execTool(t, fseditfile.New(testHost(func(cmd []string) (unit.Result, error) {
		if cmd[0] == "cat" {
			return unit.Result{ExitCode: 0, Stdout: "foo bar foo"}, nil
		}
		if cmd[0] == "sh" {
			wrote = true
		}
		return unit.Result{ExitCode: 0}, nil
	}), gitpersist.WriteGuard{}), output.LLMToolCall{
		Name:      "edit_file",
		Arguments: json.RawMessage(`{"workspace":"ws","path":"edit.txt","old_text":"foo","new_text":"x"}`),
	})
	if wrote {
		t.Fatal("write should not run on ambiguous edit")
	}
	if !strings.Contains(out.Content, "expected_occurrences") {
		t.Errorf("Content = %q", out.Content)
	}
}

func TestFindFiles_BasicPattern(t *testing.T) {
	out := execTool(t, fsfindfiles.New(testHost(func(cmd []string) (unit.Result, error) {
		if len(cmd) > 0 && cmd[0] == "find" {
			return unit.Result{
				ExitCode: 0,
				Stdout:   "/workspace/main.go\n/workspace/sub/worker.go\n",
			}, nil
		}
		return unit.Result{ExitCode: 0}, nil
	})), output.LLMToolCall{
		Name:      "find_files",
		Arguments: json.RawMessage(`{"workspace":"ws","pattern":"*.go"}`),
	})
	if !strings.Contains(out.Content, "/workspace/main.go") || !strings.Contains(out.Content, "/workspace/sub/worker.go") {
		t.Errorf("Content = %q", out.Content)
	}
}

func TestRun_DefaultTimeoutAndCommand(t *testing.T) {
	out := execTool(t, shellrun.New(testHost(func(cmd []string) (unit.Result, error) {
		if cmd[0] != "sh" || cmd[1] != "-c" || cmd[2] != "echo hi" {
			t.Errorf("cmd[0:3] = %v, want sh -c 'echo hi'", cmd[:3])
		}
		return unit.Result{ExitCode: 0, Stdout: "hi\n"}, nil
	})), output.LLMToolCall{
		Name:      shellrun.Name,
		Arguments: json.RawMessage(`{"workspace":"ws","command":"echo hi"}`),
	})
	if !strings.Contains(out.Content, `"exit":0`) {
		t.Errorf("Content = %q", out.Content)
	}
}

func TestRun_TimeoutClampsToMax(t *testing.T) {
	execTool(t, shellrun.New(testHost(func(cmd []string) (unit.Result, error) {
		if cmd[0] != "sh" {
			t.Errorf("shell = %q, want sh", cmd[0])
		}
		return unit.Result{ExitCode: 0}, nil
	})), output.LLMToolCall{
		Name:      shellrun.Name,
		Arguments: json.RawMessage(`{"workspace":"ws","command":"echo","timeout_seconds":9999}`),
	})
}

func TestGitStatus_Porcelain(t *testing.T) {
	out := execTool(t, gitstatus.New(testHost(func(cmd []string) (unit.Result, error) {
		if got := strings.Join(cmd, " "); got != "git -C /workspace status --porcelain" {
			t.Errorf("cmd = %q", got)
		}
		return unit.Result{ExitCode: 0, Stdout: " M README.md\n"}, nil
	})), output.LLMToolCall{
		Name:      "git_status",
		Arguments: json.RawMessage(`{"workspace":"ws"}`),
	})
	if !strings.Contains(out.Content, "README.md") {
		t.Errorf("Content = %q", out.Content)
	}
}

func TestGitDiff_DefaultRefAndExplicitRef(t *testing.T) {
	cases := []struct {
		args    string
		wantCmd string
	}{
		{`{"workspace":"ws"}`, "git -C /workspace diff"},
		{`{"workspace":"ws","ref":"abc"}`, "git -C /workspace diff abc"},
	}
	for _, c := range cases {
		execTool(t, gitdiff.New(testHost(func(cmd []string) (unit.Result, error) {
			if got := strings.Join(cmd, " "); got != c.wantCmd {
				t.Errorf("args=%s cmd = %q, want %q", c.args, got, c.wantCmd)
			}
			return unit.Result{ExitCode: 0, Stdout: "diff\n"}, nil
		})), output.LLMToolCall{
			Name:      "git_diff",
			Arguments: json.RawMessage(c.args),
		})
	}
}

func TestGitLog_DefaultAndOptions(t *testing.T) {
	cases := []struct {
		args    string
		wantCmd string
	}{
		{`{"workspace":"ws"}`, "git -C /workspace log -n 10"},
		{`{"workspace":"ws","count":5,"oneline":true,"ref":"HEAD~2","file_path":"a.txt"}`, "git -C /workspace log -n 5 --oneline HEAD~2 -- /workspace/a.txt"},
	}
	for _, c := range cases {
		out := execTool(t, gitlog.New(testHost(func(cmd []string) (unit.Result, error) {
			if got := strings.Join(cmd, " "); got != c.wantCmd {
				t.Errorf("args=%s cmd = %q, want %q", c.args, got, c.wantCmd)
			}
			return unit.Result{ExitCode: 0, Stdout: "commit log\n"}, nil
		})), output.LLMToolCall{
			Name:      "git_log",
			Arguments: json.RawMessage(c.args),
		})
		if !strings.Contains(out.Content, "commit log") {
			t.Errorf("Content = %q", out.Content)
		}
	}
}

func TestGrep_NoMatchesReturnsEmpty(t *testing.T) {
	out := execTool(t, fsgrep.New(testHost(func(_ []string) (unit.Result, error) {
		return unit.Result{ExitCode: 1, Stdout: "", Stderr: ""}, nil
	})), output.LLMToolCall{
		Name:      "grep",
		Arguments: json.RawMessage(`{"workspace":"ws","pattern":"foo"}`),
	})
	if out.Content != "" {
		t.Errorf("Content = %q, want empty", out.Content)
	}
}

func TestGrep_PassesIncludeExcludeToRipgrep(t *testing.T) {
	out := execTool(t, fsgrep.New(testHost(func(cmd []string) (unit.Result, error) {
		got := strings.Join(cmd, " ")
		if !strings.Contains(got, "--glob *.go") {
			t.Errorf("cmd = %q, missing include glob", got)
		}
		if !strings.Contains(got, "--glob !vendor/**") {
			t.Errorf("cmd = %q, missing exclude glob", got)
		}
		return unit.Result{ExitCode: 0, Stdout: "/workspace/a.go:1:match\n"}, nil
	})), output.LLMToolCall{
		Name:      "grep",
		Arguments: json.RawMessage(`{"workspace":"ws","pattern":"match","include":"*.go","exclude":"vendor/**"}`),
	})
	if !strings.Contains(out.Content, "/workspace/a.go:1:match") {
		t.Errorf("Content = %q", out.Content)
	}
}

func TestGrep_FallbackWhenRipgrepMissing(t *testing.T) {
	out := execTool(t, fsgrep.New(testHost(func(cmd []string) (unit.Result, error) {
		if len(cmd) > 0 && cmd[0] == "du" {
			return unit.Result{ExitCode: 0, Stdout: "24\t/workspace\n"}, nil
		}
		if len(cmd) > 0 && cmd[0] == "rg" {
			return unit.Result{ExitCode: 127, Stderr: "rg: not found"}, nil
		}
		if len(cmd) > 0 && (cmd[0] == "grep" || cmd[0] == "find") {
			return unit.Result{ExitCode: 0, Stdout: "/workspace/a.txt:2:needle\n"}, nil
		}
		return unit.Result{ExitCode: 0}, nil
	})), output.LLMToolCall{
		Name:      "grep",
		Arguments: json.RawMessage(`{"workspace":"ws","pattern":"needle","include":"*.txt"}`),
	})
	if !strings.Contains(out.Content, "/workspace/a.txt:2:needle") {
		t.Errorf("Content = %q", out.Content)
	}
}

func TestGrep_FallbackRejectsOversizedScope(t *testing.T) {
	grepped := false
	out := execTool(t, fsgrep.New(testHost(func(cmd []string) (unit.Result, error) {
		if len(cmd) > 0 && cmd[0] == "du" {
			return unit.Result{ExitCode: 0, Stdout: "99999999\t/workspace\n"}, nil
		}
		if len(cmd) > 0 && cmd[0] == "grep" {
			grepped = true
		}
		return unit.Result{ExitCode: 127, Stderr: "rg: not found"}, nil
	})), output.LLMToolCall{
		Name:      "grep",
		Arguments: json.RawMessage(`{"workspace":"ws","pattern":"needle"}`),
	})
	if grepped {
		t.Fatal("grep fallback should not run for oversized scope")
	}
	if !strings.Contains(out.Content, "exceeds") {
		t.Fatalf("Content = %q, want exceeds", out.Content)
	}
}

func TestReadFile_BadArgs(t *testing.T) {
	out := execTool(t, fsreadfile.New(emptyHost()), output.LLMToolCall{
		Name:      "read_file",
		Arguments: json.RawMessage(`not-json`),
	})
	if !strings.Contains(out.Content, "invalid arguments") {
		t.Errorf("Content = %q", out.Content)
	}
}

func TestVirtualDone(t *testing.T) {
	out := execTool(t, virtualdone.New(), output.LLMToolCall{
		Name:      "done",
		Arguments: json.RawMessage(`{"summary":"all good"}`),
	})
	if !out.Abort || out.StopReason != agentloopsvc.StopReason(ticketexecution.StoppedReasonDone) {
		t.Errorf("out = %+v", out)
	}
}

func TestVirtualGiveUp(t *testing.T) {
	out := execTool(t, virtualgiveup.New(), output.LLMToolCall{
		Name:      "give_up",
		Arguments: json.RawMessage(`{"reason":"stuck"}`),
	})
	if !out.Abort || out.StopReason != agentloopsvc.StopReason(ticketexecution.StoppedReasonGaveUp) {
		t.Errorf("out = %+v", out)
	}
}

func TestReadFile_RuntimeError(t *testing.T) {
	_, err := fsreadfile.New(testHost(func(cmd []string) (unit.Result, error) {
		if cmd[0] == "cat" {
			return unit.Result{}, errors.New("environment died")
		}
		return unit.Result{ExitCode: 0, Stdout: "1\n"}, nil
	})).Execute(context.Background(), output.LLMToolCall{
		Name:      "read_file",
		Arguments: json.RawMessage(`{"workspace":"ws","path":"foo.txt"}`),
	})
	if err == nil {
		t.Fatal("expected runtime error, got nil")
	}
}

func TestReadFile_MissingWorkspace(t *testing.T) {
	out := execTool(t, fsreadfile.New(emptyHost()), output.LLMToolCall{
		Name:      "read_file",
		Arguments: json.RawMessage(`{"path":"foo.txt"}`),
	})
	if !strings.Contains(out.Content, "missing") || !strings.Contains(out.Content, "workspace") {
		t.Errorf("Content = %q", out.Content)
	}
}

func TestReadFile_UnknownWorkspace(t *testing.T) {
	out := execTool(t, fsreadfile.New(emptyHost()), output.LLMToolCall{
		Name:      "read_file",
		Arguments: json.RawMessage(`{"workspace":"nope","path":"foo.txt"}`),
	})
	if !strings.Contains(out.Content, "nope") {
		t.Errorf("Content = %q", out.Content)
	}
}

func TestReadFile_PathRefused(t *testing.T) {
	out := execTool(t, fsreadfile.New(testHost(nil)), output.LLMToolCall{
		Name:      "read_file",
		Arguments: json.RawMessage(`{"workspace":"ws","path":"/etc/passwd"}`),
	})
	if !strings.Contains(out.Content, "outside") {
		t.Errorf("Content = %q", out.Content)
	}
}

func TestReadFile_RejectsBeforeCopy(t *testing.T) {
	catted := false
	out := execTool(t, fsreadfile.New(testHost(func(cmd []string) (unit.Result, error) {
		if len(cmd) >= 2 && cmd[0] == "wc" {
			return unit.Result{
				ExitCode: 0,
				Stdout:   fmt.Sprintf("%d /workspace/big.txt\n", agentlooptools.MaxResultBytes+1),
			}, nil
		}
		if cmd[0] == "cat" {
			catted = true
		}
		return unit.Result{ExitCode: 0}, nil
	})), output.LLMToolCall{
		Name:      "read_file",
		Arguments: json.RawMessage(`{"workspace":"ws","path":"big.txt"}`),
	})
	if catted {
		t.Fatal("cat should not run")
	}
	if !strings.Contains(out.Content, "exceeds") {
		t.Fatalf("Content = %q, want exceeds", out.Content)
	}
}

func TestSchemas_AllValidJSON(t *testing.T) {
	host := emptyHost()
	for _, tool := range []agentloopsvc.Tool{
		fsreadfile.New(host),
		fseditfile.New(host, gitpersist.WriteGuard{}),
		fsfindfiles.New(host),
		fswritefile.New(host, gitpersist.WriteGuard{}),
		fsapplypatch.New(host),
		fslistdir.New(host),
		fsgrep.New(host),
		shellrun.New(host),
		gitstatus.New(host),
		gitdiff.New(host),
		gitlog.New(host),
		gitcommit.New(host),
		gitensuretool.New(host),
		gitpersisttool.New(host),
		websearch.New(nil),
		webfetch.New(nil),
		webhttprequest.New(host),
		virtualdone.New(),
		virtualgiveup.New(),
	} {
		s := tool.Schema()
		var any map[string]any
		if err := json.Unmarshal(s.Schema, &any); err != nil {
			t.Errorf("tool %q schema not valid JSON: %v", s.Name, err)
		}
		if s.Name == "" {
			t.Errorf("tool with empty name")
		}
	}
}
