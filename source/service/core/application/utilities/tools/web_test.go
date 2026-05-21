package tools_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"naokiagents/service/core/application/utilities/tools/namespaces/web/httprequest"
	"naokiagents/service/core/application/utilities/tools/namespaces/web/websearch"
	domainweb "naokiagents/service/core/domain/web"
	"naokiagents/service/core/ports/output"
)

type stubWebSearch struct{}

func (stubWebSearch) Search(context.Context, output.WebSearchInput) ([]domainweb.SearchResult, error) {
	return []domainweb.SearchResult{{Title: "A", URL: "https://a", Content: "x", Source: "test"}}, nil
}

func TestWebSearch_NotConfigured(t *testing.T) {
	res, err := websearch.Run(context.Background(), nil, json.RawMessage(`{"query":"go"}`))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Content, "not configured") {
		t.Fatalf("Content = %q", res.Content)
	}
}

func TestWebSearch_WithProvider(t *testing.T) {
	res, err := websearch.Run(context.Background(), stubWebSearch{}, json.RawMessage(`{"query":"go"}`))
	if err != nil {
		t.Fatal(err)
	}
	if res.Content == "" {
		t.Fatal("expected content")
	}
}

func TestHTTPRequest_BlocksInternalBeforeEnvironmentExec(t *testing.T) {
	rt := &fakeRuntime{
		exec: func(_ string, _ []string) (output.ExecResult, error) {
			t.Fatal("exec should not run for blocked URL")
			return output.ExecResult{}, nil
		},
	}
	out := execTool(t, httprequest.New(testHost(rt)), output.LLMToolCall{
		Name:      "http_request",
		Arguments: json.RawMessage(`{"workspace":"ws","method":"GET","url":"http://localhost:8080"}`),
	})
	if !strings.Contains(out.Content, "blocked") {
		t.Fatalf("Content = %q", out.Content)
	}
}

func TestHTTPRequest_RunsInEnvironment(t *testing.T) {
	rt := &fakeRuntime{
		exec: func(_ string, cmd []string) (output.ExecResult, error) {
			if len(cmd) >= 3 && (cmd[0] == "/bin/sh" || cmd[0] == "sh") {
				return output.ExecResult{ExitCode: 0, Stdout: "curl\n"}, nil
			}
			if len(cmd) == 0 || cmd[0] != "curl" {
				return output.ExecResult{ExitCode: 127, Stderr: "curl: not found"}, nil
			}
			return output.ExecResult{
				ExitCode: 0,
				Stdout:   "HTTP/1.1 200 OK\r\nContent-Type: text/plain\r\n\r\nok",
			}, nil
		},
	}
	out := execTool(t, httprequest.New(testHost(rt)), output.LLMToolCall{
		Name:      "http_request",
		Arguments: json.RawMessage(`{"workspace":"ws","method":"GET","url":"https://example.com/"}`),
	})
	if !strings.Contains(out.Content, "Status: 200") || !strings.Contains(out.Content, "ok") {
		t.Fatalf("Content = %q", out.Content)
	}
}
