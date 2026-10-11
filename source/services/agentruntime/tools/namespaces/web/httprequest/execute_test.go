package httprequest

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"naokiagents/services/agentruntime/tools/unit"
)

type fakeEnvironment struct {
	execCalls int
	exec      func(cmd []string) (unit.Result, error)
}

func (f *fakeEnvironment) Key() string       { return "fake" }
func (f *fakeEnvironment) Ref() string       { return "fake" }
func (f *fakeEnvironment) Disconnect() error { return nil }
func (f *fakeEnvironment) Exec(_ context.Context, cmd []string, _ string) (unit.Result, error) {
	f.execCalls++
	if f.exec != nil {
		return f.exec(cmd)
	}
	return unit.Result{ExitCode: 1}, nil
}

func TestRun_DetectsCurlThenRequests(t *testing.T) {
	env := &fakeEnvironment{
		exec: func(cmd []string) (unit.Result, error) {
			if len(cmd) >= 3 && (cmd[0] == "/bin/sh" || cmd[0] == "sh") {
				return unit.Result{ExitCode: 0, Stdout: "curl\n"}, nil
			}
			if len(cmd) > 0 && (cmd[0] == "curl" || cmd[0] == "curl.exe") {
				return unit.Result{
					ExitCode: 0,
					Stdout:   "HTTP/1.1 200 OK\r\n\r\n{\"ok\":true}",
				}, nil
			}
			return unit.Result{ExitCode: 127}, nil
		},
	}
	res, err := Run(context.Background(), env, json.RawMessage(`{
		"method":"GET","url":"https://example.com/api"
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Content, "Status: 200") {
		t.Fatalf("Content = %q", res.Content)
	}
	if env.execCalls != 2 {
		t.Fatalf("exec calls = %d, want detect + request", env.execCalls)
	}
}

func TestRun_NoClientInEnvironment(t *testing.T) {
	env := &fakeEnvironment{
		exec: func(cmd []string) (unit.Result, error) {
			if len(cmd) >= 2 && (cmd[0] == "/bin/sh" || cmd[0] == "sh" || cmd[0] == "cmd") {
				return unit.Result{ExitCode: 1}, nil
			}
			t.Fatal("unexpected exec after failed detect")
			return unit.Result{}, nil
		},
	}
	res, err := Run(context.Background(), env, json.RawMessage(`{
		"method":"GET","url":"https://example.com/"
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Content, "no HTTP client") {
		t.Fatalf("Content = %q", res.Content)
	}
}

func TestRun_BlocksPrivateURLBeforeExec(t *testing.T) {
	env := &fakeEnvironment{
		exec: func([]string) (unit.Result, error) {
			t.Fatal("exec should not run")
			return unit.Result{}, nil
		},
	}
	res, err := Run(context.Background(), env, json.RawMessage(`{
		"method":"GET","url":"http://127.0.0.1:8080"
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Content, "blocked") {
		t.Fatalf("Content = %q", res.Content)
	}
}
