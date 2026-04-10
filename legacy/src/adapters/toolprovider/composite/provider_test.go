package composite_test

import (
	"context"
	"encoding/json"
	"testing"

	"naokiagents/adapters/toolprovider/composite"
	"naokiagents/core/domain/tool"
	"naokiagents/core/ports"
)

type stubProvider struct {
	tools []tool.Tool
	name  string
}

func (s *stubProvider) Execute(_ context.Context, toolName string, _ json.RawMessage) (ports.ToolResult, error) {
	return ports.ToolResult{Success: true, Output: "from:" + s.name}, nil
}

func (s *stubProvider) ListTools() []tool.Tool {
	return s.tools
}

func TestCompositeDispatch(t *testing.T) {
	p1 := &stubProvider{
		name: "platform",
		tools: []tool.Tool{
			{Name: "read_file", Description: "read"},
		},
	}
	p2 := &stubProvider{
		name: "mcp",
		tools: []tool.Tool{
			{Name: "mcp_list_servers", Description: "list servers"},
		},
	}

	c := composite.New(p1, p2)

	// All tools listed
	tools := c.ListTools()
	if len(tools) != 2 {
		t.Errorf("expected 2 tools, got %d", len(tools))
	}

	// Dispatches to correct provider
	r1, err := c.Execute(context.Background(), "read_file", nil)
	if err != nil {
		t.Fatal(err)
	}
	if r1.Output != "from:platform" {
		t.Errorf("wrong dispatch: %s", r1.Output)
	}

	r2, err := c.Execute(context.Background(), "mcp_list_servers", nil)
	if err != nil {
		t.Fatal(err)
	}
	if r2.Output != "from:mcp" {
		t.Errorf("wrong dispatch: %s", r2.Output)
	}

	// Unknown tool
	_, err = c.Execute(context.Background(), "unknown", nil)
	if err == nil {
		t.Error("expected error for unknown tool")
	}
}
