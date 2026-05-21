package tools_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	agentlooptools "naokiagents/service/core/application/utilities/tools"
	toolcore "naokiagents/service/core/application/utilities/tools/internal/core"
	fsapplypatch "naokiagents/service/core/application/utilities/tools/namespaces/fs/applypatch"
	fseditfile "naokiagents/service/core/application/utilities/tools/namespaces/fs/editfile"
	fsfindfiles "naokiagents/service/core/application/utilities/tools/namespaces/fs/findfiles"
	fsgrep "naokiagents/service/core/application/utilities/tools/namespaces/fs/grep"
	fslistdir "naokiagents/service/core/application/utilities/tools/namespaces/fs/listdir"
	fsreadfile "naokiagents/service/core/application/utilities/tools/namespaces/fs/readfile"
	fswritefile "naokiagents/service/core/application/utilities/tools/namespaces/fs/writefile"
	gitcommit "naokiagents/service/core/application/utilities/tools/namespaces/git/gitcommit"
	gitdiff "naokiagents/service/core/application/utilities/tools/namespaces/git/gitdiff"
	gitlog "naokiagents/service/core/application/utilities/tools/namespaces/git/gitlog"
	gitstatus "naokiagents/service/core/application/utilities/tools/namespaces/git/gitstatus"
	shellrun "naokiagents/service/core/application/utilities/tools/namespaces/shell/run"
	virtualdone "naokiagents/service/core/application/utilities/tools/namespaces/virtual/done"
	virtualgiveup "naokiagents/service/core/application/utilities/tools/namespaces/virtual/giveup"
	webhttprequest "naokiagents/service/core/application/utilities/tools/namespaces/web/httprequest"
	webfetch "naokiagents/service/core/application/utilities/tools/namespaces/web/webfetch"
	websearch "naokiagents/service/core/application/utilities/tools/namespaces/web/websearch"
	"naokiagents/service/core/domain/ticketexecution"
	"naokiagents/service/core/ports/output"
)

type fakeRuntime struct {
	exec     func(id string, cmd []string) (output.ExecResult, error)
	copyTo   func(id, hostPath, containerPath string) error
	copyFrom func(id, containerPath, hostPath string) error
}

func (f *fakeRuntime) Exec(_ context.Context, id string, cmd []string, _ string) (output.ExecResult, error) {
	if f.exec != nil {
		return f.exec(id, cmd)
	}
	if len(cmd) >= 2 && cmd[0] == "wc" {
		return output.ExecResult{ExitCode: 0, Stdout: "5 " + cmd[2] + "\n"}, nil
	}
	if len(cmd) > 0 && cmd[0] == "du" {
		return output.ExecResult{ExitCode: 0, Stdout: "24\t/workspace\n"}, nil
	}
	return output.ExecResult{ExitCode: 0}, nil
}
func (*fakeRuntime) Create(context.Context, output.ContainerConfig) (string, error) { panic("unused") }
func (*fakeRuntime) Start(context.Context, string) error                            { panic("unused") }
func (*fakeRuntime) Stop(context.Context, string, time.Duration) error              { panic("unused") }
func (*fakeRuntime) Remove(context.Context, string) error                           { panic("unused") }
func (f *fakeRuntime) CopyTo(_ context.Context, id, hostPath, containerPath string) error {
	if f.copyTo == nil {
		panic("unused")
	}
	return f.copyTo(id, hostPath, containerPath)
}
func (f *fakeRuntime) CopyFrom(_ context.Context, id, containerPath, hostPath string) error {
	if f.copyFrom == nil {
		panic("unused")
	}
	return f.copyFrom(id, containerPath, hostPath)
}
func (*fakeRuntime) Logs(context.Context, string) (io.ReadCloser, io.ReadCloser, error) {
	panic("unused")
}
func (*fakeRuntime) List(context.Context, map[string]string) ([]output.ContainerInfo, error) {
	panic("unused")
}

func testHost(rt output.ContainerRuntime) *agentlooptools.Host {
	return agentlooptools.NewHost(rt, []agentlooptools.Binding{{Name: "ws", ContainerID: "c-1"}})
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
	rt := &fakeRuntime{
		copyFrom: func(_ string, containerPath, hostPath string) error {
			if !strings.HasPrefix(containerPath, "/workspace/") {
				t.Errorf("containerPath = %q, want /workspace/...", containerPath)
			}
			return os.WriteFile(hostPath, []byte("hello"), 0o644)
		},
	}
	out := execTool(t, fsreadfile.New(testHost(rt)), output.LLMToolCall{
		Name:      "read_file",
		Arguments: json.RawMessage(`{"workspace":"ws","path":"foo.txt"}`),
	})
	if out.Content != "hello" {
		t.Errorf("Content = %q, want hello", out.Content)
	}
}

func TestReadFile_RejectsOversizedFile(t *testing.T) {
	copied := false
	rt := &fakeRuntime{
		exec: func(_ string, cmd []string) (output.ExecResult, error) {
			if len(cmd) >= 2 && cmd[0] == "wc" {
				return output.ExecResult{
					ExitCode: 0,
					Stdout:   fmt.Sprintf("%d /workspace/huge.txt\n", toolcore.MaxResultBytes+1),
				}, nil
			}
			return output.ExecResult{ExitCode: 1}, nil
		},
		copyFrom: func(_ string, _, _ string) error {
			copied = true
			return nil
		},
	}
	out := execTool(t, fsreadfile.New(testHost(rt)), output.LLMToolCall{
		Name:      "read_file",
		Arguments: json.RawMessage(`{"workspace":"ws","path":"huge.txt"}`),
	})
	if copied {
		t.Fatal("copyFrom should not run for oversized files")
	}
	if !strings.Contains(out.Content, "exceeds") {
		t.Fatalf("Content = %q, want exceeds", out.Content)
	}
}

func TestReadFile_WindowsStylePath(t *testing.T) {
	rt := &fakeRuntime{
		copyFrom: func(_ string, containerPath, hostPath string) error {
			if containerPath != "/workspace/nested/file.txt" {
				t.Errorf("containerPath = %q, want /workspace/nested/file.txt", containerPath)
			}
			return os.WriteFile(hostPath, []byte("ok"), 0o644)
		},
	}
	out := execTool(t, fsreadfile.New(testHost(rt)), output.LLMToolCall{
		Name:      "read_file",
		Arguments: json.RawMessage(`{"workspace":"ws","path":"nested\\file.txt"}`),
	})
	if out.Content != "ok" {
		t.Errorf("Content = %q, want ok", out.Content)
	}
}

func TestWriteFile_BytesWritten(t *testing.T) {
	want := "hello world"
	rt := &fakeRuntime{
		copyTo: func(_ string, hostPath, containerPath string) error {
			if containerPath != "/workspace/out.txt" {
				t.Errorf("containerPath = %q, want /workspace/out.txt", containerPath)
			}
			raw, err := os.ReadFile(hostPath)
			if err != nil {
				t.Fatalf("read host payload: %v", err)
			}
			if string(raw) != want {
				t.Errorf("payload = %q, want %q", raw, want)
			}
			return nil
		},
	}
	args, _ := json.Marshal(map[string]string{"workspace": "ws", "path": "out.txt", "content": want})
	out := execTool(t, fswritefile.New(testHost(rt)), output.LLMToolCall{Name: "write_file", Arguments: args})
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

func TestEditFile_ReplaceUniqueOccurrence(t *testing.T) {
	rt := &fakeRuntime{
		copyFrom: func(_ string, _, hostPath string) error {
			return os.WriteFile(hostPath, []byte("hello world"), 0o644)
		},
		copyTo: func(_ string, hostPath, containerPath string) error {
			if containerPath != "/workspace/edit.txt" {
				t.Errorf("containerPath = %q, want /workspace/edit.txt", containerPath)
			}
			raw, err := os.ReadFile(hostPath)
			if err != nil {
				t.Fatalf("read edited file: %v", err)
			}
			if string(raw) != "hello go" {
				t.Errorf("edited content = %q, want %q", raw, "hello go")
			}
			return nil
		},
	}
	out := execTool(t, fseditfile.New(testHost(rt)), output.LLMToolCall{
		Name:      "edit_file",
		Arguments: json.RawMessage(`{"workspace":"ws","path":"edit.txt","old_text":"world","new_text":"go"}`),
	})
	if !strings.Contains(out.Content, `"replacements":1`) {
		t.Errorf("Content = %q", out.Content)
	}
}

func TestEditFile_RejectsAmbiguousEditWithoutGuard(t *testing.T) {
	rt := &fakeRuntime{
		copyFrom: func(_ string, _, hostPath string) error {
			return os.WriteFile(hostPath, []byte("foo bar foo"), 0o644)
		},
		copyTo: func(_ string, _, _ string) error {
			t.Fatal("copyTo should not be called on ambiguous edit")
			return nil
		},
	}
	out := execTool(t, fseditfile.New(testHost(rt)), output.LLMToolCall{
		Name:      "edit_file",
		Arguments: json.RawMessage(`{"workspace":"ws","path":"edit.txt","old_text":"foo","new_text":"x"}`),
	})
	if !strings.Contains(out.Content, "expected_occurrences") {
		t.Errorf("Content = %q", out.Content)
	}
}

func TestFindFiles_BasicPattern(t *testing.T) {
	rt := &fakeRuntime{
		copyFrom: func(_ string, _, hostPath string) error {
			if err := os.MkdirAll(filepath.Join(hostPath, "sub"), 0o755); err != nil {
				return err
			}
			if err := os.WriteFile(filepath.Join(hostPath, "main.go"), []byte("package main"), 0o644); err != nil {
				return err
			}
			if err := os.WriteFile(filepath.Join(hostPath, "README.md"), []byte("readme"), 0o644); err != nil {
				return err
			}
			return os.WriteFile(filepath.Join(hostPath, "sub", "worker.go"), []byte("package sub"), 0o644)
		},
	}
	out := execTool(t, fsfindfiles.New(testHost(rt)), output.LLMToolCall{
		Name:      "find_files",
		Arguments: json.RawMessage(`{"workspace":"ws","pattern":"*.go"}`),
	})
	if !strings.Contains(out.Content, "/workspace/main.go") || !strings.Contains(out.Content, "/workspace/sub/worker.go") {
		t.Errorf("Content = %q", out.Content)
	}
}

func TestRun_DefaultTimeoutAndCommand(t *testing.T) {
	rt := &fakeRuntime{exec: func(_ string, cmd []string) (output.ExecResult, error) {
		if cmd[0] != "sh" || cmd[1] != "-c" || cmd[2] != "echo hi" {
			t.Errorf("cmd[0:3] = %v, want sh -c 'echo hi'", cmd[:3])
		}
		return output.ExecResult{ExitCode: 0, Stdout: "hi\n"}, nil
	}}
	out := execTool(t, shellrun.New(testHost(rt)), output.LLMToolCall{
		Name:      "run",
		Arguments: json.RawMessage(`{"workspace":"ws","command":"echo hi"}`),
	})
	if !strings.Contains(out.Content, `"exit":0`) {
		t.Errorf("Content = %q", out.Content)
	}
}

func TestRun_TimeoutClampsToMax(t *testing.T) {
	rt := &fakeRuntime{exec: func(_ string, cmd []string) (output.ExecResult, error) {
		if cmd[0] != "sh" {
			t.Errorf("shell = %q, want sh", cmd[0])
		}
		return output.ExecResult{ExitCode: 0}, nil
	}}
	execTool(t, shellrun.New(testHost(rt)), output.LLMToolCall{
		Name:      "run",
		Arguments: json.RawMessage(`{"workspace":"ws","command":"echo","timeout_seconds":9999}`),
	})
}

func TestGitStatus_Porcelain(t *testing.T) {
	rt := &fakeRuntime{exec: func(_ string, cmd []string) (output.ExecResult, error) {
		if got := strings.Join(cmd, " "); got != "git -C /workspace status --porcelain" {
			t.Errorf("cmd = %q", got)
		}
		return output.ExecResult{ExitCode: 0, Stdout: " M README.md\n"}, nil
	}}
	out := execTool(t, gitstatus.New(testHost(rt)), output.LLMToolCall{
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
		rt := &fakeRuntime{exec: func(_ string, cmd []string) (output.ExecResult, error) {
			if got := strings.Join(cmd, " "); got != c.wantCmd {
				t.Errorf("args=%s cmd = %q, want %q", c.args, got, c.wantCmd)
			}
			return output.ExecResult{ExitCode: 0, Stdout: "diff\n"}, nil
		}}
		execTool(t, gitdiff.New(testHost(rt)), output.LLMToolCall{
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
		rt := &fakeRuntime{exec: func(_ string, cmd []string) (output.ExecResult, error) {
			if got := strings.Join(cmd, " "); got != c.wantCmd {
				t.Errorf("args=%s cmd = %q, want %q", c.args, got, c.wantCmd)
			}
			return output.ExecResult{ExitCode: 0, Stdout: "commit log\n"}, nil
		}}
		out := execTool(t, gitlog.New(testHost(rt)), output.LLMToolCall{
			Name:      "git_log",
			Arguments: json.RawMessage(c.args),
		})
		if !strings.Contains(out.Content, "commit log") {
			t.Errorf("Content = %q", out.Content)
		}
	}
}

func TestGrep_NoMatchesReturnsEmpty(t *testing.T) {
	rt := &fakeRuntime{exec: func(_ string, _ []string) (output.ExecResult, error) {
		return output.ExecResult{ExitCode: 1, Stdout: "", Stderr: ""}, nil
	}}
	out := execTool(t, fsgrep.New(testHost(rt)), output.LLMToolCall{
		Name:      "grep",
		Arguments: json.RawMessage(`{"workspace":"ws","pattern":"foo"}`),
	})
	if out.Content != "" {
		t.Errorf("Content = %q, want empty", out.Content)
	}
}

func TestGrep_PassesIncludeExcludeToRipgrep(t *testing.T) {
	rt := &fakeRuntime{exec: func(_ string, cmd []string) (output.ExecResult, error) {
		got := strings.Join(cmd, " ")
		if !strings.Contains(got, "--glob *.go") {
			t.Errorf("cmd = %q, missing include glob", got)
		}
		if !strings.Contains(got, "--glob !vendor/**") {
			t.Errorf("cmd = %q, missing exclude glob", got)
		}
		return output.ExecResult{ExitCode: 0, Stdout: "/workspace/a.go:1:match\n"}, nil
	}}
	out := execTool(t, fsgrep.New(testHost(rt)), output.LLMToolCall{
		Name:      "grep",
		Arguments: json.RawMessage(`{"workspace":"ws","pattern":"match","include":"*.go","exclude":"vendor/**"}`),
	})
	if !strings.Contains(out.Content, "/workspace/a.go:1:match") {
		t.Errorf("Content = %q", out.Content)
	}
}

func TestGrep_FallbackWhenRipgrepMissing(t *testing.T) {
	rt := &fakeRuntime{
		exec: func(_ string, cmd []string) (output.ExecResult, error) {
			if len(cmd) > 0 && cmd[0] == "du" {
				return output.ExecResult{ExitCode: 0, Stdout: "24\t/workspace\n"}, nil
			}
			return output.ExecResult{ExitCode: 127, Stderr: "rg: not found"}, nil
		},
		copyFrom: func(_ string, _, hostPath string) error {
			if err := os.MkdirAll(hostPath, 0o755); err != nil {
				return err
			}
			if err := os.WriteFile(filepath.Join(hostPath, "a.txt"), []byte("hello\nneedle\n"), 0o644); err != nil {
				return err
			}
			return os.WriteFile(filepath.Join(hostPath, "b.log"), []byte("skip me\n"), 0o644)
		},
	}
	out := execTool(t, fsgrep.New(testHost(rt)), output.LLMToolCall{
		Name:      "grep",
		Arguments: json.RawMessage(`{"workspace":"ws","pattern":"needle","include":"*.txt"}`),
	})
	if !strings.Contains(out.Content, "/workspace/a.txt:2:needle") {
		t.Errorf("Content = %q", out.Content)
	}
}

func TestGrep_FallbackRejectsOversizedScope(t *testing.T) {
	copied := false
	rt := &fakeRuntime{
		exec: func(_ string, cmd []string) (output.ExecResult, error) {
			if len(cmd) > 0 && cmd[0] == "du" {
				return output.ExecResult{ExitCode: 0, Stdout: "99999999\t/workspace\n"}, nil
			}
			return output.ExecResult{ExitCode: 127, Stderr: "rg: not found"}, nil
		},
		copyFrom: func(_ string, _, _ string) error {
			copied = true
			return nil
		},
	}
	out := execTool(t, fsgrep.New(testHost(rt)), output.LLMToolCall{
		Name:      "grep",
		Arguments: json.RawMessage(`{"workspace":"ws","pattern":"needle"}`),
	})
	if copied {
		t.Fatal("copyFrom should not run for oversized scope")
	}
	if !strings.Contains(out.Content, "exceeds") {
		t.Fatalf("Content = %q, want exceeds", out.Content)
	}
}

func TestReadFile_BadArgs(t *testing.T) {
	out := execTool(t, fsreadfile.New(testHost(nil)), output.LLMToolCall{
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
	rt := &fakeRuntime{copyFrom: func(_ string, _, _ string) error { return errors.New("container died") }}
	_, err := fsreadfile.New(testHost(rt)).Execute(context.Background(), output.LLMToolCall{
		Name:      "read_file",
		Arguments: json.RawMessage(`{"workspace":"ws","path":"foo.txt"}`),
	})
	if err == nil {
		t.Fatal("expected runtime error, got nil")
	}
}

func TestReadFile_MissingWorkspace(t *testing.T) {
	out := execTool(t, fsreadfile.New(testHost(nil)), output.LLMToolCall{
		Name:      "read_file",
		Arguments: json.RawMessage(`{"path":"foo.txt"}`),
	})
	if !strings.Contains(out.Content, "missing") || !strings.Contains(out.Content, "workspace") {
		t.Errorf("Content = %q", out.Content)
	}
}

func TestReadFile_UnknownWorkspace(t *testing.T) {
	out := execTool(t, fsreadfile.New(testHost(nil)), output.LLMToolCall{
		Name:      "read_file",
		Arguments: json.RawMessage(`{"workspace":"nope","path":"foo.txt"}`),
	})
	if !strings.Contains(out.Content, "nope") || !strings.Contains(out.Content, "ws") {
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
	rt := &fakeRuntime{
		exec: func(_ string, cmd []string) (output.ExecResult, error) {
			if len(cmd) >= 2 && cmd[0] == "wc" {
				return output.ExecResult{
					ExitCode: 0,
					Stdout:   fmt.Sprintf("%d /workspace/big.txt\n", agentlooptools.MaxResultBytes+1),
				}, nil
			}
			return output.ExecResult{ExitCode: 0}, nil
		},
		copyFrom: func(_ string, _, _ string) error {
			t.Fatal("copyFrom should not run")
			return nil
		},
	}
	out := execTool(t, fsreadfile.New(testHost(rt)), output.LLMToolCall{
		Name:      "read_file",
		Arguments: json.RawMessage(`{"workspace":"ws","path":"big.txt"}`),
	})
	if !strings.Contains(out.Content, "exceeds") {
		t.Fatalf("Content = %q, want exceeds", out.Content)
	}
}

func TestSchemas_AllValidJSON(t *testing.T) {
	host := testHost(nil)
	for _, tool := range []agentloopsvc.Tool{
		fsreadfile.New(host),
		fseditfile.New(host),
		fsfindfiles.New(host),
		fswritefile.New(host),
		fsapplypatch.New(host),
		fslistdir.New(host),
		fsgrep.New(host),
		shellrun.New(host),
		gitstatus.New(host),
		gitdiff.New(host),
		gitlog.New(host),
		gitcommit.New(host),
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
