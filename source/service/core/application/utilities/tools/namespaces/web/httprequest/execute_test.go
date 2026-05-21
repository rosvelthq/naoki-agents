package httprequest

import (
	"context"
	"encoding/json"
	"io"
	"strings"
	"testing"
	"time"

	"naokiagents/service/core/ports/output"
)

type fakeRuntime struct {
	execCalls int
	exec      func(cmd []string) (output.ExecResult, error)
	copyTo    func(hostPath, containerPath string) error
}

func (f *fakeRuntime) Exec(_ context.Context, _ string, cmd []string, _ string) (output.ExecResult, error) {
	f.execCalls++
	if f.exec != nil {
		return f.exec(cmd)
	}
	return output.ExecResult{ExitCode: 1}, nil
}
func (*fakeRuntime) Create(context.Context, output.ContainerConfig) (string, error) { panic("unused") }
func (*fakeRuntime) Start(context.Context, string) error                            { panic("unused") }
func (*fakeRuntime) Stop(context.Context, string, time.Duration) error              { panic("unused") }
func (*fakeRuntime) Remove(context.Context, string) error                           { panic("unused") }
func (f *fakeRuntime) CopyTo(_ context.Context, _ string, hostPath, containerPath string) error {
	if f.copyTo != nil {
		return f.copyTo(hostPath, containerPath)
	}
	return nil
}
func (*fakeRuntime) CopyFrom(context.Context, string, string, string) error { panic("unused") }
func (*fakeRuntime) Logs(context.Context, string) (io.ReadCloser, io.ReadCloser, error) {
	panic("unused")
}
func (*fakeRuntime) List(context.Context, map[string]string) ([]output.ContainerInfo, error) {
	panic("unused")
}

func TestRun_DetectsCurlThenRequests(t *testing.T) {
	rt := &fakeRuntime{
		exec: func(cmd []string) (output.ExecResult, error) {
			if len(cmd) >= 3 && (cmd[0] == "/bin/sh" || cmd[0] == "sh") {
				return output.ExecResult{ExitCode: 0, Stdout: "curl\n"}, nil
			}
			if len(cmd) > 0 && (cmd[0] == "curl" || cmd[0] == "curl.exe") {
				return output.ExecResult{
					ExitCode: 0,
					Stdout:   "HTTP/1.1 200 OK\r\n\r\n{\"ok\":true}",
				}, nil
			}
			return output.ExecResult{ExitCode: 127}, nil
		},
	}
	res, err := Run(context.Background(), rt, "c-1", json.RawMessage(`{
		"workspace":"ws","method":"GET","url":"https://example.com/api"
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Content, "Status: 200") {
		t.Fatalf("Content = %q", res.Content)
	}
	if rt.execCalls != 2 {
		t.Fatalf("exec calls = %d, want detect + request", rt.execCalls)
	}
}

func TestRun_NoClientInEnvironment(t *testing.T) {
	rt := &fakeRuntime{
		exec: func(cmd []string) (output.ExecResult, error) {
			if len(cmd) >= 2 && (cmd[0] == "/bin/sh" || cmd[0] == "sh" || cmd[0] == "cmd") {
				return output.ExecResult{ExitCode: 1}, nil
			}
			t.Fatal("unexpected exec after failed detect")
			return output.ExecResult{}, nil
		},
	}
	res, err := Run(context.Background(), rt, "c-1", json.RawMessage(`{
		"workspace":"ws","method":"GET","url":"https://example.com/"
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Content, "no HTTP client") {
		t.Fatalf("Content = %q", res.Content)
	}
}

func TestRun_BlocksPrivateURLBeforeExec(t *testing.T) {
	rt := &fakeRuntime{
		exec: func([]string) (output.ExecResult, error) {
			t.Fatal("exec should not run")
			return output.ExecResult{}, nil
		},
	}
	res, err := Run(context.Background(), rt, "c-1", json.RawMessage(`{
		"workspace":"ws","method":"GET","url":"http://127.0.0.1:8080"
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Content, "blocked") {
		t.Fatalf("Content = %q", res.Content)
	}
}
