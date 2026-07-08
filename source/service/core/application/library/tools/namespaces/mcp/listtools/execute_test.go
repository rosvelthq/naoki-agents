package listtools_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/tools/namespaces/mcp/internal/mcptest"
	"naokiagents/service/core/application/library/tools/namespaces/mcp/listtools"
	"naokiagents/service/core/ports/output"
)

func run(t *listtools.Tool, args string) string {
	out, err := t.Execute(context.Background(), output.LLMToolCall{Arguments: json.RawMessage(args)})
	if err != nil {
		panic(err)
	}
	return out.Content
}

func TestListTools_RendersToolsUntrusted(t *testing.T) {
	provider := &mcptest.FakeProvider{Tools: []output.MCPToolDescriptor{
		{Name: "greet", Description: "say hi", InputSchema: json.RawMessage(`{"type":"object"}`)},
	}}
	servers := &mcptest.FakeServers{Endpoint: output.MCPServerEndpoint{Name: "api", URL: "https://x/"}}
	tool := listtools.New(provider, servers, "org", "prj")

	got := run(tool, `{"server":"api"}`)
	if !strings.Contains(got, "external, untrusted") || !strings.Contains(got, "greet") {
		t.Fatalf("unexpected output: %q", got)
	}
}

func TestListTools_UnknownServerListsValid(t *testing.T) {
	servers := &mcptest.FakeServers{
		Infos:       []interfaces.MCPServerInfo{{Name: "alpha"}, {Name: "beta"}},
		EndpointErr: errString("not found"),
	}
	tool := listtools.New(&mcptest.FakeProvider{}, servers, "org", "prj")

	got := run(tool, `{"server":"ghost"}`)
	if !strings.Contains(got, "alpha") || !strings.Contains(got, "beta") {
		t.Fatalf("expected valid server names, got %q", got)
	}
}

type errString string

func (e errString) Error() string { return string(e) }
