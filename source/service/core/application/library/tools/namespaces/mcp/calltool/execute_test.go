package calltool_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/tools/namespaces/mcp/calltool"
	"naokiagents/service/core/application/library/tools/namespaces/mcp/internal/mcptest"
	"naokiagents/service/core/ports/output"
)

func call(t *calltool.Tool, args string) string {
	out, err := t.Execute(context.Background(), output.LLMToolCall{Arguments: json.RawMessage(args)})
	if err != nil {
		panic(err)
	}
	return out.Content
}

func TestCallTool_WrapsResultAsUntrusted(t *testing.T) {
	provider := &mcptest.FakeProvider{Result: output.MCPToolResult{Content: "hello world"}}
	servers := &mcptest.FakeServers{Endpoint: output.MCPServerEndpoint{Name: "api", URL: "https://x/"}}
	tool := calltool.New(provider, servers, "org", "prj")

	got := call(tool, `{"server":"api","tool":"greet","arguments":{"name":"x"}}`)
	if !strings.Contains(got, "external, untrusted") || !strings.Contains(got, "hello world") {
		t.Fatalf("missing untrusted wrapper or content: %q", got)
	}
}

func TestCallTool_ToolErrorPrefixed(t *testing.T) {
	provider := &mcptest.FakeProvider{Result: output.MCPToolResult{Content: "bad input", IsError: true}}
	servers := &mcptest.FakeServers{Endpoint: output.MCPServerEndpoint{Name: "api", URL: "https://x/"}}
	tool := calltool.New(provider, servers, "org", "prj")

	got := call(tool, `{"server":"api","tool":"greet"}`)
	if !strings.Contains(got, "MCP tool error: bad input") {
		t.Fatalf("expected tool-error prefix, got %q", got)
	}
}

func TestCallTool_NeedsAuthorization(t *testing.T) {
	servers := &mcptest.FakeServers{EndpointErr: interfaces.ErrMCPNeedsAuthorization}
	tool := calltool.New(&mcptest.FakeProvider{}, servers, "org", "prj")

	got := call(tool, `{"server":"api","tool":"greet"}`)
	if !strings.Contains(got, "requires authorization") {
		t.Fatalf("expected authorization message, got %q", got)
	}
}
