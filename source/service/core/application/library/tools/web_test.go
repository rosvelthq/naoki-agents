package tools_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"naokiagents/service/core/application/library/tools/namespaces/web/httprequest"
	"naokiagents/service/core/application/library/tools/namespaces/web/webfetch"
	"naokiagents/service/core/application/library/tools/namespaces/web/websearch"
	domainweb "naokiagents/service/core/domain/web"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/core/ports/output/pod"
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

func TestWebFetch_RejectsNonHTTPURL(t *testing.T) {
	res, err := webfetch.Run(context.Background(), nil, json.RawMessage(`{"url":"file:///workspace/.naoki/NAOKIFILE"}`))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Content, "http or https") {
		t.Fatalf("Content = %q", res.Content)
	}
}

func TestHTTPRequest_BlocksInternalBeforeEnvironmentExec(t *testing.T) {
	out := execTool(t, httprequest.New(testHost(func(_ []string) (pod.ExecResult, error) {
		t.Fatal("exec should not run for blocked URL")
		return pod.ExecResult{}, nil
	})), output.LLMToolCall{
		Name:      "http_request",
		Arguments: json.RawMessage(`{"workspace":"ws","method":"GET","url":"http://localhost:8080"}`),
	})
	if !strings.Contains(out.Content, "blocked") {
		t.Fatalf("Content = %q", out.Content)
	}
}

func TestHTTPRequest_RunsInEnvironment(t *testing.T) {
	out := execTool(t, httprequest.New(testHost(func(cmd []string) (pod.ExecResult, error) {
		if len(cmd) >= 3 && (cmd[0] == "/bin/sh" || cmd[0] == "sh") {
			return pod.ExecResult{ExitCode: 0, Stdout: "curl\n"}, nil
		}
		if len(cmd) == 0 || cmd[0] != "curl" {
			return pod.ExecResult{ExitCode: 127, Stderr: "curl: not found"}, nil
		}
		return pod.ExecResult{
			ExitCode: 0,
			Stdout:   "HTTP/1.1 200 OK\r\nContent-Type: text/plain\r\n\r\nok",
		}, nil
	})), output.LLMToolCall{
		Name:      "http_request",
		Arguments: json.RawMessage(`{"workspace":"ws","method":"GET","url":"https://example.com/"}`),
	})
	if !strings.Contains(out.Content, "Status: 200") || !strings.Contains(out.Content, "ok") {
		t.Fatalf("Content = %q", out.Content)
	}
}
