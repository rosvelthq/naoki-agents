package mcp

import (
	"strings"
	"testing"

	"codara/core/lib/tools"
)

func TestProvider_NilClient_NoSpecs(t *testing.T) {
	p := NewProvider(nil)
	if got := p.Specs(); len(got) != 0 {
		t.Errorf("Specs() with nil client should be empty, got %d", len(got))
	}
}

func TestProvider_NilClient_Execute(t *testing.T) {
	p := NewProvider(nil)
	res := p.Execute(tools.Call{Tool: "mcp_connect", Params: map[string]interface{}{"name": "test", "command": "echo"}})
	if res.Success {
		t.Error("expected failure when client is nil")
	}
	if res.Output != "MCP not configured" {
		t.Errorf("unexpected output: %q", res.Output)
	}
}

func TestProvider_SystemPrompt_NilClient(t *testing.T) {
	p := NewProvider(nil)
	if got := p.SystemPrompt(); got != "" {
		t.Errorf("SystemPrompt() with nil client should be empty, got %q", got)
	}
}

func TestProvider_Specs_Count(t *testing.T) {
	p := NewProvider(NewClient())
	specs := p.Specs()
	if len(specs) != 3 {
		t.Errorf("expected 3 specs, got %d", len(specs))
	}
	names := map[string]bool{}
	for _, s := range specs {
		names[s.Name] = true
	}
	for _, want := range []string{"mcp_connect", "mcp_list_tools", "mcp_call_tool"} {
		if !names[want] {
			t.Errorf("missing spec %q", want)
		}
	}
}

func TestProvider_UnknownTool(t *testing.T) {
	p := NewProvider(NewClient())
	res := p.Execute(tools.Call{Tool: "mcp_unknown", Params: map[string]interface{}{}})
	if res.Success {
		t.Error("expected failure for unknown tool")
	}
}

func TestProvider_Connect_MissingParams(t *testing.T) {
	p := NewProvider(NewClient())
	res := p.Execute(tools.Call{Tool: "mcp_connect", Params: map[string]interface{}{}})
	if res.Success {
		t.Error("expected failure when name is missing")
	}
	res = p.Execute(tools.Call{Tool: "mcp_connect", Params: map[string]interface{}{"name": "x"}})
	if res.Success {
		t.Error("expected failure when command is missing")
	}
}

func TestProvider_ListTools_NoServers(t *testing.T) {
	p := NewProvider(NewClient())
	res := p.Execute(tools.Call{Tool: "mcp_list_tools", Params: map[string]interface{}{}})
	if !res.Success {
		t.Errorf("expected success for empty list, got: %s", res.Output)
	}
	if res.Output != "No MCP servers connected. Use mcp_connect first." {
		t.Errorf("unexpected output: %q", res.Output)
	}
}

func TestProvider_CallTool_MissingParams(t *testing.T) {
	p := NewProvider(NewClient())
	res := p.Execute(tools.Call{Tool: "mcp_call_tool", Params: map[string]interface{}{}})
	if res.Success {
		t.Error("expected failure when server is missing")
	}
	res = p.Execute(tools.Call{Tool: "mcp_call_tool", Params: map[string]interface{}{"server": "x"}})
	if res.Success {
		t.Error("expected failure when tool is missing")
	}
}

func TestProvider_CallTool_BadJSON(t *testing.T) {
	p := NewProvider(NewClient())
	res := p.Execute(tools.Call{Tool: "mcp_call_tool", Params: map[string]interface{}{
		"server":    "x",
		"tool":      "y",
		"arguments": "not-json",
	}})
	if res.Success {
		t.Error("expected failure for bad arguments JSON")
	}
}

func TestProvider_CallTool_NotConnected(t *testing.T) {
	p := NewProvider(NewClient())
	res := p.Execute(tools.Call{Tool: "mcp_call_tool", Params: map[string]interface{}{
		"server":    "nonexistent",
		"tool":      "some_tool",
		"arguments": "{}",
	}})
	if res.Success {
		t.Error("expected failure for non-connected server")
	}
}

func TestProvider_SystemPrompt_WithClient(t *testing.T) {
	p := NewProvider(NewClient())
	prompt := p.SystemPrompt()
	if prompt == "" {
		t.Error("expected non-empty system prompt")
	}
	for _, want := range []string{"mcp_connect", "mcp_list_tools", "mcp_call_tool"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("system prompt missing %q", want)
		}
	}
}
